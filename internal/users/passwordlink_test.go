package users

import (
	"errors"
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
