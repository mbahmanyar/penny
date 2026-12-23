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
	for name, ok := range map[string]bool{
		"Bita": true, strings.Repeat("گ", 100): true,
		"": false, strings.Repeat("a", 101): false, "a\x00b": false, "a\xff": false,
	} {
		if problem := nameProblem(name); (problem == "") != ok {
			t.Errorf("%q: problem = %q", name, problem)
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
