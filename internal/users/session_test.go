package users

import (
	"context"
	"errors"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

func TestSessionLastsThirtyDaysWhateverTheActivity(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	start := time.Now()
	s.now = func() time.Time { return start }
	u := addUser(t, s, "a@example.com", RoleUser)
	token, err := s.startSession(t.Context(), s.queries, u)
	if err != nil {
		t.Fatal(err)
	}
	for day := range 30 {
		s.now = func() time.Time { return start.AddDate(0, 0, day) }
		if got, err := s.UserBySession(t.Context(), token); err != nil || got.ID != u.ID {
			t.Fatalf("day %d: %v, %v", day, got, err)
		}
	}
	s.now = func() time.Time { return start.Add(SessionLength - time.Second) }
	if _, err := s.UserBySession(t.Context(), token); err != nil {
		t.Errorf("just before the end: %v", err)
	}
	s.now = func() time.Time { return start.Add(SessionLength) }
	if _, err := s.UserBySession(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("at the end: %v", err)
	}
	if _, err := s.startSession(t.Context(), s.queries, u); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions"); n != 1 {
		t.Errorf("%d sessions, want the expired one deleted", n)
	}
}

func TestSessionStoresOnlyTheHash(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	token, err := s.startSession(t.Context(), s.queries, addUser(t, s, "a@example.com", RoleUser))
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions WHERE token_hash = $1", hashToken(token)); n != 1 {
		t.Error("the hash is not stored")
	}
	if n := count(t, s, "SELECT count(*) FROM sessions WHERE token_hash = $1", []byte(token)); n != 0 {
		t.Error("the token itself is stored")
	}
}

func TestEndSession(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	first, err1 := s.startSession(t.Context(), s.queries, u)
	second, err2 := s.startSession(t.Context(), s.queries, u)
	if err := errors.Join(err1, err2, s.EndSession(t.Context(), first)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), first); !errors.Is(err, ErrNotFound) {
		t.Errorf("ended session: %v", err)
	}
	if _, err := s.UserBySession(t.Context(), second); err != nil {
		t.Errorf("other session: %v", err)
	}
}

func TestSessionNeedsAnActiveAccount(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	token, err := s.startSession(t.Context(), s.queries, u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(t.Context(), "UPDATE users SET deactivated_at = now()"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("existing session: %v", err)
	}
	if _, err := s.startSession(t.Context(), s.queries, u); !errors.Is(err, ErrNotFound) {
		t.Errorf("new session: %v", err)
	}
}

// A password reset may commit between checking the old password and starting the
// session. The session must then not start.
func TestSessionWaitsForAPasswordChangeInProgress(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "UPDATE users SET password_hash = 'new'"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := s.startSession(t.Context(), s.queries, u)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("did not wait: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

// expiredSession gives someone a session that is over.
func expiredSession(t *testing.T, s *Service, u User) {
	t.Helper()
	token, err := s.startSession(t.Context(), s.queries, u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now() - interval '1 day' WHERE token_hash = $1",
		hashToken(token)); err != nil {
		t.Fatal(err)
	}
}

// Changes to an account lock the user first and then the sessions. A sign-in must
// not have locked sessions while it waits for the user, or the two would block
// each other for good.
func TestSignInDuringAChangeToTheAccount(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	expiredSession(t, s, u)
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	q := s.queries.WithTx(tx)
	if _, err := q.GetUserForUpdate(t.Context(), u.ID); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
		result <- err
	}()
	if waitForLock(t, s, result) {
		t.Fatal("the sign-in did not wait")
	}
	changeErr := q.DeleteUserSessions(t.Context(), u.ID)
	if changeErr == nil {
		changeErr = tx.Commit(t.Context())
	}
	_ = tx.Rollback(context.Background()) // frees the sign-in if something failed
	if err := errors.Join(changeErr, <-result); err != nil {
		t.Error(err)
	}
}

// Two that clean up at once could hold different sessions and wait for each
// other's, so neither waits: what one skips, a later sign-in deletes.
func TestSignInDoesNotWaitForExpiredSessions(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u, third := addUser(t, s, "a@example.com", RoleUser), addUser(t, s, "b@example.com", RoleUser)
	expiredSession(t, s, third)
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := s.queries.WithTx(tx).DeleteExpiredSessions(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	signIn := func() {
		_, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
		result <- err
	}
	go signIn()
	if !waitForLock(t, s, result) {
		t.Error("the sign-in waits for someone else's expired session")
	}
	_ = tx.Rollback(context.Background())
	first := <-result
	signIn()
	if err := errors.Join(first, <-result); err != nil {
		t.Error(err)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions WHERE expires_at <= now()"); n != 0 {
		t.Errorf("%d expired sessions are left", n)
	}
}
