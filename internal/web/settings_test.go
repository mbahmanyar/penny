package web

import (
	"net/url"
	"strings"
	"testing"
)

func passwords(current, next string) url.Values {
	return url.Values{"current_password": {current}, "password": {next}}
}

func TestChangePasswordThroughThePage(t *testing.T) {
	s, mine := newReadySite(t, testBase)
	other := sessionCookie(t, s.post("/login", credentials("admin@example.com", testPassword)))
	const path, next = "/app/settings/password", "a different password"

	res := s.post(path, passwords("wrong password", next), mine)
	wantStatus(t, "wrong current password", res, 422)
	if !strings.Contains(body(t, res), "This is not your current password") {
		t.Error("the problem is not shown")
	}
	wantStatus(t, "the other browser is still logged in", s.get("/app", other), 200)

	wantRedirect(t, "change", s.post(path, passwords(testPassword, next), mine), "/app/settings?done=password")
	wantStatus(t, "this browser", s.get("/app/settings?done=password", mine), 200)
	wantRedirect(t, "the other browser", s.get("/app", other), "/login?next=%2Fapp")
}

func TestCurrentPasswordIsLimited(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	for range 5 {
		s.post("/app/settings/password", passwords("wrong password", "a different password"), cookie)
	}
	res := s.post("/app/settings/password", passwords(testPassword, "a different password"), cookie)
	wantStatus(t, "after 5 wrong attempts", res, 429)
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
}

func TestLogOutEverywhereThroughThePage(t *testing.T) {
	s, mine := newReadySite(t, testBase)
	other := sessionCookie(t, s.post("/login", credentials("admin@example.com", testPassword)))
	wantRedirect(t, "log out", s.post("/app/settings/logout-everywhere", nil, mine), "/login")
	wantRedirect(t, "this browser", s.get("/app", mine), "/login?next=%2Fapp")
	wantRedirect(t, "the other browser", s.get("/app", other), "/login?next=%2Fapp")
}
