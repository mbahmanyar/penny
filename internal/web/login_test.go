package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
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
	for _, next := range []string{"/app/../x", "/app/..", "/app/users/../../x", "/app/./users", "/app/.", "/app//x", "/app//",
		"/app/../\\example.com/x", "/app/\\x", "/app/%5Cx", "/app/%2e%2e/x", "/app/.%2E/x", "/app/%2e%2e%2fx", "/app/%2Fx", "/app/%zz",
		"/app/.\t./x", "/app/.\n./x", "/app/../x?a=1", "/app/users#/../../../x",
		"/app/..#x", "/app/.%2e#", "/app/users#x", "/app?a=1#x", "/app/.. ", "/app/..\u00a0", "/app/a b", "/app/users%20", "/app/%00",
		"/app?\x00", "/app?a=\r\nb", "/app?a=\x7f"} {
		if got := safeNext(next); got != "/app" {
			t.Errorf("%q: got %q, want /app", next, got)
		}
	}
	for _, next := range []string{"/app/", "/app/users/", "/app/links/12/qr?format=png", "/app?q=a%2F..%2Fb&tag=x", "/app?q=%23%0A+x",
		"/app?q=../..//x\\y", "/app/analytics?range=custom&from=2026-01-05", "/app/links/1...2"} {
		if got := safeNext(next); got != next {
			t.Errorf("%q: got %q, want it unchanged", next, got)
		}
	}

	s, _ := newReadySite(t, testBase)
	// The redirect may shorten a path, so what counts is the header.
	for next, want := range map[string]string{
		"/app/../x": "/app", "/app/../\\example.com/x": "/app", "/app/%2e%2e/x": "/app", "/app/users/../../x?a=1": "/app",
		"/app/..#x": "/app", "/app/.%2e#": "/app", "/app/.. ": "/app", "/app?\x00": "/app", "/app?a=\r\nb": "/app",
		"/app/users/": "/app/users/", "/app?q=../..//x&tag=%2F..": "/app?q=../..//x&tag=%2F..",
	} {
		values := credentials("admin@example.com", testPassword)
		values.Set("next", next)
		wantRedirect(t, "login to "+next, s.post("/login", values), want)
	}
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

// Something that holds up the check, here the database, does not hold up the
// visitor for longer than the limit.
func TestSignInDoesNotWaitForever(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	if s.signInWait != unlockWait {
		t.Errorf("signing in waits for %s, a link password for %s", s.signInWait, unlockWait)
	}
	s.signInWait = 300 * time.Millisecond
	during := func(what, lock, text string, send func() *http.Request) {
		t.Helper()
		tx, err := s.pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(t.Context(), lock); err != nil {
			t.Fatal(err)
		}
		// Without a limit, the visitor gives up at some point.
		ctx, leave := context.WithCancel(t.Context())
		defer leave()
		defer time.AfterFunc(5*time.Second, leave).Stop()
		res := s.do(send().WithContext(ctx))
		wantStatus(t, what, res, http.StatusServiceUnavailable)
		wantOnPage(t, what, body(t, res), "Temporarily unavailable", text)
		if len(res.Cookies()) != 0 {
			t.Errorf("%s: sets a cookie", what)
		}
	}
	for range 6 { // one more than may fail
		during("login", "LOCK TABLE users", "Penny could not check your password in time. Please try again in a moment.", func() *http.Request {
			return s.postRequest("/login", credentials("admin@example.com", "wrong password"))
		})
	}
	const next = "a different password"
	// The time can also run out while the new password is being stored.
	const unsure = "Penny could not finish in time. Your password may already be changed, so try the new one too."
	during("change the password", "SELECT FROM users FOR UPDATE", unsure, func() *http.Request {
		r := s.postRequest("/app/settings/password", passwords(testPassword, next))
		r.AddCookie(cookie)
		return r
	})
	if n := s.count("SELECT count(*) FROM audit_log WHERE event <> 'setup_completed'"); n != 0 {
		t.Errorf("%d audit entries", n)
	}
	s.signInWait = signInWait
	wantRedirect(t, "login afterwards", s.post("/login", credentials("admin@example.com", testPassword)), "/app")
}
