package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func credentials(email, password string) url.Values {
	return url.Values{"email": {email}, "password": {password}}
}

func TestLogin(t *testing.T) {
	s, _ := newReadySite(t, testBase)
	wantStatus(t, "form", s.get("/login"), 200)
	res := s.post("/login", credentials(" Admin@EXAMPLE.com ", testPassword))
	wantRedirect(t, "login", res, "/app")
	wantStatus(t, "/app", s.get("/app", sessionCookie(t, res)), 200)
}

func TestFailedLoginsLookTheSame(t *testing.T) {
	s, _ := newReadySite(t, testBase)
	pages := map[string]string{}
	for _, email := range []string{"admin@example.com", "nobody@example.com"} {
		res := s.post("/login", credentials(email, "wrong password"))
		wantStatus(t, email, res, 422)
		page := body(t, res)
		if strings.Contains(page, "wrong password") {
			t.Error("the password was sent back")
		}
		pages[strings.ReplaceAll(page, email, "")] = email
	}
	if len(pages) != 1 {
		t.Error("the page differs between a known and an unknown email")
	}
}

func TestLoginLimit(t *testing.T) {
	s, _ := newReadySite(t, testBase)
	for range 5 {
		wantStatus(t, "failure", s.post("/login", credentials("admin@example.com", "wrong password")), 422)
	}
	res := s.post("/login", credentials("admin@example.com", testPassword))
	wantStatus(t, "right password after the limit", res, 429)
	if after, err := strconv.Atoi(res.Header.Get("Retry-After")); err != nil || after < 1 || after > 900 {
		t.Errorf("Retry-After = %q", res.Header.Get("Retry-After"))
	}
	if !strings.Contains(body(t, res), "Try again in 15 minutes") {
		t.Error("the page does not say when to try again")
	}
	r := s.postRequest("/login", credentials("admin@example.com", testPassword))
	r.RemoteAddr = "198.51.100.20:1"
	w := s.doFrom(r)
	wantRedirect(t, "the owner, from another address", w, "/app")
}

func TestLoginReturnsOnlyToPenny(t *testing.T) {
	for next, want := range map[string]string{
		"/app/users?a=1": "/app/users?a=1", "/app?x=1": "/app?x=1", "/app": "/app",
		"": "/app", "https://evil.example": "/app", "//evil.example": "/app", "/\\evil.example": "/app",
		"/application": "/app", "/login": "/app", "javascript:alert(1)": "/app",
	} {
		if got := safeNext(next); got != want {
			t.Errorf("%q: got %q, want %q", next, got, want)
		}
	}
	s, _ := newReadySite(t, testBase)
	values := credentials("admin@example.com", testPassword)
	values.Set("next", "/app/settings")
	wantRedirect(t, "login", s.post("/login", values), "/app/settings")
	if !strings.Contains(body(t, s.get("/login?next=%2Fapp%2Fsettings")), `name="next" value="/app/settings"`) {
		t.Error("the form forgets where to go")
	}
}

func TestLogoutEndsTheSession(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	res := s.post("/logout", nil, cookie)
	wantRedirect(t, "logout", res, "/login")
	if c := sessionCookie(t, res); c.MaxAge >= 0 {
		t.Error("the cookie is kept")
	}
	wantRedirect(t, "a copied cookie", s.get("/app", cookie), "/login?next=%2Fapp")
	wantRedirect(t, "logout without a session", s.post("/logout", nil), "/login")
	wantStatus(t, "GET /logout", s.get("/logout"), http.StatusNotFound)
}
