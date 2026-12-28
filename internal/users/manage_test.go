package users

import (
	"errors"
	"testing"
)

func TestOnlyAdminsManageUsers(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	other := addUser(t, s, "other@example.com", RoleAdmin)
	// admin still says that it is one, as a request in progress would.
	if err := s.EditUser(t.Context(), other, admin.ID, asUser(admin)); err != nil {
		t.Fatal(err)
	}
	in := UserInput{Name: "X", Email: "x@example.com", Role: RoleAdmin}
	for name, actor := range map[string]User{"user": u, "nobody": {}, "admin demoted a moment ago": admin} {
		_, _, addErr := s.AddUser(t.Context(), actor, in)
		_, _, linkErr := s.CreateLink(t.Context(), actor, other.ID)
		for action, err := range map[string]error{
			"add": addErr, "link": linkErr,
			"edit":       s.EditUser(t.Context(), actor, u.ID, in),
			"deactivate": s.Deactivate(t.Context(), actor, other.ID),
			"reactivate": s.Reactivate(t.Context(), actor, other.ID),
			"remove":     s.RemoveUser(t.Context(), actor, other.ID),
		} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s, %s: %v", name, action, err)
			}
		}
	}
	if _, err := s.ListUsers(t.Context(), u); !errors.Is(err, ErrNotFound) {
		t.Errorf("list: %v", err)
	}
	if _, err := s.GetUser(t.Context(), u, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM users WHERE deactivated_at IS NULL"); n != 3 {
		t.Errorf("%d users, want 3 unchanged", n)
	}
}

func TestAddUser(t *testing.T) {
	s, admin := withAdmin(t)
	u, token, err := s.AddUser(t.Context(), admin, UserInput{Name: " New ", Email: " New@Example.com ", Role: RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	if u.Name != "New" || u.Email != "new@example.com" || u.Status() != StatusNotSetUp {
		t.Errorf("user = %+v", u)
	}
	if _, err := s.UseLink(t.Context(), token, newPassword); err != nil {
		t.Errorf("the link does not work: %v", err)
	}
	list, err := s.ListUsers(t.Context(), admin)
	if err != nil || len(list) != 2 {
		t.Errorf("list = %v, %v", list, err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'user_created' AND user_id = $1", admin.ID); n != 1 {
		t.Errorf("%d audit entries", n)
	}
}

func TestAddUserProblems(t *testing.T) {
	s, admin := withAdmin(t)
	for field, in := range map[string]UserInput{
		"email": {Name: "X", Email: "ADMIN@example.com", Role: RoleUser},
		"name":  {Name: "  ", Email: "x@example.com", Role: RoleUser},
		"role":  {Name: "X", Email: "x@example.com", Role: "owner"},
	} {
		_, _, err := s.AddUser(t.Context(), admin, in)
		var problems FieldErrors
		if !errors.As(err, &problems) || problems[field] == "" || len(problems) != 1 {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestEditUserKeepsPasswordAndSessions(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "tpyo@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EditUser(t.Context(), admin, u.ID, UserInput{Name: "Fixed", Email: "typo@example.com", Role: RoleUser}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserBySession(t.Context(), session); err != nil || got.Name != "Fixed" {
		t.Errorf("session: %+v, %v", got, err)
	}
	if _, err := s.SignIn(t.Context(), "typo@example.com", goodPassword, here); err != nil {
		t.Errorf("new email: %v", err)
	}
	if _, err := s.SignIn(t.Context(), "tpyo@example.com", goodPassword, here); !errors.Is(err, ErrWrongCredentials) {
		t.Errorf("old email: %v", err)
	}
	if n := count(t, s, `SELECT count(*) FROM audit_log WHERE event = 'email_changed'
		AND target LIKE '%tpyo@example.com to typo@example.com'`); n != 1 {
		t.Error("no audit entry")
	}
	if err := s.EditUser(t.Context(), admin, u.ID, UserInput{Name: "X", Email: "Admin@example.com", Role: RoleUser}); !errors.As(err, &FieldErrors{}) {
		t.Errorf("duplicate email: %v", err)
	}
	if err := s.EditUser(t.Context(), admin, 999, UserInput{Name: "X", Email: "x@example.com", Role: RoleUser}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}

// A name that was stored before it was refused is still shown, and saving it
// again says what is wrong with it.
func TestStoredNameWithAControlCharacter(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	if _, err := s.pool.Exec(t.Context(), "UPDATE users SET name = $1 WHERE id = $2", "A\tB", u.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetUser(t.Context(), admin, u.ID); err != nil || got.Name != "A\tB" {
		t.Errorf("got %q, %v", got.Name, err)
	}
	in := UserInput{Name: "A\tB", Email: u.Email, Role: RoleUser}
	_, _, addErr := s.AddUser(t.Context(), admin, UserInput{Name: "A\nB", Email: "b@example.com", Role: RoleUser})
	for what, err := range map[string]error{"add": addErr, "edit": s.EditUser(t.Context(), admin, u.ID, in)} {
		var problems FieldErrors
		if !errors.As(err, &problems) || problems["name"] != "This name may hold invisible characters. Type it instead of pasting it." {
			t.Errorf("%s: %v", what, err)
		}
	}
	in.Name = "AB"
	if err := s.EditUser(t.Context(), admin, u.ID, in); err != nil {
		t.Error(err)
	}
}
