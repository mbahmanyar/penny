package mcp

import (
	"cmp"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"penny/internal/users"
)

const overview = "get_overview_stats"

func TestTheOverview(t *testing.T) {
	p := newPennyInBerlin(t)
	member := p.addUser(t, "member@example.com")
	writing := p.newKey(t, member, users.ScopeReadWrite)
	// Twelve links, so that two are not among the top ones. The first has all the
	// clicks of someClicks, and the others one more each than the one before.
	for i := range 12 {
		id := p.newLink(t, writing, fmt.Sprintf(`{"destination": "https://www.example.com/", "title": "Link %d", "tags": [%q]}`,
			i, []string{"summer", "winter"}[i%2]))
		if i == 0 {
			p.addClicks(t, id, someClicks()...)
			continue
		}
		for range i {
			p.addClicks(t, id, someClicks()[0])
		}
	}
	const others = 66 // the clicks of the other eleven, all within the last 24 hours
	key := p.newKey(t, member, users.ScopeRead)
	a := p.connect(t, key)

	for _, tc := range ranges {
		for _, tag := range []string{"", "summer", "winter"} {
			var inputs []string
			if tc.inputs != "" {
				inputs = append(inputs, tc.inputs)
			}
			if tag != "" {
				inputs = append(inputs, fmt.Sprintf(`"tag": %q`, tag))
			}
			arguments := "{" + strings.Join(inputs, ", ") + "}"
			got := p.wantFiguresOfTheAPI(t, a, key, overview, arguments, "/api/v1/stats?"+tc.query+"&tag="+tag)
			applied := cmp.Or(parsed(t, "{"+tc.inputs+"}")["range"], any("30d"))
			top := got["top_links"].([]any)
			if got["range"] != applied || got["time_zone"] != "Europe/Berlin" || (tag != "winter" || applied != "custom") && len(top) == 0 {
				t.Errorf("%s: got %v", arguments, got)
			}
			if tag == "" && applied != "custom" && (got["clicks"] != tc.clicks+others || len(top) != 10) {
				t.Errorf("%s: %v clicks and %d top links", arguments, got["clicks"], len(top))
			}
		}
	}
}

func TestAnOverviewWithNothingToCount(t *testing.T) {
	p := newPennyInBerlin(t)
	writing := p.newKey(t, p.admin, users.ScopeReadWrite)
	id := p.newLink(t, writing, `{"destination": "https://www.example.com/", "tags": ["summer"]}`)
	p.addClicks(t, id, someClicks()...)
	without := p.connect(t, p.newKey(t, p.addUser(t, "member@example.com"), users.ScopeRead))
	admin := p.connect(t, p.newKey(t, p.admin, users.ScopeRead))

	for _, tc := range []struct {
		who       string
		assistant *assistant
		arguments string
	}{
		{"an owner without links", without, `{}`},
		{"a tag that no link has", admin, `{"tag": "autumn"}`},
	} {
		got := parsed(t, tc.assistant.answer(t, overview, tc.arguments))
		for _, name := range []string{"clicks", "unique_visitors", "bot_clicks_left_out", "qr_clicks", "other_clicks"} {
			if got[name] != 0.0 {
				t.Errorf("%s: %s is %v", tc.who, name, got[name])
			}
		}
		for _, name := range []string{"countries", "devices", "browsers", "operating_systems", "referrers", "top_links"} {
			if !reflect.DeepEqual(got[name], []any{}) {
				t.Errorf("%s: %s is %v", tc.who, name, got[name])
			}
		}
	}
}

func TestTheOverviewIsRefused(t *testing.T) {
	p := newPennyInBerlin(t)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeRead))
	const wrong = "Correct these inputs:\n"
	for arguments, want := range map[string]string{
		`{"to": "2026-01-05"}`: wrong + "to: Send this only with range=custom.",
		`{"range": "custom", "from": "2026-01-07", "to": "2026-01-05"}`: wrong + "to: The last day cannot be before the first.",
		`{"range": "custom", "from": "2025-12-31", "to": "2026-01-05"}`: wrong +
			"from: Choose a day in 2026 or later. Penny has no clicks from before.",
		`{"range": "year", "tag": "summer"}`: wrong + "range: Choose 24h, 7d, 30d, 90d or custom.",
	} {
		if got := a.refusal(t, overview, arguments); got != want {
			t.Errorf("%s:\n got %s\nwant %s", arguments, got, want)
		}
	}

	before := p.requests.Load()
	got := a.refusal(t, overview, `{"link_id": 1, "owner": 1, "user_id": 1, "q": "x"}`)
	const unknown = ": this tool has no such input."
	if want := "Nothing was sent to Penny. link_id" + unknown + " owner" + unknown + " q" + unknown + " user_id" + unknown; got != want {
		t.Errorf("got %s", got)
	}
	if sent := p.requests.Load() - before; sent != 0 {
		t.Errorf("%d requests were sent", sent)
	}

	// Only a tool with a link ID can have asked for something that is not there.
	elsewhere := answering(http.StatusNotFound, `{"error": {"code": "not_found"}}`)
	p.instead.Store(&elsewhere)
	if got, want := a.refusal(t, overview, `{}`), (failure{kind: notPenny}).text(false); got != want {
		t.Errorf("got %s", got)
	}
}
