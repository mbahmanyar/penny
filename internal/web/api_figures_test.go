package web

import (
	"cmp"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"penny/internal/analytics"
	"penny/internal/db/dbtest"
	"penny/internal/links"
	"penny/internal/users"
)

const statsPath = "/api/v1/stats"

// apiFigures is what contracts/api.md promises about the figures of a link.
type apiFigures struct {
	Range    string `json:"range"`
	From     string `json:"from"`
	To       string `json:"to"`
	TimeZone string `json:"time_zone"`
	Clicks   int64  `json:"clicks"`
	Visitors int64  `json:"unique_visitors"`
	Bots     int64  `json:"bot_clicks_left_out"`
	OverTime struct {
		Unit   string     `json:"unit"`
		Values []apiPoint `json:"values"`
	} `json:"clicks_over_time"`
	Countries []apiEntry `json:"countries"`
	Devices   []apiEntry `json:"devices"`
	Browsers  []apiEntry `json:"browsers"`
	Systems   []apiEntry `json:"operating_systems"`
	Sites     []apiEntry `json:"referrers"`
	FromQR    int64      `json:"qr_clicks"`
	Others    int64      `json:"other_clicks"`
}

type apiPoint struct {
	Start  string `json:"start"`
	Clicks int64  `json:"clicks"`
}

type apiEntry struct {
	Name   string  `json:"name"`
	Clicks int64   `json:"clicks"`
	Share  float64 `json:"share"`
}

// apiOverviewFigures is what contracts/api.md promises about the figures of all
// links together.
type apiOverviewFigures struct {
	apiFigures
	TopLinks []apiTopLink `json:"top_links"`
}

type apiTopLink struct {
	ID       int64   `json:"id"`
	ShortURL string  `json:"short_url"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	Clicks   int64   `json:"clicks"`
	Share    float64 `json:"share"`
}

var figureFields = []string{"range", "from", "to", "time_zone", "clicks", "unique_visitors", "bot_clicks_left_out",
	"clicks_over_time", "unit", "values", "countries", "devices", "browsers", "operating_systems", "referrers",
	"qr_clicks", "other_clicks"}

// figuresOf checks that an answer is the figures of a link, and returns them with
// their text.
func figuresOf(t *testing.T, what string, res *http.Response) (apiFigures, string) {
	t.Helper()
	var figures apiFigures
	text := readJSON(t, what, res, 200, &figures)
	wantFields(t, what, text, figureFields...)
	return figures, text
}

// overviewOf is figuresOf for all links together.
func overviewOf(t *testing.T, what string, res *http.Response) (apiOverviewFigures, string) {
	t.Helper()
	var figures apiOverviewFigures
	text := readJSON(t, what, res, 200, &figures)
	wantFields(t, what, text, figureFields...)
	wantFields(t, what, text, "top_links")
	if len(figures.TopLinks) > 0 {
		wantFields(t, what, text, "id", "short_url", "slug", "title", "share")
	}
	return figures, text
}

func wantFields(t *testing.T, what, text string, names ...string) {
	t.Helper()
	for _, name := range names {
		if !strings.Contains(text, `"`+name+`":`) {
			t.Errorf("%s: the answer lacks %s: %s", what, name, text)
		}
	}
	if strings.Contains(text, "null") {
		t.Errorf("%s: the answer has a null: %s", what, text)
	}
}

// wantFigures checks that an answer has the figures that a page gets from the
// service. It was sent between the two times.
func (s *site) wantFigures(what string, got apiFigures, want analytics.Figures, before, after time.Time) {
	s.t.Helper()
	if got.Clicks != want.Clicks || got.Visitors != want.Visitors || got.Bots != want.Bots || got.FromQR != want.FromQR ||
		got.Others != want.Others || got.Range != want.Period.Range || got.TimeZone != s.zone.String() {
		s.t.Errorf("%s: got %+v, the page gets %+v", what, got, want)
	}
	var values []apiPoint
	for _, p := range want.OverTime {
		values = append(values, apiPoint{p.Start.In(s.zone).Format(time.RFC3339Nano), p.Clicks})
	}
	if !slices.Equal(got.OverTime.Values, values) || got.From != values[0].Start {
		s.t.Errorf("%s: from %s with %v, want %v", what, got.From, got.OverTime.Values, values)
	}
	to, err := time.Parse(time.RFC3339Nano, got.To)
	switch {
	case err != nil || got.To != to.In(s.zone).Format(time.RFC3339Nano):
		s.t.Errorf("%s: to is %q, which has not the offset of the zone: %v", what, got.To, err)
	case got.Range == analytics.RangeCustom && !to.Equal(want.Period.End):
		s.t.Errorf("%s: to is %s, want %s", what, got.To, want.Period.End)
	case got.Range != analytics.RangeCustom && (to.Before(before) || to.After(after)):
		s.t.Errorf("%s: to is %s, not the time of the request", what, got.To)
	}
	for name, lists := range map[string]struct {
		got  []apiEntry
		want []analytics.Entry
	}{
		"countries": {got.Countries, want.Countries}, "devices": {got.Devices, want.Devices},
		"browsers": {got.Browsers, want.Browsers}, "systems": {got.Systems, want.Systems}, "sites": {got.Sites, want.Sites},
	} {
		var entries []apiEntry
		for _, e := range lists.want {
			entries = append(entries, apiEntry(e))
		}
		if !slices.Equal(lists.got, entries) {
			s.t.Errorf("%s, %s: got %v, want %v", what, name, lists.got, entries)
		}
	}
}

// wantSameOnPage checks that a page shows the figures of an answer.
func wantSameOnPage(t *testing.T, what, page string, got apiFigures) {
	t.Helper()
	if total(page, "Total clicks") != fmt.Sprint(got.Clicks) || total(page, "Unique visitors") != fmt.Sprint(got.Visitors) {
		t.Errorf("%s: the page has %s clicks and %s visitors, the API %d and %d", what,
			total(page, "Total clicks"), total(page, "Unique visitors"), got.Clicks, got.Visitors)
	}
	if got.Clicks == 0 {
		return // the page has neither a chart nor breakdowns
	}
	var inRows []string
	for _, p := range got.OverTime.Values {
		inRows = append(inRows, fmt.Sprint(p.Clicks))
	}
	if !slices.Equal(rows(page), inRows) {
		t.Errorf("%s: the page has the rows %v, the API %v", what, rows(page), inRows)
	}
	shown := slices.Concat(got.Countries, got.Devices, got.Browsers, got.Systems, got.Sites, []apiEntry{
		{"From the QR code", got.FromQR, float64(got.FromQR) / float64(got.Clicks)},
		{"All others", got.Others, float64(got.Others) / float64(got.Clicks)},
	})
	var bars []string
	for _, e := range shown {
		if e.Share < 0 || e.Share > 1 || e.Share != float64(e.Clicks)/float64(got.Clicks) {
			t.Errorf("%s: %s has the share %v of %d clicks", what, e.Name, e.Share, got.Clicks)
		}
		bars = append(bars, e.Name+": "+newBar(analytics.Entry(e)).Text)
	}
	if onPage := sharesOnPage(page); !slices.Equal(onPage, bars) {
		t.Errorf("%s: the page has the bars %q, the API %q", what, onPage, bars)
	}
}

// sharesOnPage returns the name and the number of every bar, in order.
func sharesOnPage(page string) (bars []string) {
	for _, m := range regexp.MustCompile(`<span class="share-name">([^<]*)</span>\s*<span class="share-number">([^<]*)</span>`).
		FindAllStringSubmatch(page, -1) {
		bars = append(bars, html.UnescapeString(m[1]+": "+m[2]))
	}
	return bars
}

// topLinksOnPage returns the ID, the name and the number of every top link, in order.
func topLinksOnPage(page string) (top []string) {
	for _, m := range regexp.MustCompile(`<a href="/app/links/(\d+)\?[^"]*">([^<]*)</a><br><span class="muted">[^<]*</span></span>\s*`+
		`<span class="share-number">([^<]*)</span>`).FindAllStringSubmatch(page, -1) {
		top = append(top, html.UnescapeString(m[1]+" "+m[2]+": "+m[3]))
	}
	return top
}

func TestFiguresThroughTheAPI(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	s := newSiteIn(t, testBase, dbtest.Pool(t), berlin)
	admin := sessionCookie(t, s.post("/setup", s.setupValues()))
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(member, url.Values{"slug": {"sale"}})
	id, err := strconv.ParseInt(strings.TrimPrefix(path, "/app/links/"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	address := fmt.Sprintf("%s/%d/stats", linksPath, id)
	key := s.newKey(member, keyValues("Report", "read", ""))
	actor, _, err := s.users.UserByKey(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	// Twelve sites, so that the smallest two are added up. The first has the most.
	var clicks []stored
	for i := range 12 {
		for range 12 - i {
			clicks = append(clicks, stored{
				site: fmt.Sprintf("site-%02d.example.org", i), country: []string{"DE", "FR", "GB", ""}[i%4],
				device: []string{"desktop", "mobile", ""}[i%3], browser: []string{"Safari", "Firefox"}[i%2],
				system: []string{"iOS", "Windows", "Linux"}[i%3], qr: i%3 == 0, visitor: byte(i),
			})
		}
	}
	const recent = 78
	day := 24 * time.Hour
	january := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s.addClicks("sale", append(clicks,
		stored{bot: true, country: "US", qr: true}, stored{bot: true, at: january},
		stored{at: time.Now().Add(-3 * day)}, stored{at: time.Now().Add(-20 * day)}, stored{at: time.Now().Add(-60 * day)},
		stored{at: january, country: "DE", qr: true}, stored{at: january.Add(2 * day)},
	)...)

	for _, tc := range []struct {
		query, applied, unit string
		days                 [2]string // of a custom range
		clicks, bots         int64
		values               int
	}{
		{"", "30d", "day", [2]string{}, recent + 2, 1, 30},
		{"?range=24h", "24h", "hour", [2]string{}, recent, 1, 24},
		{"?range=7d", "7d", "day", [2]string{}, recent + 1, 1, 7},
		{"?range=30d", "30d", "day", [2]string{}, recent + 2, 1, 30},
		{"?range=90d", "90d", "day", [2]string{}, recent + 3, 1, 90},
		{"?range=custom&from=2026-01-05&to=2026-01-07", "custom", "day", [2]string{"2026-01-05", "2026-01-07"}, 2, 1, 3},
	} {
		before := time.Now()
		got, _ := figuresOf(t, tc.query, s.api(http.MethodGet, address+tc.query, key, ""))
		after := time.Now()
		if got.Range != tc.applied || got.OverTime.Unit != tc.unit || got.TimeZone != "Europe/Berlin" ||
			got.Clicks != tc.clicks || got.Bots != tc.bots || len(got.OverTime.Values) != tc.values {
			t.Errorf("%q: range %s by %s in %s, %d clicks, %d by bots, %d values", tc.query, got.Range, got.OverTime.Unit,
				got.TimeZone, got.Clicks, got.Bots, len(got.OverTime.Values))
		}

		// Every figure is the one that the link's page gets.
		want, err := s.analytics.OfLink(t.Context(), actor, id, analytics.Range{Name: tc.applied, From: tc.days[0], To: tc.days[1]})
		if err != nil {
			t.Fatal(err)
		}
		s.wantFigures(fmt.Sprintf("%q", tc.query), got, want, before, after)
		if tc.applied == "custom" && got.To != "2026-01-08T00:00:00+01:00" {
			t.Errorf("%q: to is %s", tc.query, got.To)
		}
		page := body(t, s.get(path+tc.query, member))
		wantSameOnPage(t, fmt.Sprintf("%q", tc.query), page, got)
		wantOnPage(t, tc.query, page, "1 click by bots is not included.")
	}

	got, _ := figuresOf(t, "30 days", s.api(http.MethodGet, address, key, ""))
	if len(got.Sites) != 11 || got.Sites[0] != (apiEntry{"site-00.example.org", 12, 12.0 / 80}) || got.Sites[10].Name != "Other" {
		t.Errorf("the sites are %v", got.Sites)
	}
	if len(got.Countries) != 4 || !slices.ContainsFunc(got.Countries, func(e apiEntry) bool { return e.Name == "Germany" }) {
		t.Errorf("the countries are %v", got.Countries)
	}

	// The clocks go forward in the middle of these days.
	s.addClicks("sale", stored{at: time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC)})
	got, _ = figuresOf(t, "clock change", s.api(http.MethodGet, address+"?range=custom&from=2026-03-28&to=2026-03-30", key, ""))
	want := []apiPoint{{"2026-03-28T00:00:00+01:00", 0}, {"2026-03-29T00:00:00+01:00", 1}, {"2026-03-30T00:00:00+02:00", 0}}
	if got.From != want[0].Start || got.To != "2026-03-31T00:00:00+02:00" || !slices.Equal(got.OverTime.Values, want) {
		t.Errorf("clock change: from %s to %s with %v", got.From, got.To, got.OverTime.Values)
	}
}

func TestFiguresWithoutClicks(t *testing.T) {
	s, member, key := newAPISite(t)
	id := s.linkID(member, url.Values{})
	for _, query := range []string{"", "?range=24h", "?range=custom&from=2026-01-05&to=2026-01-05"} {
		got, text := figuresOf(t, query, s.api(http.MethodGet, linksPath+"/"+id+"/stats"+query, key, ""))
		for _, name := range []string{"countries", "devices", "browsers", "operating_systems", "referrers"} {
			if !strings.Contains(text, `"`+name+`":[]`) {
				t.Errorf("%q: %s is not an empty list: %s", query, name, text)
			}
		}
		if got.Clicks != 0 || got.Visitors != 0 || got.FromQR != 0 || got.Others != 0 || len(got.OverTime.Values) == 0 || got.TimeZone != "UTC" {
			t.Errorf("%q: got %s", query, text)
		}
	}
}

func TestOverviewThroughTheAPI(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	s := newSiteIn(t, testBase, dbtest.Pool(t), berlin)
	admin := sessionCookie(t, s.post("/setup", s.setupValues()))
	member := s.addUser(admin, "member@example.com", "user")

	// Twelve links, so that two are not among the top ones. The last has the most
	// clicks, every second one has the tag, and every third one a title.
	for i := range 12 {
		values := url.Values{"slug": {fmt.Sprintf("link-%02d", i)}, "tags": {[]string{"summer, sale", "winter"}[i%2]}}
		if i%3 == 0 {
			values.Set("title", fmt.Sprintf("Title & %d", i))
		}
		s.addLink(member, values)
		for n := range i + 1 {
			s.addClicks(values.Get("slug"), stored{
				site: fmt.Sprintf("site-%02d.example.org", i), country: []string{"DE", "FR", "GB", ""}[i%4],
				device: []string{"desktop", "mobile", ""}[i%3], browser: []string{"Safari", "Firefox"}[n%2],
				system: []string{"iOS", "Windows", "Linux"}[i%3], qr: n%3 == 0, visitor: byte(n), // the same people on every link
			})
		}
	}
	const recent, tagged = 78, 36
	day := 24 * time.Hour
	january := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s.addClicks("link-00", stored{bot: true, country: "US", qr: true}, stored{bot: true, at: january},
		stored{at: time.Now().Add(-3 * day)}, stored{at: time.Now().Add(-20 * day)}, stored{at: time.Now().Add(-60 * day)},
		stored{at: january, country: "DE", qr: true})
	s.addClicks("link-01", stored{bot: true}, stored{at: january.Add(2 * day)})
	// An admin's page shows only their own links, unless they choose others.
	s.addLink(admin, url.Values{"slug": {"admins"}, "tags": {"summer"}})
	s.addClicks("admins", stored{country: "AT", visitor: 99}, stored{bot: true}, stored{at: january})

	people := []struct {
		name   string
		cookie *http.Cookie
		key    string
		actor  users.User // as in the dashboard
	}{
		{name: "a user", cookie: member, actor: users.User{ID: 2, Role: users.RoleUser}},
		{name: "an admin", cookie: admin, actor: users.User{ID: 1, Role: users.RoleAdmin}},
	}
	for i := range people {
		people[i].key = s.newKey(people[i].cookie, keyValues("Report", "read", ""))
	}
	const inJanuary = "range=custom&from=2026-01-05&to=2026-01-07"
	for _, tc := range []struct {
		query, applied string
		tag            string
		clicks, bots   int64 // of the user
		top            int
	}{
		{"", "30d", "", recent + 2, 2, 10},
		{"?tag=", "30d", "", recent + 2, 2, 10},
		{"?range=24h", "24h", "", recent, 2, 10},
		{"?range=7d", "7d", "", recent + 1, 2, 10},
		{"?range=30d", "30d", "", recent + 2, 2, 10},
		{"?range=90d", "90d", "", recent + 3, 2, 10},
		{"?" + inJanuary, "custom", "", 2, 1, 2},
		{"?tag=summer", "30d", "summer", tagged + 2, 1, 6},
		{"?tag=+Summer+", "30d", "summer", tagged + 2, 1, 6},
		{"?range=24h&tag=summer", "24h", "summer", tagged, 1, 6},
		{"?range=7d&tag=summer", "7d", "summer", tagged + 1, 1, 6},
		{"?range=30d&tag=summer", "30d", "summer", tagged + 2, 1, 6},
		{"?range=90d&tag=summer", "90d", "summer", tagged + 3, 1, 6},
		{"?tag=summer&" + inJanuary, "custom", "summer", 1, 1, 1},
		{"?range=7d&tag=winter", "7d", "winter", recent - tagged, 1, 6},
	} {
		for _, p := range people {
			what := fmt.Sprintf("%s, %q", p.name, tc.query)
			before := time.Now()
			got, _ := overviewOf(t, what, s.api(http.MethodGet, statsPath+tc.query, p.key, ""))
			after := time.Now()
			if got.Range != tc.applied || p.cookie == member && (got.Clicks != tc.clicks || got.Bots != tc.bots || len(got.TopLinks) != tc.top) {
				t.Errorf("%s: range %s, %d clicks, %d by bots, %d top links", what, got.Range, got.Clicks, got.Bots, len(got.TopLinks))
			}

			asked := analytics.Range{Name: tc.applied}
			if tc.applied == "custom" {
				asked.From, asked.To = "2026-01-05", "2026-01-07"
			}
			want, err := s.analytics.Overview(t.Context(), p.actor, links.Filter{Tag: tc.tag}, asked)
			if err != nil {
				t.Fatal(err)
			}
			s.wantFigures(what, got.apiFigures, want, before, after)
			var top []apiTopLink
			for _, l := range want.TopLinks {
				top = append(top, apiTopLink{l.ID, testBase + "/" + l.Slug, l.Slug, l.Title, l.Clicks, l.Share})
			}
			if !slices.Equal(got.TopLinks, top) {
				t.Errorf("%s: the top links are %v, want %v", what, got.TopLinks, top)
			}
			if !slices.IsSortedFunc(got.TopLinks, func(a, b apiTopLink) int { return cmp.Compare(b.Clicks, a.Clicks) }) {
				t.Errorf("%s: the top links are not in order: %v", what, got.TopLinks)
			}
			page := body(t, s.get("/app/analytics"+tc.query, p.cookie))
			wantSameOnPage(t, what, page, got.apiFigures)
			var inAnswer []string
			for _, l := range got.TopLinks {
				inAnswer = append(inAnswer, fmt.Sprint(l.ID, " ", cmp.Or(l.Title, l.Slug), ": ",
					newBar(analytics.Entry{Clicks: l.Clicks, Share: l.Share}).Text))
			}
			if onPage := topLinksOnPage(page); !slices.Equal(onPage, inAnswer) {
				t.Errorf("%s: the page has the top links %q, the API %q", what, onPage, inAnswer)
			}
		}
	}

	got, _ := overviewOf(t, "24 hours", s.api(http.MethodGet, statsPath+"?range=24h", people[0].key, ""))
	if first, want := got.TopLinks[0], (apiTopLink{12, testBase + "/link-11", "link-11", "", 12, 12.0 / 78}); first != want {
		t.Errorf("the first top link is %+v, want %+v", first, want)
	}
	if third, want := got.TopLinks[2], (apiTopLink{10, testBase + "/link-09", "link-09", "Title & 9", 10, 10.0 / 78}); third != want {
		t.Errorf("the third top link is %+v, want %+v", third, want)
	}
	if got.Visitors != 12 {
		t.Errorf("%d unique visitors, want 12: each counts once, on however many links", got.Visitors)
	}
}

func TestOverviewWithNothingToCount(t *testing.T) {
	s, member, key := newAPISite(t)
	check := func(what, query string) {
		t.Helper()
		got, text := overviewOf(t, what, s.api(http.MethodGet, statsPath+query, key, ""))
		for _, name := range []string{"countries", "devices", "browsers", "operating_systems", "referrers", "top_links"} {
			if !strings.Contains(text, `"`+name+`":[]`) {
				t.Errorf("%s: %s is not an empty list: %s", what, name, text)
			}
		}
		if got.Clicks != 0 || got.Visitors != 0 || got.Bots != 0 || got.FromQR != 0 || got.Others != 0 || len(got.OverTime.Values) == 0 ||
			slices.ContainsFunc(got.OverTime.Values, func(p apiPoint) bool { return p.Clicks != 0 }) {
			t.Errorf("%s: got %s", what, text)
		}
	}
	check("without links", "")
	check("without links, custom", "?range=custom&from=2026-01-05&to=2026-01-05")
	s.addLink(member, url.Values{"slug": {"sale"}, "tags": {"summer"}})
	check("without clicks", "?range=24h")
	s.addClicks("sale", stored{}, stored{bot: true})
	check("a tag that no link has", "?tag=unknown")
	check("a part of a tag", "?tag=summ")
}

func TestWrongParametersOfTheFigures(t *testing.T) {
	s, member, key := newAPISite(t)
	address := linksPath + "/" + s.linkID(member, url.Values{}) + "/stats"
	for _, tc := range []struct {
		query  string
		fields []string
	}{
		{"?range=custom", []string{"from", "to"}},
		{"?range=custom&from=2026-01-05", []string{"to"}},
		{"?range=custom&to=2026-01-05", []string{"from"}},
		{"?range=custom&from=nope&to=2026-01-05", []string{"from"}},
		{"?range=custom&from=2026-02-30&to=2026-03-02", []string{"from"}},
		{"?range=custom&from=2026-03-02&to=2026-03-01", []string{"to"}},
		{"?from=2026-01-05", []string{"from"}},
		{"?range=7d&to=2026-01-05", []string{"to"}},
		{"?range=24h&from=&to=", []string{"from", "to"}},
		{"?range=1y", []string{"range"}},
		{"?range=7D", []string{"range"}},
		{"?range=", []string{"range"}},
		{"?range=7d&range=30d", []string{"range"}},
		{"?nope=1", []string{"nope"}},
		{"?range=1y&nope=1", []string{"nope", "range"}},
		{"?range=custom&from=bad&nope=1", []string{"from", "nope", "to"}},
		{"?range=custom&from=2026-01-05&from=2026-01-06", []string{"from", "to"}},
	} {
		fields := wantAPIError(t, tc.query, s.api(http.MethodGet, address+tc.query, key, ""), 422, "invalid_fields")
		for _, name := range tc.fields {
			if fields[name] == "" {
				t.Errorf("%s: %s is not named: %v", tc.query, name, fields)
			}
		}
		overview := wantAPIError(t, "overview"+tc.query, s.api(http.MethodGet, statsPath+tc.query, key, ""), 422, "invalid_fields")
		if !maps.Equal(overview, fields) {
			t.Errorf("%s: the overview says %v, and a link %v", tc.query, overview, fields)
		}
		if len(fields) != len(tc.fields) {
			t.Errorf("%s: got %v, want only %v", tc.query, fields, tc.fields)
		}
		if message := fields["range"]; slices.Equal(tc.fields, []string{"range"}) && tc.query != "?range=7d&range=30d" {
			for _, allowed := range []string{"24h", "7d", "30d", "90d", "custom"} {
				if !strings.Contains(message, allowed) {
					t.Errorf("%s: the message %q does not name %s", tc.query, message, allowed)
				}
			}
		}
	}
	for _, path := range []string{address, statsPath} {
		wantAPIError(t, "unreadable query", s.api(http.MethodGet, path+"?a=%zz", key, ""), 400, "invalid_request")
	}
	if fields := wantAPIError(t, "a tag for one link", s.api(http.MethodGet, address+"?tag=x", key, ""), 422, "invalid_fields"); fields["tag"] == "" {
		t.Errorf("a tag for one link: got %v", fields)
	}
}

func TestWrongParametersOfTheOverview(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	for name, cookie := range map[string]*http.Cookie{"an admin": admin, "a user": member} {
		key := s.newKey(cookie, keyValues("Report", "read", ""))
		for query, want := range map[string][]string{
			"?owner=all":                           {"owner"},
			"?owner=":                              {"owner"},
			"?owner=2&tag=x&range=7d":              {"owner"},
			"?user_id=2":                           {"user_id"},
			"?owner_id=2&everyone=true&id=1&Tag=x": {"Tag", "everyone", "id", "owner_id"},
			"?tag=a&tag=b":                         {"tag"},
			"?tag=a&tag=a&owner=1&range=1y&from=nope": {"from", "owner", "range", "tag"},
			"?q=x&status=active&limit=5&cursor=nope":  {"cursor", "limit", "q", "status"},
			"?owner=all&range=custom&from=2026-02-30": {"from", "owner", "to"},
		} {
			fields := wantAPIError(t, name+query, s.api(http.MethodGet, statsPath+query, key, ""), 422, "invalid_fields")
			if got := slices.Sorted(maps.Keys(fields)); !slices.Equal(got, want) {
				t.Errorf("%s, %s: named are %q, want %q", name, query, got, want)
			}
		}
	}
}

func TestQRCodeThroughTheAPI(t *testing.T) {
	s, member, _ := newAPISite(t)
	path := s.addLink(member, url.Values{"slug": {"summer-sale"}})
	address := linksPath + strings.TrimPrefix(path, "/app/links") + "/qr"
	key := s.newKey(member, keyValues("Design", "read", ""))

	for query, kind := range map[string]string{
		"": "image/svg+xml", "?format=svg": "image/svg+xml", "?format=png": "image/png",
		"?format=png&size=256": "image/png", "?format=png&size=512": "image/png", "?format=png&size=1024": "image/png",
	} {
		res := s.api(http.MethodGet, address+query, key, "")
		wantStatus(t, "qr"+query, res, 200)
		for name, want := range map[string]string{
			"Content-Type": kind, "Content-Disposition": "", "Cache-Control": "private, no-store",
		} {
			if got := res.Header.Get(name); got != want {
				t.Errorf("qr%s: %s is %q, want %q", query, name, got, want)
			}
		}
		picture, offered := body(t, res), s.get(path+"/qr"+query, member)
		wantStatus(t, "dashboard qr"+query, offered, 200)
		if picture == "" || picture != body(t, offered) {
			t.Errorf("qr%s: not the picture of the dashboard", query)
		}
	}

	for query, field := range map[string]string{
		"?format=gif": "format", "?format=": "format", "?format=PNG": "format", "?format=gif&size=256": "format",
		"?size=256": "size", "?format=svg&size=512": "size", "?format=png&size=300": "size", "?format=png&size=": "size",
		"?format=png&size=big": "size", "?download=1": "download", "?format=png&format=svg": "format",
	} {
		fields := wantAPIError(t, query, s.api(http.MethodGet, address+query, key, ""), 422, "invalid_fields")
		if fields[field] == "" || len(fields) != 1 {
			t.Errorf("%s: got %v, want only %s", query, fields, field)
		}
		var allowed []string
		switch {
		case query == "?format=png&format=svg":
		case field == "format":
			allowed = []string{"svg", "png"}
		case field == "size":
			allowed = []string{"256", "512", "1024", "png"}
		}
		for _, value := range allowed {
			if !strings.Contains(fields[field], value) {
				t.Errorf("%s: the message %q does not name %s", query, fields[field], value)
			}
		}
	}
}

func TestFiguresAndQRCodesOfOtherPeoplesLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	theirs := s.linkID(member, url.Values{})
	key := s.newKey(admin, keyValues("Report", "read", ""))
	for _, id := range []string{theirs, "999999", "nope"} {
		for _, rest := range []string{"/stats", "/stats?range=1y", "/stats?nope=1", "/stats?a=%zz", "/qr", "/qr?format=gif", "/qr?size=300", "/qr?a=%zz"} {
			wantAPIError(t, id+rest, s.api(http.MethodGet, linksPath+"/"+id+rest, key, ""), 404, "not_found")
		}
	}
}
