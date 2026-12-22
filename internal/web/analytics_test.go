package web

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"penny/internal/analytics"
)

// recorded returns what one request adds to the clicks: how many, and how many
// of them are scans. The request gets a recorder of its own, which is stopped
// to have the clicks written.
func (s *site) recorded(request func()) (clicks, scans int) {
	s.t.Helper()
	before, scansBefore := s.count("SELECT count(*) FROM clicks"), s.count("SELECT count(*) FROM clicks WHERE is_qr")
	shared := s.recorder
	s.recorder = analytics.NewRecorder(s.pool, s.baseURL.Hostname(), s.zone, s.log)
	request()
	stopRecorder(s.recorder)
	s.recorder = shared
	return s.count("SELECT count(*) FROM clicks") - before, s.count("SELECT count(*) FROM clicks WHERE is_qr") - scansBefore
}

func stopRecorder(r *analytics.Recorder) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r.Stop(ctx)
}

func TestWhatCounts(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	const host, password = "links.example.com", "open sesame"
	s.addLink(admin, url.Values{"slug": {"open"}})
	s.addLink(admin, url.Values{"slug": {"locked"}, "password": {password}})
	s.addLink(admin, url.Values{"slug": {"limited"}, "password": {password}})
	for _, slug := range []string{"fallback", "fallback-locked", "expired"} {
		values := url.Values{"slug": {slug}, "expires_at": {"2099-01-01T12:00"}}
		if slug != "expired" {
			values.Set("fallback_url", "https://example.com/offers")
		}
		if slug == "fallback-locked" {
			values.Set("password", password)
		}
		s.addLink(admin, values)
		s.expire(slug)
	}
	s.post(s.addLink(admin, url.Values{"slug": {"disabled"}})+"/disable", nil, admin)
	s.post(s.addLink(admin, url.Values{"slug": {"deleted"}})+"/delete", nil, admin)
	// Clicks of the shared recorder would be written at any time.
	var proof *http.Cookie
	s.recorded(func() { proof = unlockCookie(t, s.unlock("/locked", password)) })
	for range 5 {
		s.unlock("/limited", "wrong")
	}

	get := func(path string) func() *http.Response {
		return func() *http.Response { return s.visit(http.MethodGet, host, path) }
	}
	head := func(path string) func() *http.Response {
		return func() *http.Response { return s.visit(http.MethodHead, host, path) }
	}
	post := func(path, password string) func() *http.Response {
		return func() *http.Response { return s.unlock(path, password) }
	}
	for _, tc := range []struct {
		name          string
		request       func() *http.Response
		status        int
		clicks, scans int
	}{
		{"GET", get("/open"), 302, 1, 0},
		{"GET on an old host", func() *http.Response { return s.visit(http.MethodGet, "old.example.net", "/OPEN") }, 302, 1, 0},
		{"GET with the unlock cookie", func() *http.Response { return s.get("/locked", proof) }, 302, 1, 0},
		{"right password", post("/locked", password), 303, 1, 0},
		{"no password set", post("/open", ""), 303, 1, 0},

		{"scan", get("/open?src=qr"), 302, 1, 1},
		{"scan with more parameters", get("/open?a=1&src=qr&x=%zz"), 302, 1, 1},
		{"scan and right password", post("/locked?src=qr", password), 303, 1, 1},
		{"src=QR", get("/open?src=QR"), 302, 1, 0},
		{"src twice", get("/open?src=qr&src=qr"), 302, 1, 0},
		{"two different src", get("/open?src=qr&src=x"), 302, 1, 0},
		{"src=qr1", get("/open?src=qr1"), 302, 1, 0},
		{"empty src", get("/open?src="), 302, 1, 0},
		{"SRC=qr", get("/open?SRC=qr"), 302, 1, 0},

		{"fallback", get("/fallback"), 302, 0, 0},
		{"fallback with POST", post("/fallback", ""), 303, 0, 0},
		{"fallback with a password", post("/fallback-locked", password), 303, 0, 0},
		{"password page", get("/locked?src=qr"), 200, 0, 0},
		{"wrong password", post("/locked", "wrong"), 422, 0, 0},
		{"empty password", post("/locked", ""), 422, 0, 0},
		{"too many passwords", post("/limited", password), 429, 0, 0},
		{"from another site", func() *http.Response {
			r := s.unlockRequest(host, "/locked", password)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			return s.do(r)
		}, 403, 0, 0},
		{"unknown", get("/unknown"), 404, 0, 0},
		{"deleted", get("/deleted"), 404, 0, 0},
		{"disabled", get("/disabled"), 410, 0, 0},
		{"expired", get("/expired"), 410, 0, 0},
		{"disabled with POST", post("/disabled", ""), 410, 0, 0},
		{"HEAD", head("/open"), 302, 0, 0},
		{"HEAD of a scan", head("/open?src=qr"), 302, 0, 0},
		{"HEAD of a fallback", head("/fallback"), 302, 0, 0},
		{"bare domain", get("/"), 302, 0, 0},
		{"dashboard", func() *http.Response { return s.get("/app", admin) }, 200, 0, 0},
		{"static file", get("/static/app.css"), 200, 0, 0},
		{"health check", get("/healthz"), 200, 0, 0},
	} {
		clicks, scans := s.recorded(func() {
			res := tc.request()
			wantStatus(t, tc.name, res, tc.status)
			for _, c := range res.Cookies() {
				if c.Name != proof.Name {
					t.Errorf("%s: sets the cookie %s", tc.name, c.Name)
				}
			}
		})
		if clicks != tc.clicks || scans != tc.scans {
			t.Errorf("%s: %d clicks and %d scans, want %d and %d", tc.name, clicks, scans, tc.clicks, tc.scans)
		}
	}

	if clicks, _ := s.recorded(func() {
		ctx, cancel := context.WithCancel(t.Context())
		cancel() // the lookup fails, as without a database
		r := s.postRequest("/open", nil).WithContext(ctx)
		wantStatus(t, "no database", s.do(r), 503)
	}); clicks != 0 {
		t.Errorf("a visit without a database is counted %d times", clicks)
	}
}

func TestWhatAClickHolds(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"first"}})
	s.addLink(admin, url.Values{"slug": {"sale"}})
	s.proxy = testProxy
	const browser = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36"
	visit := func(from, forwarded, referrer string) {
		r := s.postRequest("/sale?src=qr", nil)
		r.RemoteAddr = from
		r.Header.Set("X-Forwarded-For", forwarded)
		r.Header.Set("User-Agent", browser)
		r.Header.Set("Referer", referrer)
		r.Host = "old.example.net:8443"
		wantStatus(t, "visit", s.doFrom(r), 303)
	}
	if clicks, _ := s.recorded(func() {
		visit("192.0.2.1:1", "198.51.100.1", "https://news.example.org/private?q=1")
		visit("192.0.2.2:1", "198.51.100.1", "https://old.example.net/sale")
		visit("192.0.2.1:1", "198.51.100.2", "https://links.example.com/sale")
	}); clicks != 3 {
		t.Fatalf("%d clicks", clicks)
	}
	if n := s.count(`SELECT count(*) FROM clicks c JOIN links l ON l.id = c.link_id WHERE l.slug = 'sale' AND l.click_count = 3
		AND c.browser = 'Chrome' AND c.os = 'Windows' AND c.device = 'desktop' AND c.is_qr AND NOT c.is_bot`); n != 3 {
		t.Errorf("%d clicks are stored as expected", n)
	}
	if n := s.count("SELECT count(*) FROM clicks WHERE ts BETWEEN now() - interval '1 minute' AND now() + interval '1 second'"); n != 3 {
		t.Errorf("%d clicks have the time of the visit", n)
	}
	// The visitor's address counts, not that of the proxy.
	if n := s.count("SELECT count(DISTINCT visitor_hash) FROM clicks"); n != 2 {
		t.Errorf("%d visitors, want 2", n)
	}
	if n := s.count("SELECT count(*) FROM clicks WHERE referrer_domain = 'news.example.org'"); n != 1 {
		t.Errorf("%d clicks from the other site", n)
	}
	if n := s.count("SELECT count(*) FROM clicks WHERE referrer_domain = ''"); n != 2 {
		t.Errorf("%d clicks from nowhere, want the 2 from Penny itself", n)
	}
	logs := s.logs.String()
	for _, private := range []string{"198.51.100", "192.0.2", "Mozilla", "Chrome", "example.org", "/sale"} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
}

func TestFullRecorderLeavesRedirectsAlone(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"sale"}, "utm_source": {"x"}})
	visit := func() *http.Response { return s.visit(http.MethodGet, "links.example.com", "/sale?src=qr") }
	normal := visit()

	// While the table is locked, the recorder waits inside a write.
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "LOCK TABLE clicks IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	fill := func(n int) {
		for range n {
			s.recorder.Record(analytics.Visit{Time: time.Now(), LinkID: 1, Address: netip.MustParseAddr(visitor)})
		}
	}
	const blocked = "SELECT count(*) FROM pg_locks WHERE relation = 'clicks'::regclass AND NOT granted"
	for deadline := time.Now().Add(10 * time.Second); s.count(blocked) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the recorder does not write")
		}
		fill(100)
	}
	fill(2000)

	start := time.Now()
	full := visit()
	if took := time.Since(start); took > time.Second {
		t.Errorf("the redirect took %s", took)
	}
	if full.StatusCode != normal.StatusCode || !reflect.DeepEqual(full.Header, normal.Header) || body(t, full) != body(t, normal) {
		t.Errorf("the redirect changed from %d %v to %d %v", normal.StatusCode, normal.Header, full.StatusCode, full.Header)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	stopRecorder(s.recorder)
	if n := s.count("SELECT count(*) FROM clicks WHERE is_qr"); n != 1 {
		t.Errorf("%d visits were counted, want only the first", n)
	}
	wantRedirect(t, "after the recorder stopped", visit(), target+"?utm_source=x")
}
