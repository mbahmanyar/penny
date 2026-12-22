package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

// expire moves a link's expiry to a minute ago, which the form would refuse.
func (s *site) expire(slug string) {
	s.t.Helper()
	if _, err := s.pool.Exec(s.t.Context(),
		"UPDATE links SET expires_at = date_trunc('minute', now()) - interval '1 minute' WHERE slug = $1", slug); err != nil {
		s.t.Fatal(err)
	}
}

func TestExpiredLinksForVisitors(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addLink(admin, url.Values{"slug": {"with"}, "title": {"Private title"}, "utm_source": {"x"},
		"expires_at": {"2099-01-01T12:00"}, "fallback_url": {"https://example.com/offers#top"}})
	s.addLink(admin, url.Values{"slug": {"without"}, "title": {"Private title"}, "expires_at": {"2099-01-01T12:00"}})
	wantRedirect(t, "before", s.visit(http.MethodGet, "links.example.com", "/with"), target+"?utm_source=x")
	s.expire("with")
	s.expire("without")

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		res := s.visit(method, "old.example.net", "/WITH")
		wantRedirect(t, method+" with a fallback", res, "https://example.com/offers#top")
		if _, found := res.Header["Referrer-Policy"]; found || res.Header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s with a fallback: headers %v", method, res.Header)
		}
		res = s.visit(method, "links.example.com", "/without")
		wantStatus(t, method+" without one", res, 410)
		if res.Header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s without one: Cache-Control %q", method, res.Header.Get("Cache-Control"))
		}
	}
	wantNotOnPage(t, "410", body(t, s.visit(http.MethodGet, "links.example.com", "/without")), "Private title", "private-page", `"/app`)
}

func TestExpiryInTheDashboard(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}, "expires_at": {"2099-01-01T12:00"}, "fallback_url": {"https://example.com/offers"}})
	page := body(t, s.get(path, admin))
	wantOnPage(t, "link page", page, "1 Jan 2099, 12:00", "UTC", "https://example.com/offers")
	wantNotOnPage(t, "link page", page, "no effect")
	form := body(t, s.get(path+"/edit", admin))
	wantOnPage(t, "edit form", form, `type="datetime-local"`, `step="60"`, `value="2099-01-01T12:00"`, "(UTC)",
		`value="https://example.com/offers"`)
	wantOnPage(t, "list", body(t, s.get("/app", admin)), "1 Jan 2099, 12:00")

	res := s.post(path, url.Values{"destination": {target}, "expires_at": {"2001-01-01T12:00"}, "fallback_url": {"nope"}}, admin)
	wantStatus(t, "past expiry", res, 422)
	wantOnPage(t, "past expiry", body(t, res), "Choose a time in the future", `value="2001-01-01T12:00"`, `value="nope"`,
		`id="expires_at-note"`, `id="fallback_url-note"`)

	s.expire("sale")
	wantOnPage(t, "expired in the list", body(t, s.get("/app?status=expired", admin)), "/sale", "Expired",
		`<option value="expired" selected>`)
	wantNotOnPage(t, "active list", body(t, s.get("/app?status=active", admin)), "/sale")
	wantOnPage(t, "expired link page", body(t, s.get(path, admin)), "Expired")
	expired := url.Values{"destination": {target}, "title": {"Renamed"}, "fallback_url": {"https://example.com/offers"}}
	expired.Set("expires_at", strings.TrimSpace(firstValue(t, body(t, s.get(path+"/edit", admin)), "expires_at")))
	wantRedirect(t, "title of an expired link", s.post(path, expired, admin), path+"?done=saved")

	alone := s.addLink(admin, url.Values{"slug": {"alone"}, "fallback_url": {"https://example.com/offers"}})
	wantOnPage(t, "fallback alone", body(t, s.get(alone, admin)), "no effect until an expiry is set")
	wantOnPage(t, "fallback alone", body(t, s.get(alone+"/edit", admin)), "no effect until an expiry is set")
}

func TestTimesFollowTheInstanceZone(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	s := newSiteIn(t, testBase, dbtest.Pool(t), berlin)
	res := s.post("/setup", s.setupValues())
	admin := sessionCookie(t, res)
	path := s.addLink(admin, url.Values{"slug": {"sale"}, "expires_at": {"2099-07-01T12:00"}})
	if n := s.count("SELECT count(*) FROM links WHERE expires_at = '2099-07-01 10:00:00+00'"); n != 1 {
		t.Error("the expiry was not read in Berlin time")
	}
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET created_at = '2027-01-03 23:30:00+00'"); err != nil {
		t.Fatal(err)
	}
	wantOnPage(t, "list", body(t, s.get("/app", admin)), "4 Jan 2027", `datetime="2027-01-04"`, "1 Jul 2099, 12:00")
	wantOnPage(t, "link page", body(t, s.get(path, admin)), "1 Jul 2099, 12:00 (Europe/Berlin)")
	wantOnPage(t, "form", body(t, s.get(path+"/edit", admin)), "(Europe/Berlin)", `value="2099-07-01T12:00"`)
}

// firstValue returns the value of the input with this name on a page.
func firstValue(t *testing.T, page, name string) string {
	t.Helper()
	_, rest, found := strings.Cut(page, `name="`+name+`"`)
	if !found {
		t.Fatalf("no field %s", name)
	}
	_, rest, _ = strings.Cut(rest, `value="`)
	value, _, _ := strings.Cut(rest, `"`)
	return value
}
