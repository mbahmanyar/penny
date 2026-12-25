package links

import (
	"errors"
	"strings"
	"testing"

	"penny/internal/users"
)

func storedHash(t *testing.T, s *Service, id int64) *string {
	t.Helper()
	var hash *string
	if err := s.pool.QueryRow(t.Context(), "SELECT password_hash FROM links WHERE id = $1", id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestLinkPasswordRules(t *testing.T) {
	s, _, ali, _ := start(t)
	for what, password := range map[string]string{
		"3 characters": "abc", "129 characters": strings.Repeat("a", 129), "control character": "open\nsesame",
		"3 non-Latin characters": "گلی",
	} {
		_, err := s.Create(t.Context(), ali, Input{Destination: page, Password: password})
		wantProblem(t, what, err, "password")
	}
	for what, password := range map[string]string{
		"4 characters": "abcd", "128 characters": strings.Repeat("a", 128), "spaces kept": " open sesame ",
		"4 non-Latin characters": "گلین",
	} {
		link := create(t, s, ali, Input{Password: password})
		if !link.HasPassword {
			t.Errorf("%s: no password", what)
		}
		hash := storedHash(t, s, link.ID)
		if hash == nil || !strings.HasPrefix(*hash, "$argon2id$") || strings.Contains(*hash, password) {
			t.Fatalf("%s: stored as %v", what, hash)
		}
		if ok, err := s.hasher.Verify(t.Context(), *hash, password); !ok || err != nil {
			t.Errorf("%s: the password as typed does not match (%v)", what, err)
		}
		if ok, _ := s.hasher.Verify(t.Context(), *hash, strings.TrimSpace(strings.ToUpper(password))); ok && password != strings.TrimSpace(strings.ToUpper(password)) {
			t.Errorf("%s: letter case or spaces were ignored", what)
		}
	}
	if link := create(t, s, ali, Input{}); link.HasPassword || storedHash(t, s, link.ID) != nil {
		t.Error("a link created without a password has one")
	}
}

func TestChangeLinkPassword(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale", Password: "first one"})
	first := *storedHash(t, s, link.ID)

	check(t, "keep", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Title: "New"}))
	if got := storedHash(t, s, link.ID); got == nil || *got != first {
		t.Error("an empty password field changed the password")
	}
	check(t, "replace", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Password: "second one"}))
	second := storedHash(t, s, link.ID)
	if second == nil || *second == first {
		t.Fatal("the password was not replaced")
	}
	wantProblem(t, "both", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Password: "third one", RemovePassword: true}), "password")
	if got := storedHash(t, s, link.ID); got == nil || *got != *second {
		t.Error("a refused change touched the password")
	}
	if err := s.Edit(t.Context(), admin, link.ID, Input{Destination: page, RemovePassword: true}); !errors.Is(err, ErrOwnerOnly) {
		t.Errorf("the admin removed the password: %v", err)
	}
	if got := storedHash(t, s, link.ID); got == nil || *got != *second {
		t.Error("the admin's refused change touched the password")
	}
	check(t, "remove", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, RemovePassword: true}))
	if got, _ := s.Get(t.Context(), ali, link.ID); got.HasPassword || storedHash(t, s, link.ID) != nil {
		t.Error("the password was not removed")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("%d audit entries for the owner's own changes", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE target LIKE '%one%'"); n != 0 {
		t.Error("a password is in the audit log")
	}
	if err := s.Edit(t.Context(), ali, 99, Input{Destination: page, Password: "x"}); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("unknown link with a bad password: %v", err)
	}
}
