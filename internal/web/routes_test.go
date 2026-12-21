package web

import (
	"html"
	"net/http"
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

func TestShortLinksBeforeSetup(t *testing.T) {
	s := newSite(t, testBase)
	wantStatus(t, "unknown short link", s.visit(http.MethodGet, "links.example.com", "/sale"), 404)
}
