package users

import (
	"errors"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

func TestChangePassword(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	mine, err1 := s.SignIn(t.Context(), u.Email, goodPassword, here)
	other, err2 := s.SignIn(t.Context(), u.Email, goodPassword, elsewhere)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}

	var problems FieldErrors
	err := s.ChangePassword(t.Context(), u, mine, "wrong password", newPassword, here)
	if !errors.As(err, &problems) || problems["current_password"] == "" {
		t.Errorf("wrong current password: %v", err)
	}
	err = s.ChangePassword(t.Context(), u, mine, goodPassword, "short", here)
	if !errors.As(err, &problems) || problems["password"] == "" {
		t.Errorf("short new password: %v", err)
	}
	if _, err := s.UserBySession(t.Context(), other); err != nil {
		t.Errorf("a refused change ended a session: %v", err)
	}

	if err := s.ChangePassword(t.Context(), u, mine, goodPassword, newPassword, here); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), mine); err != nil {
		t.Errorf("this session: %v", err)
	}
	if _, err := s.UserBySession(t.Context(), other); !errors.Is(err, ErrNotFound) {
		t.Errorf("other session: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, newPassword, here); err != nil {
		t.Errorf("new password: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'password_changed' AND user_id = $1", u.ID); n != 1 {
		t.Errorf("%d audit entries", n)
	}
}

func TestWrongCurrentPasswordsCountTowardsTheLimit(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	for range pairLimit {
		_ = s.ChangePassword(t.Context(), u, "", "wrong password", newPassword, here)
	}
	if err := s.ChangePassword(t.Context(), u, "", goodPassword, newPassword, here); !errors.As(err, &TooManyAttempts{}) {
		t.Errorf("got %v", err)
	}
}

func TestLogOutEverywhere(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u, someone := addUser(t, s, "a@example.com", RoleUser), addUser(t, s, "b@example.com", RoleUser)
	for _, email := range []string{u.Email, u.Email, someone.Email} {
		if _, err := s.SignIn(t.Context(), email, goodPassword, here); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.LogOutEverywhere(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions WHERE user_id = $1", u.ID); n != 0 {
		t.Errorf("%d sessions left", n)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions"); n != 1 {
		t.Error("someone else was signed out")
	}
}
