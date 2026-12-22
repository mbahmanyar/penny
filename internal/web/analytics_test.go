package web

import (
	"context"
	"html"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

// topLinks returns the addresses that the top links lead to, in order.
func topLinks(page string) (addresses []string) {
	_, page, _ = strings.Cut(page, "<h3>Top links</h3>")
	for _, m := range regexp.MustCompile(`<a href="(/app/links/[^"]+)">`).FindAllStringSubmatch(page, -1) {
		addresses = append(addresses, html.UnescapeString(m[1]))
	}
	return addresses
}

func TestOverviewPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	long := strings.Repeat("Long", 50)
	s.addLink(admin, url.Values{"slug": {"plain"}, "tags": {"summer"}})
	s.addLink(admin, url.Values{"slug": {"titled"}, "title": {"Sale & <b>more</b>"}, "tags": {"summer, sale"}})
	s.addLink(admin, url.Values{"slug": {"long"}, "title": {long}})
	s.addClicks("plain", stored{country: "DE", visitor: 1})
	s.addClicks("titled", stored{country: "DE", qr: true, visitor: 1}, stored{visitor: 2}, stored{bot: true})
	s.addClicks("long", stored{country: "FR", visitor: 3})

	res := s.get("/app/analytics", admin)
	wantStatus(t, "overview", res, 200)
	page := body(t, res)
	if clicks, visitors := total(page, "Total clicks"), total(page, "Unique visitors"); clicks != "4" || visitors != "3" {
		t.Errorf("%s clicks and %s visitors, want 4 and 3", clicks, visitors)
	}
	wantOnPage(t, "overview", page, "<title>Analytics", "<h1>Analytics</h1>", `method="get" action="/app/analytics"`, "Days and hours are in UTC.",
		returning, "1 click by bots is not included.", "Show as a table", `<option value="30d" selected>`,
		`<label for="tag">Tag</label>`, `<option value="sale">sale</option>`, `<option value="summer">summer</option>`,
		"Sale &amp; &lt;b&gt;more&lt;/b&gt;</a>", testBase+"/titled", ">plain</a>", testBase+"/plain", ">"+long+"</a>", "2 clicks, 50%")
	wantOnPage(t, "overview", page, chartFiles...)
	wantNotOnPage(t, "overview", page, noClicks, "<b>more")
	wantNothingInline(t, "overview", page)
	if got := rows(page); len(got) != 30 {
		t.Errorf("the table has %v", got)
	}
	if got, want := topLinks(page), []string{"/app/links/2?range=30d", "/app/links/3?range=30d", "/app/links/1?range=30d"}; !slices.Equal(got, want) {
		t.Errorf("the top links lead to %v, want %v", got, want)
	}
	order := []string{`name="range"`, `name="from"`, `name="to"`, `name="tag"`, "Total clicks", returning, "by bots", "Clicks over time", ">Countries<",
		">Devices<", ">Browsers<", ">Operating systems<", ">Referring sites<", ">QR code compared with others<", ">Top links<"}
	for i := 1; i < len(order); i++ {
		if strings.Index(page, order[i-1]) > strings.Index(page, order[i]) {
			t.Errorf("%q comes after %q", order[i-1], order[i])
		}
	}
	if again := body(t, s.get("/app/analytics", admin)); again != page {
		t.Error("the same address gives another view")
	}

	wantRedirect(t, "signed out", s.get("/app/analytics?range=7d"), "/login?next=%2Fapp%2Fanalytics%3Frange%3D7d")
}

func TestRangeAndTagOfTheOverview(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"sale"}, "tags": {"summer sale, a&b"}})
	s.addLink(admin, url.Values{"slug": {"other"}})
	january := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s.addClicks("sale", stored{}, stored{at: january}, stored{at: january.Add(48 * time.Hour)}, stored{bot: true}, stored{at: january, bot: true})
	s.addClicks("other", stored{}, stored{}, stored{at: time.Now().Add(-40 * 24 * time.Hour)}, stored{at: january})

	for _, tc := range []struct {
		query, selected, tag, clicks string
		rows                         int
		top                          []string
	}{
		{"", "30d", "", "3", 30, []string{"/app/links/2?range=30d", "/app/links/1?range=30d"}},
		{"?range=anything", "30d", "", "3", 30, []string{"/app/links/2?range=30d", "/app/links/1?range=30d"}},
		{"?range=24h", "24h", "", "3", 24, []string{"/app/links/2?range=24h", "/app/links/1?range=24h"}},
		{"?range=7d&from=2026-01-05&to=2026-01-07", "7d", "", "3", 7, []string{"/app/links/2?range=7d", "/app/links/1?range=7d"}},
		{"?range=90d", "90d", "", "4", 90, []string{"/app/links/2?range=90d", "/app/links/1?range=90d"}},
		{"?range=custom&from=2026-01-05&to=2026-01-07", "custom", "", "3", 3,
			[]string{"/app/links/1?from=2026-01-05&range=custom&to=2026-01-07", "/app/links/2?from=2026-01-05&range=custom&to=2026-01-07"}},
		{"?range=7d&tag=summer+sale", "7d", "summer sale", "1", 7, []string{"/app/links/1?range=7d"}},
		{"?tag=+Summer+SALE%00+", "30d", "summer sale", "1", 30, []string{"/app/links/1?range=30d"}},
		{"?range=custom&from=2026-01-05&to=2026-01-05&tag=a%26b", "custom", "a&b", "1", 1,
			[]string{"/app/links/1?from=2026-01-05&range=custom&to=2026-01-05"}},
	} {
		res := s.get("/app/analytics"+tc.query, admin)
		wantStatus(t, tc.query, res, 200)
		page := body(t, res)
		wantOnPage(t, tc.query, page, `<option value="`+tc.selected+`" selected>`)
		if tc.tag != "" {
			wantOnPage(t, tc.query, page, `<option value="`+html.EscapeString(tc.tag)+`" selected>`)
		}
		if tc.selected != "custom" {
			wantOnPage(t, tc.query, page, `name="from" type="date" value=""`, `name="to" type="date" value=""`)
		}
		if got := total(page, "Total clicks"); got != tc.clicks || len(rows(page)) != tc.rows {
			t.Errorf("%s: %s clicks in %d rows, want %s in %d", tc.query, got, len(rows(page)), tc.clicks, tc.rows)
		}
		got := topLinks(page)
		if !slices.Equal(got, tc.top) {
			t.Errorf("%s: the top links lead to %v, want %v", tc.query, got, tc.top)
		}
		for _, address := range got {
			linkPage := body(t, s.get(address, admin))
			wantOnPage(t, address, linkPage, `<option value="`+tc.selected+`" selected>`)
			if n := len(rows(linkPage)); n != tc.rows {
				t.Errorf("%s has %d rows, want %d", address, n, tc.rows)
			}
		}
	}

	// A tag that no link has gives nothing, rather than everything.
	page := body(t, s.get("/app/analytics?tag=%3Cunknown%3E", admin))
	wantOnPage(t, "unknown tag", page, noClicks, `<option value="&lt;unknown&gt;" selected>`, `name="range"`)
	wantNotOnPage(t, "unknown tag", page, "Clicks over time", "data-chart", "<rect", "Countries", "compared with others", "Top links", "by bots", "<unknown>")
	wantNotOnPage(t, "unknown tag", page, chartFiles...)
	if got := total(page, "Total clicks"); got != "0" {
		t.Errorf("unknown tag: %s clicks", got)
	}
}

func TestRefusedRangeOfTheOverview(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"sale"}, "tags": {"summer"}})
	s.addClicks("sale", stored{}, stored{bot: true})
	for _, tc := range []struct{ query, field, message, typed string }{
		{"from=2026-02-30&to=2026-03-02", "from", "Enter a day that exists", `value="2026-02-30"`},
		{"from=2026-03-02&to=2026-03-01", "to", "The last day cannot be before the first.", `value="2026-03-01"`},
	} {
		for _, tag := range []string{"summer", "unknown"} {
			res := s.get("/app/analytics?range=custom&"+tc.query+"&tag="+tag, admin)
			wantStatus(t, tc.query, res, 422)
			page := body(t, res)
			wantOnPage(t, tc.query, page, tc.typed, `<p class="problem" id="`+tc.field+`-note">`+tc.message,
				`<option value="custom" selected>`, `<option value="`+tag+`" selected>`, `<option value="summer"`)
			wantNotOnPage(t, tc.query, page, "Total clicks", "Clicks over time", "by bots", noClicks, "data-clicks", "Top links")
			wantNotOnPage(t, tc.query, page, chartFiles...)
		}
	}
}

func TestOverviewWithoutClicks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	check := func(what string) {
		t.Helper()
		res := s.get("/app/analytics", admin)
		wantStatus(t, what, res, 200)
		page := body(t, res)
		wantOnPage(t, what, page, noClicks, `name="range"`, `name="tag"`)
		wantNotOnPage(t, what, page, "Clicks over time", "data-chart", "<rect", "Countries", "Top links")
		wantNotOnPage(t, what, page, chartFiles...)
	}
	check("without links")
	s.addLink(admin, url.Values{"slug": {"sale"}})
	check("without clicks")
	s.addClicks("sale", stored{bot: true})
	check("with bots only")
	wantOnPage(t, "with bots only", body(t, s.get("/app/analytics", admin)), "1 click by bots is not included.")
}

func TestOverviewShowsOwnLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	s.addLink(admin, url.Values{"slug": {"admins"}, "tags": {"both, admins-tag"}})
	s.addLink(member, url.Values{"slug": {"members"}, "tags": {"both, members-tag"}})
	s.addClicks("admins", stored{country: "DE"}, stored{country: "DE"}, stored{bot: true})
	s.addClicks("members", stored{country: "FR"}, stored{country: "FR"}, stored{country: "FR"})

	for _, query := range []string{"", "?owner=all", "?owner=1", "?owner=2", "?owner=99", "?owner=x", "?tag=both&owner=all"} {
		page := body(t, s.get("/app/analytics"+query, member))
		wantOnPage(t, "a user"+query, page, testBase+"/members", ">FR<", "members-tag")
		wantNotOnPage(t, "a user"+query, page, testBase+"/admins", ">DE<", "admins-tag", "by bots", "Bita")
		if got := total(page, "Total clicks"); got != "3" {
			t.Errorf("a user%s: %s clicks, want 3", query, got)
		}
	}
	page := body(t, s.get("/app/analytics", admin))
	wantOnPage(t, "an admin", page, testBase+"/admins", "admins-tag")
	wantNotOnPage(t, "an admin", page, testBase+"/members", ">FR<", "members-tag")
	if got := total(page, "Total clicks"); got != "2" {
		t.Errorf("an admin: %s clicks, want 2", got)
	}
	page = body(t, s.get("/app/analytics?tag=admins-tag", member))
	wantOnPage(t, "a tag of someone else", page, noClicks)
}

func TestOverviewWithoutFigures(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	closed, err := pgxpool.NewWithConfig(t.Context(), s.pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	s.analytics = analytics.NewService(closed, s.links, time.UTC)
	res := s.get("/app/analytics", admin)
	wantStatus(t, "no figures", res, 500)
	page := body(t, res)
	wantOnPage(t, "no figures", page, "Something went wrong")
	wantNotOnPage(t, "no figures", page, "Total clicks", noClicks)
}

func TestAnalyticsInTheNavigation(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	for name, cookie := range map[string]*http.Cookie{"admin": admin, "user": member} {
		for _, path := range []string{"/app", "/app/analytics", "/app/settings"} {
			page := body(t, s.get(path, cookie))
			if !regexp.MustCompile(`<nav aria-label="Main">\s*<a href="/app">Links</a>\s*<a href="/app/analytics">Analytics</a>`).MatchString(page) {
				t.Errorf("%s, %s: no link to the overview after that to the list", name, path)
			}
		}
	}
}
