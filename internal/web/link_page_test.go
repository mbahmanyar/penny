package web

import (
	"bytes"
	"image/png"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/analytics"
)

func TestLinkPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"summer-sale"}, "tags": {"spring"}, "utm_source": {"news"}})
	page := body(t, s.get(path+"?done=created", admin))
	wantOnPage(t, "link page", page, "ready to share", `data-copy="https://links.example.com/summer-sale"`, "spring",
		target+"?utm_source=news", `src="`+path+`/qr"`, `alt="QR code for https://links.example.com/summer-sale?src=qr"`,
		`href="`+path+`/qr?format=png&amp;size=256&amp;download=1"`, `href="`+path+`/qr?format=png&amp;size=1024&amp;download=1"`,
		`href="`+path+`/qr?download=1"`, `href="`+path+`/edit"`, `action="`+path+`/disable"`,
		`name="back" value="`+path+`"`, `href="`+path+`/delete"`)
	wantNotOnPage(t, "link page", page, "Do not print")
	wantOnPage(t, "list", body(t, s.get("/app", admin)), `href="`+path+`"`)

	wantRedirect(t, "save", s.post(path, url.Values{"destination": {target}}, admin), path+"?done=saved")
	wantOnPage(t, "saved", body(t, s.get(path+"?done=saved", admin)), "The changes are saved")
	wantRedirect(t, "disable from the page", s.post(path+"/disable", url.Values{"back": {path}}, admin), path+"?done=disabled")
	wantOnPage(t, "disabled", body(t, s.get(path, admin)), `action="`+path+`/enable"`, "Disabled")

	form := body(t, s.get(path+"/edit", admin))
	wantOnPage(t, "edit form", form, `href="`+path+`"`, "Back to link")
	wantNotOnPage(t, "edit form", form, "data-copy", "/disable", "/delete")
	wantOnPage(t, "delete page", body(t, s.get(path+"/delete", admin)), `href="`+path+`"`)
}

func TestQRCodes(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"summer-sale"}})

	res := s.get(path+"/qr", admin)
	wantStatus(t, "svg", res, 200)
	if got := res.Header.Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("svg: Content-Type %q", got)
	}
	if res.Header.Get("Content-Disposition") != "" || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("svg: headers %v", res.Header)
	}
	wantOnPage(t, "svg", body(t, res), "<svg", `viewBox="0 0 `)

	for size, name := range map[string]string{"256": "summer-sale-qr-256.png", "512": "summer-sale-qr-512.png", "1024": "summer-sale-qr-1024.png", "": "summer-sale-qr-512.png"} {
		query := "?format=png&download=1"
		if size != "" {
			query += "&size=" + size
		}
		res := s.get(path+"/qr"+query, admin)
		wantStatus(t, "png "+size, res, 200)
		if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="`+name+`"` || res.Header.Get("Content-Type") != "image/png" {
			t.Errorf("png %s: %q, %q", size, got, res.Header.Get("Content-Type"))
		}
		img, err := png.Decode(bytes.NewReader([]byte(body(t, res))))
		if want := map[string]int{"256": 256, "1024": 1024, "": 512}[size]; err != nil || (want != 0 && img.Bounds().Dx() != want) {
			t.Errorf("png %s: %v", size, err)
		}
	}
	if got := s.get(path+"/qr?download=1", admin).Header.Get("Content-Disposition"); got != `attachment; filename="summer-sale-qr.svg"` {
		t.Errorf("svg download: %q", got)
	}
	for _, query := range []string{"?format=gif", "?format=png&size=300", "?format=svg&size=256", "?size=abc"} {
		wantStatus(t, "qr"+query, s.get(path+"/qr"+query, admin), 404)
	}
}

func TestQRCodesOfOtherPeoplesLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	deleted := s.addLink(admin, url.Values{"slug": {"gone"}})
	s.post(deleted+"/delete", nil, admin)

	for _, action := range []string{"", "/qr", "/qr?format=png"} {
		theirs, unknown := s.get(path+action, member), s.get("/app/links/99"+action, member)
		wantStatus(t, "theirs"+action, theirs, 404)
		if body(t, theirs) != body(t, unknown) {
			t.Errorf("%s: the two pages differ", action)
		}
		wantStatus(t, "deleted"+action, s.get(deleted+action, admin), 404)
		wantStatus(t, "signed out"+action, s.get(path+action), http.StatusSeeOther)
	}
	other := s.addLink(member, url.Values{"slug": {"theirs"}})
	page := body(t, s.get(other, admin))
	wantOnPage(t, "admin", page, "Only Someone can change this link.", "QR code for https://links.example.com/theirs?src=qr")
	wantStatus(t, "admin qr", s.get(other+"/qr", admin), 200)
}

func TestPrintWarningOnTheLinkPage(t *testing.T) {
	s, admin := newReadySite(t, "http://localhost:8080")
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	page := body(t, s.get(path, admin))
	wantOnPage(t, "local address", page, "Do not print", `href="`+path+`/qr?format=png&amp;size=512&amp;download=1"`)
}

// stored is a click as the recorder would have written it. Empty fields mean
// unknown, and no time means an hour ago.
type stored struct {
	at                                     time.Time
	country, device, browser, system, site string
	qr, bot                                bool
	visitor                                byte
}

func (s *site) addClicks(slug string, clicks ...stored) {
	s.t.Helper()
	for _, c := range clicks {
		if c.at.IsZero() {
			c.at = time.Now().Add(-time.Hour)
		}
		hash := make([]byte, 16)
		hash[0] = c.visitor
		if _, err := s.pool.Exec(s.t.Context(), `INSERT INTO clicks
			(id, link_id, ts, country, device, browser, os, referrer_domain, is_qr, is_bot, visitor_hash)
			SELECT gen_random_uuid(), id, $2, $3, $4, $5, $6, $7, $8, $9, $10 FROM links WHERE slug = $1`,
			slug, c.at, c.country, c.device, c.browser, c.system, c.site, c.qr, c.bot, hash); err != nil {
			s.t.Fatal(err)
		}
	}
}

const (
	noClicks  = "There were no clicks in this time."
	returning = "someone who comes back on another day counts again"
)

// chartFiles are what only a page with a chart loads.
var chartFiles = []string{"/static/uPlot.min.js", "/static/uPlot.min.css", "/static/chart.js"}

// inline matches a style or a script that is written into the page.
var inline = regexp.MustCompile(`<style|<script\s*>|\sstyle=|\son[a-z]+=|javascript:`)

func wantNothingInline(t *testing.T, what, page string) {
	t.Helper()
	if found := inline.FindString(page); found != "" {
		t.Errorf("%s: the page has %q written into it", what, found)
	}
}

// rows returns the clicks of each hour or day in the table of the chart.
func rows(page string) (clicks []string) {
	for _, m := range regexp.MustCompile(`<tr data-tick="[^"]+" data-clicks="(\d+)">`).FindAllStringSubmatch(page, -1) {
		clicks = append(clicks, m[1])
	}
	return clicks
}

// total returns the number beside a label, such as "Total clicks".
func total(page, label string) string {
	m := regexp.MustCompile(`<dt>` + label + `</dt>\s*<dd>(\d+)</dd>`).FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestFiguresOnTheLinkPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	other := s.addLink(admin, url.Values{"slug": {"other"}})
	long := strings.Repeat("long-name.", 20) + "example"
	s.addClicks("sale",
		stored{country: "DE", device: "mobile", browser: "Safari", system: "iOS", site: long, qr: true, visitor: 1},
		stored{country: "DE", device: "mobile", browser: "Safari", system: "iOS", site: long, visitor: 1},
		stored{country: "DE", device: "desktop", browser: "<b>bold</b>", system: "Windows", site: `"><script>alert(1)</script>`, visitor: 2},
		stored{visitor: 2},
		stored{bot: true}, stored{bot: true, browser: "Robot"},
	)
	s.addClicks("other", stored{country: "FR"})

	res := s.get(path, admin)
	wantStatus(t, "link page", res, 200)
	page := body(t, res)
	if clicks, visitors := total(page, "Total clicks"), total(page, "Unique visitors"); clicks != "4" || visitors != "2" {
		t.Errorf("%s clicks and %s visitors, want 4 and 2", clicks, visitors)
	}
	wantOnPage(t, "figures", page, "Days and hours are in UTC.", returning, "estimate", "2 clicks by bots are not included.",
		"Clicks over time", "Show as a table", "<details class=\"table\" open data-chart-table>", `data-chart aria-hidden="true"`,
		"Countries", "Devices", "Browsers", "Operating systems", "Referring sites", "QR code compared with others",
		">Germany<", "3 clicks, 75%", "1 click, 25%", "Unknown", "Mobile", "2 clicks, 50%", "Safari", "Windows", "None or unknown",
		long, "From the QR code", "All others", `<rect width="75.00%"`, `<rect width="25.00%"`,
		"&lt;b&gt;bold&lt;/b&gt;", "&lt;script&gt;alert(1)", `<option value="30d" selected>`)
	wantOnPage(t, "figures", page, chartFiles...)
	wantNotOnPage(t, "figures", page, noClicks, ">France<", "Robot", "<b>bold", "<script>alert", "Top links")
	wantNothingInline(t, "figures", page)
	// The clicks were an hour ago, which may have been yesterday.
	if got := rows(page); len(got) != 30 || strings.ReplaceAll(strings.Join(got, ""), "0", "") != "4" {
		t.Errorf("the table has %v", got)
	}
	// Each bar has its number and share as text, and the bar is only decoration.
	if bars, hidden := strings.Count(page, "<rect "), strings.Count(page, `<svg class="share" aria-hidden="true" focusable="false">`); bars == 0 || bars != hidden {
		t.Errorf("%d bars, %d of them hidden", bars, hidden)
	}
	order := []string{"Where it leads", `name="range"`, "Total clicks", returning, "by bots", "Clicks over time", ">Countries<",
		">Devices<", ">Browsers<", ">Operating systems<", ">Referring sites<", ">QR code compared with others<", downloadText, `id="qr-title"`,
		"Stop this link"}
	for i := 1; i < len(order); i++ {
		if strings.Index(page, order[i-1]) > strings.Index(page, order[i]) {
			t.Errorf("%q comes after %q", order[i-1], order[i])
		}
	}

	// A click without a page of its own leaves this one alone.
	wantNotOnPage(t, "other link", body(t, s.get(other, admin)), ">Germany<", "by bots")
}

func TestRangeOfTheLinkPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	day := 24 * time.Hour
	january := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s.addClicks("sale", stored{}, stored{at: time.Now().Add(-3 * day)}, stored{at: time.Now().Add(-40 * day)},
		stored{at: january}, stored{at: january}, stored{at: january.Add(2 * day)})

	for _, tc := range []struct {
		query, selected, clicks string
		rows                    int
	}{
		{"", "30d", "2", 30},
		{"?range=anything", "30d", "2", 30},
		{"?range=30d&from=2026-01-05&to=2026-01-07", "30d", "2", 30},
		{"?range=24h", "24h", "1", 24},
		{"?range=7d&from=2026-01-05&to=2026-01-07", "7d", "2", 7},
		{"?range=7d", "7d", "2", 7},
		{"?range=90d", "90d", "3", 90},
		{"?range=custom&from=2026-01-05&to=2026-01-07", "custom", "3", 3},
		{"?range=custom&from=2026-01-05&to=2026-01-05", "custom", "2", 1},
	} {
		res := s.get(path+tc.query, admin)
		wantStatus(t, tc.query, res, 200)
		page := body(t, res)
		wantOnPage(t, tc.query, page, `<option value="`+tc.selected+`" selected>`, `method="get" action="`+path+`"`)
		// Days that did not count are not shown, so that they do not stay in the address.
		if tc.selected != "custom" {
			wantOnPage(t, tc.query, page, `name="from" type="date" value=""`, `name="to" type="date" value=""`)
		}
		if got := total(page, "Total clicks"); got != tc.clicks || len(rows(page)) != tc.rows {
			t.Errorf("%s: %s clicks in %d rows, want %s in %d", tc.query, got, len(rows(page)), tc.clicks, tc.rows)
		}
	}
	page := body(t, s.get(path+"?range=custom&from=2026-01-05&to=2026-01-07", admin))
	wantOnPage(t, "custom", page, `name="from" type="date" value="2026-01-05"`, `name="to" type="date" value="2026-01-07"`,
		`<label for="from">`, `<label for="to">`, `<label for="range">`, "5 Jan 2026", `data-tick="7 Jan"`)
	if got := strings.Join(rows(page), " "); got != "2 0 1" {
		t.Errorf("custom: the table has %q", got)
	}
	wantOnPage(t, "24 hours", body(t, s.get(path+"?range=24h", admin)), ">Hour</th>", ":00 UTC</th>", `:00 UTC" data-clicks="`)
}

func TestRefusedRangeOfTheLinkPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	s.addClicks("sale", stored{}, stored{bot: true})

	for _, tc := range []struct{ query, field, message, typed string }{
		{"?range=custom", "from", "Enter a day that exists", `name="from" type="date" value=""`},
		{"?range=custom&from=2026-02-30&to=2026-03-02", "from", "Enter a day that exists", `value="2026-02-30"`},
		{"?range=custom&from=2025-12-31&to=2026-03-02", "from", "Choose a day in 2026 or later.", `value="2025-12-31"`},
		{"?range=custom&from=2026-03-02&to=2026-03-01", "to", "The last day cannot be before the first.", `value="2026-03-01"`},
		{"?range=custom&from=2026-03-02&to=%3Cb%3E", "to", "Enter a day that exists", `value="&lt;b&gt;"`},
	} {
		res := s.get(path+tc.query, admin)
		wantStatus(t, tc.query, res, 422)
		page := body(t, res)
		wantOnPage(t, tc.query, page, tc.typed, `aria-describedby="`+tc.field+`-note"`,
			`<p class="problem" id="`+tc.field+`-note">`+tc.message, `<option value="custom" selected>`,
			// The rest of the page is there.
			"Where it leads", `id="qr-title"`, "Stop this link", path+"/edit", `action="`+path+`/disable"`)
		wantNotOnPage(t, tc.query, page, "Total clicks", "Unique visitors", "Clicks over time", "by bots", noClicks, "data-clicks", "<b>")
		wantNotOnPage(t, tc.query, page, chartFiles...)
		wantNothingInline(t, tc.query, page)
	}
	// A refused range does not tell that someone else's link exists.
	theirs, unknown := s.get(path+"?range=custom", member), s.get("/app/links/99?range=custom", member)
	wantStatus(t, "theirs", theirs, 404)
	if body(t, theirs) != body(t, unknown) {
		t.Error("the pages differ")
	}
}

func TestLinkPageWithoutClicks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	check := func(what, botNote string) {
		t.Helper()
		page := body(t, s.get(path, admin))
		wantOnPage(t, what, page, noClicks, `name="range"`, "Days and hours are in UTC.")
		wantNotOnPage(t, what, page, "Clicks over time", "Show as a table", "data-chart", "data-clicks", "<rect", "Countries",
			"compared with others")
		wantNotOnPage(t, what, page, chartFiles...)
		if botNote == "" {
			wantNotOnPage(t, what, page, "by bots")
		} else {
			wantOnPage(t, what, page, botNote)
		}
	}
	check("never clicked", "")
	s.addClicks("sale", stored{bot: true, country: "DE", qr: true})
	check("one bot", "1 click by bots is not included.")
	s.addClicks("sale", stored{bot: true})
	check("two bots", "2 clicks by bots are not included.")

	// Other pages load no chart either.
	for _, other := range []string{"/app", "/app/links/new", path + "/edit", path + "/delete"} {
		wantNotOnPage(t, other, body(t, s.get(other, admin)), chartFiles...)
	}
}

// A list of countries that only says "Unknown" tells nothing, so neither page
// has it. The other breakdowns stay.
func TestCountriesOnThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	s.addClicks("sale", stored{}, stored{}, stored{country: "DE", bot: true})
	pages := []string{path, "/app/analytics"}
	for _, address := range pages {
		page := body(t, s.get(address, admin))
		wantOnPage(t, address, page, ">Devices<", ">Browsers<", ">Operating systems<", ">Referring sites<",
			">QR code compared with others<", "None or unknown", "2 clicks, 100%")
		wantNotOnPage(t, address, page, "Countries", "Germany")
		if regexp.MustCompile(`<ul class="shares">\s*</ul>`).MatchString(page) {
			t.Errorf("%s: an empty list is left", address)
		}
	}

	s.addClicks("sale", stored{country: "DE"})
	for _, address := range pages {
		page := body(t, s.get(address, admin))
		wantOnPage(t, address, page, ">Countries<", ">Germany<", "1 click, 33%", ">Unknown<", "2 clicks, 67%")
	}
}

// The reason for holding a link can come back with a problem. The page then
// has its figures as usual.
func TestLinkPageWithARefusedReason(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(member, url.Values{"slug": {"theirs"}})
	s.addClicks("theirs", stored{})

	res := s.post(path+"/disable", url.Values{"back": {path}, "reason": {strings.Repeat("a", 201)}}, admin)
	wantStatus(t, "long reason", res, 422)
	page := body(t, res)
	wantOnPage(t, "long reason", page, "Use at most 200 characters.", `name="range"`, `action="`+path+`"`, "Total clicks")
	wantOnPage(t, "long reason", page, chartFiles...)
}

// Figures that cannot be read must not look like a link without clicks.
func TestLinkPageWithoutFigures(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	closed, err := pgxpool.NewWithConfig(t.Context(), s.pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	s.analytics = analytics.NewService(closed, s.links, time.UTC)

	res := s.get(path, admin)
	wantStatus(t, "no figures", res, 500)
	page := body(t, res)
	wantOnPage(t, "no figures", page, "Something went wrong")
	wantNotOnPage(t, "no figures", page, "Total clicks", noClicks, "Where it leads")
}

// When the clocks go back, two hours of the day read 02:00.
func TestHoursThatReadTheSame(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC).In(berlin)
	second := first.Add(time.Hour)
	view := newFiguresView(analytics.Figures{
		Period:   analytics.Period{Range: analytics.Range24Hours},
		Clicks:   3,
		OverTime: []analytics.Point{{Start: first, Clicks: 1}, {Start: second, Clicks: 2}},
	}, "range=24h")
	want := []chartRow{
		{Label: "25 Oct 2026, 02:00 CEST", Tick: "02:00 CEST", Clicks: 1},
		{Label: "25 Oct 2026, 02:00 CET", Tick: "02:00 CET", Clicks: 2},
	}
	if view.Unit != "Hour" || !reflect.DeepEqual(view.Rows, want) {
		t.Errorf("by %s: %+v", view.Unit, view.Rows)
	}
}

func TestShares(t *testing.T) {
	for share, want := range map[float64]string{0: "0%", 0.001: "<1%", 0.005: "1%", 0.5: "50%", 0.994: "99%", 0.999: ">99%", 1: "100%"} {
		if got := percent(share); got != want {
			t.Errorf("percent(%v) = %q, want %q", share, got, want)
		}
	}
}
