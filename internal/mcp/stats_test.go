package mcp

import (
	"cmp"
	"fmt"
	"reflect"
	"testing"
	"time"

	"penny/internal/db/dbtest"
	"penny/internal/users"
)

const linkFigures = "get_link_stats"

// seen is one click in the database. Empty fields mean unknown.
type seen struct {
	at                                     time.Time
	country, device, browser, system, site string
	qr, bot                                bool
	visitor                                byte
}

// addClicks stores clicks on a link and counts them on it, as Penny does.
func (p *penny) addClicks(t *testing.T, link int64, clicks ...seen) {
	t.Helper()
	for _, c := range clicks {
		p.exec(t, `WITH click AS (
				INSERT INTO clicks (id, link_id, ts, country, device, browser, os, referrer_domain, is_qr, is_bot, visitor_hash)
				VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING link_id, is_bot)
			UPDATE links SET click_count = click_count + 1 FROM click WHERE links.id = click.link_id AND NOT click.is_bot`,
			link, c.at, c.country, c.device, c.browser, c.system, c.site, c.qr, c.bot, append([]byte{c.visitor}, make([]byte, 15)...))
	}
}

// inCustom are days long ago, so that only a custom range covers their clicks.
const inCustom = `"range": "custom", "from": "2026-01-05", "to": "2026-01-07"`

// someClicks differ in all that the figures count. Of those that are no bots, 4
// are within the last 24 hours, 1 more within 7 days, 1 more within 30 days, 1
// more within 90 days, and 2 are within inCustom. None is so near the edge of a
// range that it could leave it during a test.
func someClicks() []seen {
	now, day := time.Now(), 24*time.Hour
	january := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	return []seen{
		{at: now.Add(-time.Minute), country: "DE", device: "desktop", browser: "Firefox", system: "Linux", site: "news.example.org"},
		{at: now.Add(-2 * time.Hour), country: "DE", device: "mobile", browser: "Safari", system: "iOS", qr: true, visitor: 1},
		{at: now.Add(-2 * time.Hour), country: "FR", device: "tablet", browser: "Safari", system: "iOS", visitor: 1},
		{at: now.Add(-3 * time.Hour), site: "blog.example.org", visitor: 2},
		{at: now.Add(-3 * time.Hour), country: "US", bot: true, qr: true},
		{at: now.Add(-3 * day), country: "GB", device: "desktop", browser: "Chrome", system: "Windows", visitor: 1},
		{at: now.Add(-20 * day), country: "AT", browser: "Edge", qr: true},
		{at: now.Add(-60 * day), system: "Android", site: "news.example.org"},
		{at: january, country: "DE", qr: true},
		{at: january.Add(2 * day), device: "mobile", visitor: 3},
		{at: january, bot: true},
	}
}

var ranges = []struct {
	inputs, query string
	clicks        float64 // of someClicks
}{
	{``, "", 6},
	{`"range": "24h"`, "range=24h", 4},
	{`"range": "7d"`, "range=7d", 5},
	{`"range": "30d"`, "range=30d", 6},
	{`"range": "90d"`, "range=90d", 7},
	{inCustom, "range=custom&from=2026-01-05&to=2026-01-07", 2},
}

// wantFiguresOfTheAPI calls a tool and checks that its answer is that of the API
// at path, in every field. It returns the answer.
func (p *penny) wantFiguresOfTheAPI(t *testing.T, a *assistant, key, tool, arguments, path string) map[string]any {
	t.Helper()
	for {
		before := time.Now()
		byTool := parsed(t, a.answer(t, tool, arguments))
		after := time.Now()
		byAPI := p.apiAnswer(t, key, path)
		// The ranges move when an hour begins, in the zones of these tests too.
		if !time.Now().Truncate(time.Hour).Equal(before.Truncate(time.Hour)) {
			continue
		}
		if byAPI["range"] != "custom" {
			// Then "to" is the moment of each request.
			to, err := time.Parse(time.RFC3339, fmt.Sprint(byTool["to"]))
			if err != nil || to.Before(before) || to.After(after) {
				t.Errorf("%s %s: to is %v, not the time of the call: %v", tool, arguments, byTool["to"], err)
			}
			byAPI["to"] = byTool["to"]
		}
		if !reflect.DeepEqual(byTool, byAPI) {
			t.Errorf("%s %s:\n got %v\nwant %v", tool, arguments, byTool, byAPI)
		}
		return byTool
	}
}

// newPennyInBerlin has a time zone that is not UTC.
func newPennyInBerlin(t *testing.T) *penny {
	t.Helper()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return newPennyWith(t, dbtest.Pool(t), berlin, plenty)
}

func TestTheFiguresOfALink(t *testing.T) {
	p := newPennyInBerlin(t)
	writing := p.newKey(t, p.admin, users.ScopeReadWrite)
	id := p.newLink(t, writing, `{"destination": "https://www.example.com/"}`)
	other := p.newLink(t, writing, `{"destination": "https://www.example.com/other"}`)
	p.addClicks(t, id, someClicks()...)
	p.addClicks(t, other, seen{at: time.Now().Add(-time.Minute)})
	key := p.newKey(t, p.admin, users.ScopeRead)
	a := p.connect(t, key)

	for _, tc := range ranges {
		arguments := fmt.Sprintf(`{"link_id": %d}`, id)
		if tc.inputs != "" {
			arguments = fmt.Sprintf(`{"link_id": %d, %s}`, id, tc.inputs)
		}
		got := p.wantFiguresOfTheAPI(t, a, key, linkFigures, arguments, fmt.Sprintf("/api/v1/links/%d/stats?%s", id, tc.query))
		applied := cmp.Or(parsed(t, "{"+tc.inputs+"}")["range"], any("30d"))
		if got["range"] != applied || got["time_zone"] != "Europe/Berlin" || got["clicks"] != tc.clicks || got["bot_clicks_left_out"] != 1.0 {
			t.Errorf("%s: got %v", arguments, got)
		}
	}
}

func TestTheFiguresOfALinkAreRefused(t *testing.T) {
	p := newPennyInBerlin(t)
	p.newLink(t, p.newKey(t, p.admin, users.ScopeReadWrite), `{"destination": "https://www.example.com/"}`)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeRead))
	const (
		wrong     = "Correct these inputs:\n"
		noDays    = "Send this only with range=custom."
		noSuchDay = "Enter a day that exists, like 2026-12-22."
	)
	for inputs, want := range map[string]string{
		`"from": "2026-01-05"`:                                    wrong + "from: " + noDays,
		`"range": "7d", "to": "2026-01-05"`:                       wrong + "to: " + noDays,
		`"range": "24h", "from": "2026-01-05", "to": ""`:          wrong + "from: " + noDays + "\nto: " + noDays,
		`"range": "custom", "from": "2026-01-05"`:                 wrong + "to: " + noSuchDay,
		`"range": "custom", "to": "2026-01-05"`:                   wrong + "from: " + noSuchDay,
		`"range": "custom", "from": "2026-01-05", "to": "Monday"`: wrong + "to: " + noSuchDay,
		`"range": "1y"`: wrong + "range: Choose 24h, 7d, 30d, 90d or custom.",
	} {
		if got := a.refusal(t, linkFigures, `{"link_id": 1, `+inputs+`}`); got != want {
			t.Errorf("%s:\n got %s\nwant %s", inputs, got, want)
		}
	}

	if got, want := a.refusal(t, linkFigures, `{"link_id": 999999}`), (failure{kind: linkNotFound}).text(false); got != want {
		t.Errorf("got %s", got)
	}

	want := (failure{kind: inputRefused, fields: map[string]string{"link_id": badLinkID}}).text(false)
	for _, arguments := range []string{`{}`, `{"link_id": null}`, `{"link_id": 0}`, `{"link_id": "1"}`, `{"link_id": 1.5}`} {
		before := p.requests.Load()
		if got := a.refusal(t, linkFigures, arguments); got != want {
			t.Errorf("%s: got %s", arguments, got)
		}
		if sent := p.requests.Load() - before; sent != 0 {
			t.Errorf("%s: %d requests were sent", arguments, sent)
		}
	}
}
