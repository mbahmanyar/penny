package users

import (
	"errors"
	"sync"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

func setupInput(token string) SetupInput {
	return SetupInput{Token: token, Name: " Bita ", Email: " Admin@Example.com ", Password: goodPassword}
}

func prepare(t *testing.T, s *Service) string {
	t.Helper()
	token, err := s.PrepareSetup(t.Context())
	if err != nil || token == "" {
		t.Fatalf("token %q, err %v", token, err)
	}
	return token
}

func TestSetupNeedsTheToken(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	if _, err := s.Setup(t.Context(), setupInput("")); err == nil {
		t.Error("setup worked before a token existed")
	}
	token := prepare(t, s)
	for _, wrong := range []string{"", "wrong", token + "x", token[1:]} {
		_, err := s.Setup(t.Context(), setupInput(wrong))
		var fields FieldErrors
		if !errors.As(err, &fields) || fields["token"] == "" {
			t.Errorf("token %q: %v", wrong, err)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM users"); n != 0 {
		t.Errorf("%d users were created", n)
	}
}

func TestSetupCreatesTheAdminAndSignsIn(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	session, err := s.Setup(t.Context(), setupInput(prepare(t, s)))
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.UserBySession(t.Context(), session)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "admin@example.com" || u.Name != "Bita" || !u.IsAdmin() || u.Status() != StatusActive {
		t.Errorf("user = %+v", u)
	}
	if n := count(t, s, `SELECT count(*) FROM audit_log
		WHERE event = 'setup_completed' AND user_id = $1 AND target = '1 admin@example.com' AND source = 'web'`, u.ID); n != 1 {
		t.Error("no audit entry")
	}
}

func TestSetupReportsEveryField(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	_, err := s.Setup(t.Context(), SetupInput{Token: prepare(t, s), Email: "nope", Password: "short"})
	var fields FieldErrors
	if !errors.As(err, &fields) || len(fields) != 3 {
		t.Fatalf("got %v", err)
	}
}

func TestSetupTwiceAtOnceCreatesOneAdmin(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	token := prepare(t, s)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			in := setupInput(token)
			in.Email = string(rune('a'+i)) + "@example.com"
			_, errs[i] = s.Setup(t.Context(), in)
		})
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		} else if !errors.Is(err, ErrNotFound) {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM users"); n != 1 || succeeded != 1 {
		t.Errorf("%d users, %d successes", n, succeeded)
	}
}

func TestRestartReplacesTheSetupToken(t *testing.T) {
	pool := dbtest.Pool(t)
	old := prepare(t, NewService(pool, time.UTC))
	restarted := NewService(pool, time.UTC)
	current := prepare(t, restarted)
	if _, err := restarted.Setup(t.Context(), setupInput(old)); err == nil {
		t.Error("the old token still works")
	}
	if _, err := restarted.Setup(t.Context(), setupInput(current)); err != nil {
		t.Error(err)
	}
}

func TestSetupIsClosedForGood(t *testing.T) {
	pool := dbtest.Pool(t)
	s := NewService(pool, time.UTC)
	token := prepare(t, s)
	if needed, err := s.NeedsSetup(t.Context()); !needed || err != nil {
		t.Errorf("before: %v, %v", needed, err)
	}
	if _, err := s.Setup(t.Context(), setupInput(token)); err != nil {
		t.Fatal(err)
	}
	for name, service := range map[string]*Service{"same": s, "restarted": NewService(pool, time.UTC)} {
		if needed, err := service.NeedsSetup(t.Context()); needed || err != nil {
			t.Errorf("%s: still needs setup (%v)", name, err)
		}
		if again, err := service.PrepareSetup(t.Context()); again != "" || err != nil {
			t.Errorf("%s: new token %q, %v", name, again, err)
		}
		if _, err := service.Setup(t.Context(), setupInput(token)); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
