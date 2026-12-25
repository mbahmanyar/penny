package web

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"penny/internal/links"
)

func htmlEscape(text string) string { return strings.ReplaceAll(html.EscapeString(text), "+", "&#43;") }

// Penny's own pages win over short links, so nobody may choose their names.
func TestEveryRouteIsReserved(t *testing.T) {
	s := newSite(t, testBase)
	for _, r := range s.engine.Routes() {
		first := strings.Split(r.Path, "/")[1]
		if r.Path != "/" && r.Path != slugPath && !links.Reserved(first) {
			t.Errorf("%s: %q is not a reserved slug", r.Path, first)
		}
	}
}

func TestOnlyPublicRoutesAnswerOnOtherHosts(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, map[string][]string{"slug": {"sale"}})
	public := map[string]int{
		slugPath: 302, "/": 302, staticPath: 200, healthPath: 200,
	}
	fill := strings.NewReplacer(":slug", "sale", "*file", "app.css", ":id", "1", ":token", "x")
	for _, r := range s.engine.Routes() {
		want, ok := public[r.Path]
		switch {
		case !ok:
			want = 404
		case r.Path == slugPath && r.Method == http.MethodPost: // a password form, answered with "see other"
			want = http.StatusSeeOther
		}
		for _, host := range []string{"old.example.com", "links.example.com:8080", "203.0.113.5"} {
			req := s.postRequest(fill.Replace(r.Path), nil)
			req.Method, req.Host = r.Method, host
			req.AddCookie(admin)
			res := s.do(req)
			wantStatus(t, r.Method+" "+r.Path+" on "+host, res, want)
			if want == 404 && strings.Contains(body(t, res), `"/app`) {
				t.Errorf("%s on %s: leads to the dashboard", r.Path, host)
			}
		}
	}
}

// Everything under /app is for people who are signed in. Without a session, it
// leads to the login page and sends nothing else.
func TestDashboardRoutesNeedASession(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, map[string][]string{"slug": {"sale"}})
	missing := map[string]bool{"/app/analytics": true, "/app/analytics.csv": true, "/app/links/:id/clicks.csv": true}
	for _, r := range s.engine.Routes() {
		if r.Path != "/app" && !strings.HasPrefix(r.Path, "/app/") {
			continue
		}
		delete(missing, r.Path)
		path := strings.ReplaceAll(r.Path, ":id", "1")
		req := s.postRequest(path, nil)
		req.Method = r.Method
		res := s.do(req)
		to := "/login"
		if r.Method == http.MethodGet {
			to += "?next=" + url.QueryEscape(path)
		}
		wantRedirect(t, r.Method+" "+r.Path, res, to)
		if got := res.Header.Get("Content-Disposition"); got != "" {
			t.Errorf("%s %s: sends a file: %q", r.Method, r.Path, got)
		}
		if strings.Contains(body(t, res), "sale") {
			t.Errorf("%s %s: shows a link", r.Method, r.Path)
		}
	}
	if len(missing) > 0 {
		t.Errorf("these routes are not there: %v", missing)
	}
}

// Methods that Penny never answers are unknown pages, on every host and path.
func TestOtherMethodsAreUnknown(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, map[string][]string{"slug": {"sale"}})
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, "PROPFIND"} {
		for _, path := range []string{"/sale", "/", "/static/app.css", "/healthz", "/app", "/app/links/1", "/login"} {
			for _, host := range []string{"links.example.com", "old.example.com"} {
				req := s.postRequest(path, nil)
				req.Method, req.Host = method, host
				req.AddCookie(admin)
				res := s.do(req)
				wantStatus(t, method+" "+path+" on "+host, res, 404)
				if res.Header.Get("Location") != "" {
					t.Errorf("%s %s on %s: leads to %s", method, path, host, res.Header.Get("Location"))
				}
			}
		}
	}
}

func TestShortLinksBeforeSetup(t *testing.T) {
	s := newSite(t, testBase)
	wantStatus(t, "unknown short link", s.visit(http.MethodGet, "links.example.com", "/sale"), 404)
}
