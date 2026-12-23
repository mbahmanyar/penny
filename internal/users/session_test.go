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
