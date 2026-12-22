package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"penny/internal/db"
	"penny/internal/db/dbtest"
	"penny/internal/destination/examples"
)

const target = "https://example.com/private-page"

// visit opens an address as someone without an account, on any host.
func (s *site) visit(method, host, path string) *http.Response {
	r := httptest.NewRequest(method, "/", nil)
	r.URL, r.RequestURI = &url.URL{Path: path}, path
	if before, query, ok := strings.Cut(path, "?"); ok {
		r.URL.Path, r.URL.RawQuery = before, query
	}
	r.Host = host
	return s.do(r)
}

// addLink creates a link through the pages and returns the path to change it.
func (s *site) addLink(cookie *http.Cookie, values url.Values) string {
	s.t.Helper()
	if values.Get("destination") == "" {
		values.Set("destination", target)
	}
	res := s.post("/app/links", values, cookie)
	path, ok := strings.CutSuffix(res.Header.Get("Location"), "?done=created")
	if res.StatusCode != http.StatusSeeOther || !ok {
		s.t.Fatalf("create: status %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	return path
}

func TestShortLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"active"}, "title": {"Private title"}, "utm_source": {"x"}})
	disabled := s.addLink(admin, url.Values{"slug": {"disabled"}, "title": {"Private title"}})
	deleted := s.addLink(admin, url.Values{"slug": {"deleted"}})
	wantRedirect(t, "disable", s.post(disabled+"/disable", nil, admin), "/app?done=disabled")
	wantRedirect(t, "delete", s.post(deleted+"/delete", nil, admin), "/app?done=deleted")

	for path, want := range map[string]int{
		"/active": 302, "/ACTIVE": 302, "/active?fbclid=1": 302, "/active?x=%zz&a;b": 302,
		"/disabled": 410, "/Disabled?x=%zz": 410,
		"/deleted": 404, "/unknown": 404, "/active/": 404, "/active/more": 404, "/a": 404, "/active.html": 404, "/سلام": 404,
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			res := s.visit(method, "links.example.com", path)
			name := method + " " + path
			if method == http.MethodHead && res.StatusCode != want {
				t.Errorf("%s: status %d, want %d", name, res.StatusCode, want)
			}
			wantStatus(t, name, res, want)
			if got := res.Header.Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("%s: Cache-Control = %q", name, got)
			}
			if len(res.Cookies()) != 0 {
				t.Errorf("%s: sets a cookie", name)
			}
			if want == 302 {
				if got := res.Header.Get("Location"); got != target+"?utm_source=x" {
					t.Errorf("%s: leads to %q", name, got)
				}
				if _, found := res.Header["Referrer-Policy"]; found {
					t.Errorf("%s: hides where the visitor came from", name)
				}
				continue
			}
			page := body(t, res)
			for _, private := range []string{"private-page", "Private title", "Bita", `"/app`} {
				if strings.Contains(page, private) {
					t.Errorf("%s: the page contains %q", name, private)
				}
			}
		}
	}
	if gone, unknown := body(t, s.visit("GET", "links.example.com", "/deleted")), body(t, s.visit("GET", "links.example.com", "/unknown")); gone != unknown {
		t.Error("a deleted link can be told apart from an unknown one")
	}
	wantRedirect(t, "POST without a password", s.post("/active", url.Values{}), target+"?utm_source=x")

	logs := s.logs.String()
	for _, private := range []string{"/active", "private-page", "Private title", "fbclid", visitor} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
	if !strings.Contains(logs, `"route":"/:slug"`) {
		t.Error("short links are not logged at all")
	}
}

func TestUnusualDestinations(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	for _, e := range examples.All {
		values := url.Values{"slug": {"example"}, "destination": {e.Address}}
		for _, p := range e.UTM.Params() {
			values.Set(p.Name, p.Value)
		}
		s.addLink(admin, values)
		res := s.visit("GET", "links.example.com", "/example")
		if got := res.Header.Get("Location"); got != e.Want {
			t.Errorf("%s\n leads to %s\n    want %s", e.Address, got, e.Want)
		}
		preview := s.post("/app/links/preview", values, admin)
		wantStatus(t, "preview", preview, 200)
		if got := body(t, preview); got != `<span class="wrap">`+htmlEscape(e.Want)+`</span>` {
			t.Errorf("%s: the preview shows %s", e.Address, got)
		}
		if _, err := s.pool.Exec(t.Context(), "TRUNCATE links, clicks"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestShortLinksWithoutADatabase(t *testing.T) {
	pool := dbtest.Empty(t)
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	s := newSiteOn(t, testBase, pool)
	pool.Close()
	res := s.visit("GET", "links.example.com", "/anything")
	wantStatus(t, "short link", res, 503)
	if page := body(t, res); !strings.Contains(page, "try again") || strings.Contains(page, "pool") {
		t.Errorf("page = %s", page)
	}
	if got := res.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
}

func TestBareDomain(t *testing.T) {
	s := newSite(t, testBase)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, host := range []string{"links.example.com", "old.example.com"} {
			s.root = ""
			wantRedirect(t, "dashboard", s.visit(method, host, "/"), testBase+"/app")
			s.root = "https://www.example.com/?a=1"
			res := s.visit(method, host, "/?x=%zz")
			wantRedirect(t, "main website", res, s.root)
			if _, found := res.Header["Referrer-Policy"]; found || res.Header.Get("Cache-Control") != "private, no-store" {
				t.Errorf("headers = %v", res.Header)
			}
		}
	}
}
