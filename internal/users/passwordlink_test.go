package users

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

const newPassword = "a different password"

func withAdmin(t *testing.T) (*Service, User) {
	t.Helper()
	s := NewService(dbtest.Pool(t), time.UTC)
	return s, addUser(t, s, "admin@example.com", RoleAdmin)
}

func link(t *testing.T, s *Service, admin User, id int64) string {
	t.Helper()
	_, token, err := s.CreateLink(t.Context(), admin, id)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestLinkSetsThePasswordOnce(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	old, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	token := link(t, s, admin, u.ID)
	if n := count(t, s, "SELECT count(*) FROM password_tokens WHERE token_hash = $1", hashToken(token)); n != 1 {
		t.Error("the link is not stored as a hash")
	}
	for range 3 {
		if got, err := s.LinkUser(t.Context(), token); err != nil || got.ID != u.ID {
			t.Fatalf("opening the link: %v, %v", got, err)
		}
	}
	if _, err := s.UseLink(t.Context(), token, "short"); !errors.As(err, &FieldErrors{}) {
		t.Errorf("short password: %v", err)
	}
	if _, err := s.UserBySession(t.Context(), old); err != nil {
		t.Errorf("the old session ended too early: %v", err)
	}
	session, err := s.UseLink(t.Context(), token, newPassword)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserBySession(t.Context(), session); err != nil || got.ID != u.ID {
		t.Errorf("not signed in: %v, %v", got, err)
	}
	if _, err := s.UserBySession(t.Context(), old); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old session still works: %v", err)
	}
	if _, err := s.UseLink(t.Context(), token, newPassword); !errors.Is(err, ErrNotFound) {
		t.Errorf("second use: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, goodPassword, here); !errors.Is(err, ErrWrongCredentials) {
		t.Errorf("old password: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, newPassword, here); err != nil {
		t.Errorf("new password: %v", err)
	}
	if n := count(t, s, `SELECT count(*) FROM audit_log WHERE (event = 'password_link_created' AND user_id = $1)
		OR (event = 'password_set' AND user_id = $2)`, admin.ID, u.ID); n != 2 {
		t.Errorf("%d audit entries, want 2", n)
	}
}

func TestLinkUsedInParallelWorksOnce(t *testing.T) {
	s, admin := withAdmin(t)
	token := link(t, s, admin, addUser(t, s, "a@example.com", RoleUser).ID)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = s.UseLink(t.Context(), token, newPassword) })
	}
	wg.Wait()
	worked := 0
	for _, err := range errs {
		if err == nil {
			worked++
		} else if !errors.Is(err, ErrNotFound) {
			t.Error(err)
		}
	}
	if worked != 1 {
		t.Errorf("the link worked %d times", worked)
	}
}

func TestLinkExpiresAndIsReplaced(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	start := time.Now()
	s.now = func() time.Time { return start }
	first := link(t, s, admin, u.ID)
	second := link(t, s, admin, u.ID)
	if _, err := s.LinkUser(t.Context(), first); !errors.Is(err, ErrNotFound) {
		t.Errorf("replaced link: %v", err)
	}
	s.now = func() time.Time { return start.Add(LinkLength - time.Second) }
	if _, err := s.LinkUser(t.Context(), second); err != nil {
		t.Errorf("just before 72 hours: %v", err)
	}
	s.now = func() time.Time { return start.Add(LinkLength) }
	if _, err := s.UseLink(t.Context(), second, newPassword); !errors.Is(err, ErrNotFound) {
		t.Errorf("after 72 hours: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, goodPassword, here); err != nil {
		t.Errorf("the old password should still work: %v", err)
	}
}

func TestRecoverAccount(t *testing.T) {
	s, admin := withAdmin(t)
	invited, _, err := s.AddUser(t.Context(), admin, UserInput{Name: "New", Email: "new@example.com", Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{" Admin@Example.com", invited.Email} {
		token, err := s.RecoverAccount(t.Context(), email)
		if err != nil {
			t.Fatalf("%s: %v", email, err)
		}
		if _, err := s.UseLink(t.Context(), token, newPassword); err != nil {
			t.Errorf("%s: %v", email, err)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'password_link_created' AND source = 'cli' AND user_id IS NULL"); n != 2 {
		t.Errorf("%d audit entries, want 2", n)
	}
	if _, err := s.RecoverAccount(t.Context(), "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown email: %v", err)
	}
	if err := s.Deactivate(t.Context(), admin, invited.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecoverAccount(t.Context(), invited.Email); !errors.Is(err, ErrDeactivated) {
		t.Errorf("deactivated account: %v", err)
	}
	if _, _, err := s.CreateLink(t.Context(), admin, invited.ID); !errors.Is(err, ErrDeactivated) {
		t.Errorf("deactivated account, by an admin: %v", err)
	}
}

func TestWhatEndsUnusedLinks(t *testing.T) {
	everyone := []string{"admin", "other admin", "user", "invited"}
	type people map[string]User
	for name, tc := range map[string]struct {
		change func(s *Service, p people) error
		ended  []string
	}{
		"password changed": {func(s *Service, p people) error {
			return s.ChangePassword(t.Context(), p["user"], "", goodPassword, newPassword, here)
		}, []string{"user"}},
		"email of a user changed": {func(s *Service, p people) error {
			return s.EditUser(t.Context(), p["admin"], p["user"].ID, UserInput{Name: "Test", Email: "new@example.com", Role: RoleUser})
		}, []string{"user"}},
		"email of an admin changed": {func(s *Service, p people) error {
			return s.EditUser(t.Context(), p["admin"], p["other admin"].ID, UserInput{Name: "Test", Email: "new@example.com", Role: RoleAdmin})
		}, []string{"other admin"}},
		"name of an admin changed": {func(s *Service, p people) error {
			return s.EditUser(t.Context(), p["admin"], p["other admin"].ID, UserInput{Name: "New", Email: p["other admin"].Email, Role: RoleAdmin})
		}, nil},
		"user became an admin": {func(s *Service, p people) error {
			return s.EditUser(t.Context(), p["admin"], p["user"].ID, UserInput{Name: "Test", Email: p["user"].Email, Role: RoleAdmin})
		}, nil},
		"admin demoted": {func(s *Service, p people) error {
			return s.EditUser(t.Context(), p["admin"], p["other admin"].ID, asUser(p["other admin"]))
		}, everyone},
		"admin deactivated": {func(s *Service, p people) error {
			return s.Deactivate(t.Context(), p["admin"], p["other admin"].ID)
		}, everyone},
		"admin removed": {func(s *Service, p people) error {
			return s.RemoveUser(t.Context(), p["admin"], p["other admin"].ID)
		}, everyone},
		"user deactivated": {func(s *Service, p people) error {
			return s.Deactivate(t.Context(), p["admin"], p["user"].ID)
		}, []string{"user"}},
		"user removed": {func(s *Service, p people) error {
			return s.RemoveUser(t.Context(), p["admin"], p["user"].ID)
		}, []string{"user"}},
	} {
		s, admin := withAdmin(t)
		p := people{"admin": admin, "other admin": addUser(t, s, "other@example.com", RoleAdmin), "user": addUser(t, s, "a@example.com", RoleUser)}
		invited, token, err := s.AddUser(t.Context(), admin, UserInput{Name: "New", Email: "invited@example.com", Role: RoleUser})
		if err != nil {
			t.Fatal(err)
		}
		p["invited"] = invited
		tokens := map[string]string{"invited": token}
		for who, u := range p {
			if who != "invited" {
				tokens[who] = link(t, s, admin, u.ID)
			}
		}
		if err := tc.change(s, p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, who := range everyone {
			_, err := s.LinkUser(t.Context(), tokens[who])
			if slices.Contains(tc.ended, who) {
				if !errors.Is(err, ErrNotFound) {
					t.Errorf("%s: the link of the %s still works: %v", name, who, err)
				}
			} else if err != nil {
				t.Errorf("%s: the link of the %s: %v", name, who, err)
			}
		}
	}
}

// changesToAnAdmin are the changes after which no link may be left.
var changesToAnAdmin = map[string]func(ctx context.Context, s *Service, actor, other User) error{
	"demote":     func(ctx context.Context, s *Service, a, b User) error { return s.EditUser(ctx, a, b.ID, asUser(b)) },
	"deactivate": func(ctx context.Context, s *Service, a, b User) error { return s.Deactivate(ctx, a, b.ID) },
	"remove":     func(ctx context.Context, s *Service, a, b User) error { return s.RemoveUser(ctx, a, b.ID) },
}

func TestLinkCreatedWhileItsAdminLosesAccess(t *testing.T) {
	for name, change := range changesToAnAdmin {
		for range 5 {
			s, admin := withAdmin(t)
			other, u := addUser(t, s, "other@example.com", RoleAdmin), addUser(t, s, "a@example.com", RoleUser)
			var changeErr, linkErr error
			var wg sync.WaitGroup
			wg.Go(func() { changeErr = change(t.Context(), s, admin, other) })
			wg.Go(func() { _, _, linkErr = s.CreateLink(t.Context(), other, u.ID) })
			wg.Wait()
			if changeErr != nil || linkErr != nil && !errors.Is(linkErr, ErrNotFound) {
				t.Fatalf("%s: %v, creating the link: %v", name, changeErr, linkErr)
			}
			if n := count(t, s, "SELECT count(*) FROM password_tokens"); n != 0 {
				t.Errorf("%s: %d links are left", name, n)
			}
		}
	}
}

// A link made by the server command at that moment is either cancelled or made
// afterwards.
func TestRecoveryWaitsForChangesToAdmins(t *testing.T) {
	s, admin := withAdmin(t)
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := s.queries.WithTx(tx).LockAdminChanges(t.Context(), adminLock); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := s.RecoverAccount(t.Context(), admin.Email)
		result <- err
	}()
	if waitForLock(t, s, result) {
		t.Fatal("did not wait")
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Error(err)
	}
}

// waitForLock returns when a change waits for a lock, or has finished.
func waitForLock(t *testing.T, s *Service, result chan error) (finished bool) {
	t.Helper()
	const waiting = `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`
	for deadline := time.Now().Add(10 * time.Second); count(t, s, waiting) == 0; time.Sleep(5 * time.Millisecond) {
		if len(result) > 0 {
			return true
		}
		if time.Now().After(deadline) {
			t.Fatal("the change neither waits nor finishes")
		}
	}
	return false
}

// UseLink locks the person first, then the link, and then deletes sessions, those
// of others that have expired included. A change to an admin must not wait for any
// of these while it has a later one, or the two would block each other for good.
func TestLinkUsedDuringAChangeToAnAdmin(t *testing.T) {
	for name, change := range changesToAnAdmin {
		for _, from := range []string{"the person is locked", "the link is used"} {
			what := name + " after " + from
			s, admin := withAdmin(t)
			other := addUser(t, s, "other@example.com", RoleAdmin)
			addLink(t, s, other, "theirs")
			link(t, s, admin, admin.ID)
			link(t, s, admin, addUser(t, s, "a@example.com", RoleUser).ID)
			if _, err := s.startSession(t.Context(), s.queries, other); err != nil {
				t.Fatal(err)
			}
			if _, err := s.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now() - interval '1 day'"); err != nil {
				t.Fatal(err)
			}

			tx, err := s.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			result := make(chan error, 1)
			start := func() {
				go func() { result <- change(t.Context(), s, admin, other) }()
				waitForLock(t, s, result)
			}
			if _, err = tx.Exec(t.Context(), "SELECT FROM users WHERE id = $1 FOR UPDATE", admin.ID); err != nil {
				t.Fatal(err)
			}
			if from == "the person is locked" {
				start()
			}
			_, useErr := tx.Exec(t.Context(), "UPDATE password_tokens SET used_at = now() WHERE user_id = $1", admin.ID)
			if from == "the link is used" {
				start()
			}
			if useErr == nil {
				useErr = s.queries.WithTx(tx).DeleteExpiredSessions(t.Context(), time.Now())
			}
			if useErr == nil {
				useErr = tx.Commit(t.Context())
			}
			_ = tx.Rollback(context.Background()) // frees the change if something failed
			if err := errors.Join(useErr, <-result); err != nil {
				t.Errorf("%s: %v", what, err)
			}
			if n := count(t, s, "SELECT count(*) FROM password_tokens WHERE used_at IS NULL"); n != 0 {
				t.Errorf("%s: %d links are left", what, n)
			}
		}
	}
}
