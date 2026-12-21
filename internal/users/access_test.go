package users

import (
	"errors"
	"sync"
	"testing"
)

func asUser(u User) UserInput { return UserInput{Name: u.Name, Email: u.Email, Role: RoleUser} }

func TestLastActiveAdminIsProtected(t *testing.T) {
	s, admin := withAdmin(t)
	// Neither of these can manage users, so they do not count.
	if _, _, err := s.AddUser(t.Context(), admin, UserInput{Name: "Invited", Email: "invited@example.com", Role: RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	gone := addUser(t, s, "gone@example.com", RoleAdmin)
	if err := s.Deactivate(t.Context(), admin, gone.ID); err != nil {
		t.Fatal(err)
	}

	change := UserInput{Name: "Changed", Email: "changed@example.com", Role: RoleUser}
	for action, err := range map[string]error{
		"demote":     s.EditUser(t.Context(), admin, admin.ID, change),
		"deactivate": s.Deactivate(t.Context(), admin, admin.ID),
		"remove":     s.RemoveUser(t.Context(), admin, admin.ID),
	} {
		if !errors.Is(err, ErrLastAdmin) {
			t.Errorf("%s: %v", action, err)
		}
	}
	if got, err := s.GetUser(t.Context(), admin, admin.ID); err != nil || got.Email != admin.Email || got.Name != admin.Name {
		t.Errorf("the refused change was partly saved: %+v, %v", got, err)
	}
}

func TestAdminsCannotRemoveThemselves(t *testing.T) {
	s, admin := withAdmin(t)
	addUser(t, s, "other@example.com", RoleAdmin)
	if err := s.RemoveUser(t.Context(), admin, admin.ID); !errors.Is(err, ErrOwnAccount) {
		t.Errorf("got %v", err)
	}
	if err := s.EditUser(t.Context(), admin, admin.ID, asUser(admin)); err != nil {
		t.Errorf("stepping down while another admin exists: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'role_changed_to_user'"); n != 1 {
		t.Errorf("%d audit entries", n)
	}
}

func TestSimultaneousChangesLeaveAnAdmin(t *testing.T) {
	for name, change := range map[string]func(s *Service, actor, other User) error{
		"demote":     func(s *Service, a, b User) error { return s.EditUser(t.Context(), a, b.ID, asUser(b)) },
		"step down":  func(s *Service, a, _ User) error { return s.EditUser(t.Context(), a, a.ID, asUser(a)) },
		"deactivate": func(s *Service, a, b User) error { return s.Deactivate(t.Context(), a, b.ID) },
		"remove":     func(s *Service, a, b User) error { return s.RemoveUser(t.Context(), a, b.ID) },
	} {
		for range 5 {
			s, first := withAdmin(t)
			second := addUser(t, s, "second@example.com", RoleAdmin)
			var wg sync.WaitGroup
			wg.Go(func() { _ = change(s, first, second) })
			wg.Go(func() { _ = change(s, second, first) })
			wg.Wait()
			if n := count(t, s, `SELECT count(*) FROM users
				WHERE role = 'admin' AND deactivated_at IS NULL AND password_hash IS NOT NULL`); n != 1 {
				t.Errorf("%s: %d active admins, want 1", name, n)
			}
		}
	}
}

func TestDeactivateAndReactivate(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	token := link(t, s, admin, u.ID)
	for range 2 { // the second time changes nothing
		if err := s.Deactivate(t.Context(), admin, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("session: %v", err)
	}
	for range 2 {
		if err := s.Reactivate(t.Context(), admin, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old session came back: %v", err)
	}
	if _, err := s.LinkUser(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old link came back: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, goodPassword, here); err != nil {
		t.Errorf("the old password should work again: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event IN ('user_deactivated', 'user_reactivated')"); n != 2 {
		t.Errorf("%d audit entries, want 2", n)
	}
}

func TestRemoveUser(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	token := link(t, s, admin, u.ID)
	if err := s.RemoveUser(t.Context(), admin, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("session: %v", err)
	}
	if _, err := s.LinkUser(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("link: %v", err)
	}
	if err := s.RemoveUser(t.Context(), admin, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second removal: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'login' AND user_id = $1", u.ID); n != 1 {
		t.Error("the removed user's audit entries are gone")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'user_removed' AND target LIKE '%a@example.com'"); n != 1 {
		t.Error("the removal is not in the audit log")
	}
	if _, _, err := s.AddUser(t.Context(), admin, UserInput{Name: "Again", Email: u.Email, Role: RoleUser}); err != nil {
		t.Errorf("the email cannot be used again: %v", err)
	}
}
