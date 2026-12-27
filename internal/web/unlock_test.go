package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// unlockRequest posts a password to a short address on a host.
func (s *site) unlockRequest(host, path, password string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(url.Values{"password": {password}}.Encode()))
	r.Host = host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return r
}

func (s *site) unlock(path, password string) *http.Response {
	return s.do(s.unlockRequest("links.example.com", path, password))
}

func unlockCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if strings.Contains(c.Name, "penny_unlock_") {
			return c
		}
	}
	t.Fatalf("no unlock cookie, status %d", res.StatusCode)
	return nil
}

func TestPasswordPageForVisitors(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"sale"}, "title": {"Private title"}, "utm_source": {"x"}, "password": {"open sesame"}})
	s.addLink(admin, url.Values{"slug": {"open"}})

	var pages []string
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		res := s.visit(method, "links.example.com", "/sale?src=qr")
		wantStatus(t, method, res, 200)
		if res.Header.Get("Cache-Control") != "private, no-store" || len(res.Cookies()) != 0 {
			t.Errorf("%s: headers %v", method, res.Header)
		}
		if got := res.Header.Get("Content-Security-Policy"); !strings.Contains(got, "form-action 'self' http: https:") {
			t.Errorf("%s: content policy %q", method, got)
		}
		pages = append(pages, body(t, res))
	}
	page := pages[0]
	wantOnPage(t, "password page", page, `method="post"`, `name="password"`, `type="password"`)
	wantNotOnPage(t, "password page", page, "Private title", "private-page", "Bita", `"/app`, "action=")
	if got := s.get("/app", admin).Header.Get("Content-Security-Policy"); !strings.Contains(got, "form-action 'self';") {
		t.Errorf("other pages: content policy %q", got)
	}

	res := s.unlock("/sale?src=qr", "open sesame")
	wantRedirect(t, "right password", res, target+"?utm_source=x")
	wantStatus(t, "right password", res, http.StatusSeeOther)
	if _, found := res.Header["Referrer-Policy"]; found {
		t.Error("the redirect hides where the visitor came from")
	}
	cookie := unlockCookie(t, res)
	if cookie.Name != "__Host-penny_unlock_sale" || cookie.Path != "/" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 86400 || strings.Contains(cookie.Value, "sesame") {
		t.Errorf("cookie %+v", cookie)
	}
	for _, path := range []string{"/sale", "/SALE"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Host = "links.example.com"
		r.AddCookie(cookie)
		wantRedirect(t, "unlocked "+path, s.do(r), target+"?utm_source=x")
	}

	for name, tc := range map[string]struct {
		password string
		status   int
		text     string
	}{
		"wrong": {"open sesame!", 422, "Wrong password"},
		"empty": {"", 422, "Enter the password"},
	} {
		res := s.unlock("/sale", tc.password)
		wantStatus(t, name, res, tc.status)
		wantOnPage(t, name, body(t, res), tc.text, `name="password"`)
		if len(res.Cookies()) != 0 {
			t.Errorf("%s: sets a cookie", name)
		}
	}
	wantStatus(t, "unknown", s.unlock("/unknown", "open sesame"), 404)
	wantRedirect(t, "no password", s.unlock("/open", "anything"), target)
	wantRedirect(t, "malformed query", s.unlock("/sale?x=%zz&a;b", "open sesame"), target+"?utm_source=x")
	wantRedirect(t, "old host", s.do(s.unlockRequest("old.example.net", "/sale", "open sesame")), target+"?utm_source=x")

	forged := s.unlockRequest("links.example.com", "/sale", "open sesame")
	forged.Header.Set("Sec-Fetch-Site", "cross-site")
	forged.Header.Set("Origin", "https://evil.example")
	wantStatus(t, "from another site", s.do(forged), 403)

	logs := s.logs.String()
	for _, private := range []string{"sesame", "/sale", "private-page", visitor} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
}

func TestWrongPasswordLimitOnThePage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"sale"}, "password": {"open sesame"}})
	for range 5 {
		wantStatus(t, "wrong", s.unlock("/sale", "wrong"), 422)
	}
	res := s.unlock("/sale", "open sesame")
	wantStatus(t, "limit", res, 429)
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	wantOnPage(t, "limit", body(t, res), "Try again in 10 minutes")
}

func TestUnlockCookieOnPlainHTTP(t *testing.T) {
	s, admin := newReadySite(t, "http://localhost:8080")
	s.addLink(admin, url.Values{"slug": {"sale"}, "password": {"open sesame"}})
	r := s.unlockRequest("localhost:8080", "/sale", "open sesame")
	cookie := unlockCookie(t, s.do(r))
	if cookie.Name != "penny_unlock_sale" || cookie.Secure {
		t.Errorf("cookie %+v", cookie)
	}
}

func TestPasswordInTheDashboard(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}, "password": {"open sesame"}})
	plain := s.addLink(admin, url.Values{"slug": {"plain"}})

	form := body(t, s.get(path+"/edit", admin))
	wantOnPage(t, "edit form", form, `name="password"`, `name="remove_password"`, "A password is set", "longer ones are safer")
	wantNotOnPage(t, "edit form", form, "sesame")
	wantNotOnPage(t, "form without a password", body(t, s.get(plain+"/edit", admin)), `name="remove_password"`)
	create := body(t, s.get("/app/links/new", admin))
	wantNotOnPage(t, "create form", create, `name="remove_password"`)
	wantOnPage(t, "create form", create, "longer ones are safer")
	wantOnPage(t, "link page", body(t, s.get(path, admin)), "Password")
	wantOnPage(t, "list", body(t, s.get("/app", admin)), "Password")

	res := s.post(path, url.Values{"destination": {"nope"}, "password": {"new secret"}}, admin)
	wantStatus(t, "bad edit", res, 422)
	page := body(t, res)
	wantOnPage(t, "bad edit", page, "Enter the new password again")
	wantNotOnPage(t, "bad edit", page, "new secret")

	wantRedirect(t, "remove", s.post(path, url.Values{"destination": {target}, "remove_password": {"1"}}, admin), path+"?done=saved")
	wantRedirect(t, "removed", s.get("/sale"), target)
}
