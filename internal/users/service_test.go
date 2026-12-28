package users

import (
	"strings"
	"testing"
	"time"
)

func TestStatus(t *testing.T) {
	now := time.Now()
	for want, u := range map[Status]User{
		StatusNotSetUp:    {},
		StatusActive:      {passwordHash: "x"},
		StatusDeactivated: {passwordHash: "x", DeactivatedAt: &now},
	} {
		if got := u.Status(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestEmails(t *testing.T) {
	if got := cleanEmail("  Name@Example.COM "); got != "name@example.com" {
		t.Errorf("cleanEmail = %q", got)
	}
	for email, ok := range map[string]bool{
		"name@example.com":           true,
		"first.last+tag@example.com": true,
		"":                           false,
		"name":                       false,
		"name@":                      false,
		"name <name@example.com>":    false,
		"a b@example.com":            false,
		"na\x00me@example.com":       false,
		strings.Repeat("a", 243) + "@example.com": false,
	} {
		if problem := emailProblem(email); (problem == "") != ok {
			t.Errorf("%q: problem = %q", email, problem)
		}
	}
}

func TestNames(t *testing.T) {
	const bad, hidden = "Use only letters, digits and common symbols.", "This name may hold invisible characters. Type it instead of pasting it."
	for name, want := range map[string]string{
		"Bita": "", strings.Repeat("گ", 100): "",
		"": "Enter a name.", strings.Repeat("a", 101): "Use at most 100 characters.", "a\xff": bad,
		// Control characters and those that change the direction of text are
		// refused, but no other invisible ones: some scripts and emoji need them.
		"a\x00b": hidden, "a\tb": hidden, "a\nb": hidden, "a\rb": hidden, "a\x7fb": hidden, "a\u0085b": hidden,
		"a\u202ab": hidden, "a\u202eb": hidden, "a\u2066b": hidden, "a\u2069b": hidden,
		"می\u200cشود": "", "👩\u200d💻": "", "a\u200eb\u200f": "",
	} {
		if problem := nameProblem(name); problem != want {
			t.Errorf("%q: problem = %q, want %q", name, problem, want)
		}
	}
}

func TestSeesAllLinks(t *testing.T) {
	for _, tc := range []struct {
		user User
		want bool
	}{
		{User{Role: RoleAdmin}, true},
		{User{Role: RoleAdmin, OwnLinksOnly: true}, false},
		{User{Role: RoleUser}, false},
		{User{Role: RoleUser, OwnLinksOnly: true}, false},
		{User{}, false},
	} {
		if got := tc.user.SeesAllLinks(); got != tc.want {
			t.Errorf("%q, own links only %t: %t", tc.user.Role, tc.user.OwnLinksOnly, got)
		}
	}
}
