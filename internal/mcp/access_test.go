package mcp

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"penny/internal/links"
	"penny/internal/users"
)

// object is the part of a JSON schema that the tools use.
type object struct {
	Type        string            `json:"type"`
	Description string            `json:"description"`
	Properties  map[string]object `json:"properties"`
	Required    []string          `json:"required"`
	More        *bool             `json:"additionalProperties"`
	Enum        []string          `json:"enum"`
}

// schemas returns the inputs of each tool, as an assistant sees them.
func (a *assistant) schemas(t *testing.T) map[string]object {
	t.Helper()
	offered, err := a.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[string]object{}
	for _, about := range offered.Tools {
		text, err := json.Marshal(about.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema object
		if err := json.Unmarshal(text, &schema); err != nil {
			t.Fatalf("%s: %v in %s", about.Name, err, text)
		}
		inputs[about.Name] = schema
	}
	return inputs
}

// everyInput has the arguments of a call with all inputs of each tool, which works
// for the owner of link 1 in a list of more than one page. The %s is a cursor.
var everyInput = map[string]string{
	creating: `{` + someURL + `, "slug": "every-input", "title": "Sale", "tags": ["sale"], "expires_at": "2099-06-30T18:00:00Z",
		"utm": {"source": "google", "medium": "cpc", "campaign": "sale", "term": "shoes", "content": "story"}}`,
	listing:     `{"query": "example", "tag": "shared", "status": "active", "limit": 1, "cursor": "%s"}`,
	linkFigures: `{"link_id": 1, ` + inCustom + `}`,
	overview:    `{"tag": "shared", ` + inCustom + `}`,
}

// with returns arguments with one more input, whose value is JSON.
func with(arguments, name, value string) string {
	start := strings.TrimSuffix(strings.TrimSpace(arguments), "}")
	if start != "{" {
		start += ", "
	}
	return fmt.Sprintf("%s%q: %s}", start, name, value)
}

func TestTheOfferedTools(t *testing.T) {
	p := newPenny(t)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	offered, err := a.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, about := range offered.Tools {
		names = append(names, about.Name)
		if about.Description == "" {
			t.Errorf("%s has no description", about.Name)
		}
		marks := about.Annotations
		if marks == nil {
			t.Errorf("%s has no marks", about.Name)
			continue
		}
		// A tool counts as destructive unless it says that it is not.
		reads := marks.ReadOnlyHint
		onlyAdds := !reads && !marks.IdempotentHint && marks.DestructiveHint != nil && !*marks.DestructiveHint
		if creates := about.Name == creating; onlyAdds != creates || reads == creates {
			t.Errorf("%s has the marks %+v", about.Name, *marks)
		}
	}
	slices.Sort(names)
	if want := []string{creating, linkFigures, overview, listing}; !slices.Equal(names, want) {
		t.Errorf("the tools are %q, want %q", names, want)
	}
}

// What a tool says about its inputs and what it accepts are written down apart, so
// this checks that they agree.
func TestTheSchemasAreWhatTheToolsAccept(t *testing.T) {
	p := newPenny(t)
	owner := p.newKey(t, p.admin, users.ScopeReadWrite)
	for range 2 {
		p.newLink(t, owner, `{"destination": "https://www.example.com/", "tags": ["shared"]}`)
	}
	a := p.connect(t, owner)
	cursor := parsed(t, a.answer(t, listing, `{"limit": 1}`))["next_cursor"].(string)

	described := func(what string, schema object, accepted []string, required, every map[string]any) {
		t.Helper()
		properties := slices.Sorted(maps.Keys(schema.Properties))
		if schema.Type != "object" || schema.More == nil || *schema.More {
			t.Errorf("%s: the schema does not say that it is an object without other inputs", what)
		}
		if !slices.Equal(properties, slices.Sorted(slices.Values(accepted))) {
			t.Errorf("%s: the schema has %q, but the tool accepts %q", what, properties, accepted)
		}
		if used := slices.Sorted(maps.Keys(every)); !slices.Equal(properties, used) {
			t.Errorf("%s: the schema has %q, but the call with every input has %q", what, properties, used)
		}
		if needed := slices.Sorted(maps.Keys(required)); !slices.Equal(slices.Sorted(slices.Values(schema.Required)), needed) {
			t.Errorf("%s: the schema requires %q, but the smallest call has %q", what, schema.Required, needed)
		}
		for name, property := range schema.Properties {
			if property.Description == "" || property.Type == "" {
				t.Errorf("%s: %s has no description or type", what, name)
			}
		}
	}
	schemas := a.schemas(t)
	for _, tool := range tools {
		name := tool.about.Name
		schema, smallest, every := schemas[name], validCalls[name], strings.Replace(everyInput[name], "%s", cursor, 1)
		required := parsed(t, smallest)
		described(name, schema, tool.inputs, required, parsed(t, every))
		a.answer(t, name, smallest)
		a.answer(t, name, every)

		withoutEach := func(inputs map[string]any) {
			t.Helper()
			for _, input := range slices.Collect(maps.Keys(inputs)) {
				value := inputs[input]
				delete(inputs, input)
				less, err := json.Marshal(required)
				if err != nil {
					t.Fatal(err)
				}
				a.refusal(t, name, string(less))
				inputs[input] = value
			}
		}
		withoutEach(required)
		if name == creating {
			utm := required["utm"].(map[string]any)
			described("utm", schema.Properties["utm"], slices.Concat(requiredUTM, optionalUTM), utm, parsed(t, every)["utm"].(map[string]any))
			withoutEach(utm)
		}

		for input, property := range schema.Properties {
			for _, value := range property.Enum {
				arguments := with(smallest, input, `"`+value+`"`)
				if value == "custom" {
					arguments = with(with(arguments, "from", `"2026-01-05"`), "to", `"2026-01-07"`)
				}
				a.answer(t, name, arguments)
			}
		}
	}
}

// Penny does not check that the rules are followed, so nothing else would notice
// that the assistant is no longer told one.
func TestTheNamingRulesAreDescribed(t *testing.T) {
	rules := slices.Collect(strings.Lines(strings.ToLower(createUTMLink.about.Description)))
	for what, terms := range map[string][]string{
		"form":     {"lowercase", "accents", "digits", "hyphens between words", "summer-sale"},
		"source":   {"source", "where", "placed", "instagram", "linkedin", "newsletter", "google", "partner"},
		"medium":   {"medium", "kind of channel", "social", "email", "cpc", "paid ads", "referral", "partners", "print", "paper", "posters"},
		"campaign": {"campaign", "what", "year", "month", "summer-sale-2027"},
		"others":   {"term", "only", "paid search", "content", "several links", "same channel", "story", "bio"},
		"earlier":  {"names", "earlier links", "unsure", "list_links"},
		"asking":   {"person names values", "use those", "not clear", "ask", "not make up a campaign"},
		"showing":  {"show the person", "short address", "utm fields"},
	} {
		if !slices.ContainsFunc(rules, func(line string) bool {
			return strings.HasPrefix(line, "- ") &&
				!slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(line, term) })
		}) {
			t.Errorf("%s: no rule has all of %q", what, terms)
		}
	}
}

// stored is every link as the database has it, by ID, whoever owns it.
func (p *penny) stored(t *testing.T) []string {
	t.Helper()
	var rows []string
	if err := p.pool.QueryRow(t.Context(), "SELECT array_agg(l::text ORDER BY id) FROM links l").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// wantUnchanged checks that all links are as they were before, and that as many
// were added as the test has created, none of them with a password or fallback.
func (p *penny) wantUnchanged(t *testing.T, before []string, created int) {
	t.Helper()
	after := p.stored(t)
	if len(after) != len(before)+created {
		t.Fatalf("there were %d links and now %d, want %d more", len(before), len(after), created)
	}
	for i, row := range before {
		if after[i] != row {
			t.Errorf("a link changed from\n%s to\n%s", row, after[i])
		}
	}
	if n := p.number(t, "SELECT count(*) FROM (SELECT * FROM links ORDER BY id OFFSET $1) l WHERE password_hash IS NOT NULL OR fallback_url <> ''",
		len(before)); n != 0 {
		t.Errorf("%d new links have a password or a fallback address", n)
	}
}

// person is someone with links, whose clicks differ from those of others in
// everything that the figures tell.
type person struct {
	name  string // is in the slug and title of each link, and a tag of each
	user  users.User
	click seen
}

// people are an admin and a user. Nobody has links yet.
func (p *penny) people(t *testing.T) (admin, user person) {
	t.Helper()
	return person{"boss", p.admin, seen{country: "DE", device: "desktop", browser: "Firefox", system: "Windows", site: "a.example.org", visitor: 1}},
		person{"member", p.addUser(t, "member@example.com"),
			seen{country: "FR", device: "mobile", browser: "Safari", system: "iOS", site: "m.example.org", visitor: 2}}
}

// addLinks gives someone a link of each status, the first with a password, with
// clicks in every range. It returns the IDs.
func (p *penny) addLinks(t *testing.T, who person) (ids []int64) {
	t.Helper()
	key := p.newKey(t, who.user, users.ScopeReadWrite)
	for i, more := range []string{`"password": "open sesame", "fallback_url": "https://example.com/over"`, `"title": "Sale"`,
		`"expires_at": "2099-01-01T00:00:00Z"`} {
		id := p.newLink(t, key, fmt.Sprintf(`{"destination": "https://www.example.com/%s", "slug": "%s-%d", "tags": ["shared", "%s"], %s}`,
			who.name, who.name, i, who.name, more))
		ids = append(ids, id)
		for _, at := range []time.Time{time.Now().Add(-time.Minute), time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC)} {
			click := who.click
			click.at = at
			p.addClicks(t, id, click)
			click.qr = true
			p.addClicks(t, id, click)
			click.bot = true
			p.addClicks(t, id, click)
		}
	}
	if status, answer := p.api(t, http.MethodPatch, fmt.Sprint("/api/v1/links/", ids[1]), key, `{"status": "disabled"}`); status != http.StatusOK {
		t.Fatalf("status %d: %s", status, answer)
	}
	p.exec(t, "UPDATE links SET expires_at = '2026-02-01T00:00:00Z' WHERE id = $1", ids[2])
	return ids
}

// numbersOf are the figures of an answer without its moments, which move with the
// clock. The clicks over time become their sum.
func numbersOf(t *testing.T, text string) map[string]any {
	t.Helper()
	figures := parsed(t, text)
	sum := 0.0
	for _, point := range figures["clicks_over_time"].(map[string]any)["values"].([]any) {
		sum += point.(map[string]any)["clicks"].(float64)
	}
	figures["clicks_over_time"] = sum
	for _, name := range []string{"range", "from", "to", "time_zone"} {
		delete(figures, name)
	}
	return figures
}

func TestNobodyElsesLinksAreCounted(t *testing.T) {
	for _, asks := range []string{"an admin", "a user"} {
		t.Run(asks, func(t *testing.T) {
			p := newPenny(t)
			owner, other := p.people(t)
			if asks == "a user" {
				owner, other = other, owner
			}
			own := p.addLinks(t, owner)
			a := p.connect(t, p.newKey(t, owner.user, users.ScopeReadWrite))

			// Asked before anyone else has a link, and again when someone has. Some ask
			// for the other person's links by name.
			listings := []string{`{}`, `{"limit": 100}`, `{"query": "example"}`, `{"query": "` + other.name + `"}`, `{"tag": "shared"}`,
				`{"tag": "SHARED", "query": "sale"}`, `{"tag": "` + other.name + `"}`, `{"status": "active"}`, `{"status": "disabled"}`,
				`{"status": "expired"}`, `{"tag": "shared", "status": "disabled", "query": "example"}`}
			var periods []string
			for _, r := range ranges {
				for _, tag := range []string{"", `"tag": "shared"`, `"tag": "` + owner.name + `"`, `"tag": "` + other.name + `"`} {
					periods = append(periods, "{"+strings.Trim(tag+", "+r.inputs, ", ")+"}")
				}
			}
			answers := func() map[string]map[string]any {
				got := map[string]map[string]any{}
				for _, arguments := range listings {
					got[listing+arguments] = parsed(t, a.answer(t, listing, arguments))
				}
				for _, arguments := range periods {
					got[overview+arguments] = numbersOf(t, a.answer(t, overview, arguments))
				}
				for _, id := range own {
					arguments := fmt.Sprintf(`{"link_id": %d}`, id)
					got[linkFigures+arguments] = numbersOf(t, a.answer(t, linkFigures, arguments))
				}
				return got
			}
			alone := answers()
			others := p.addLinks(t, other)
			if err := links.NewService(p.pool, "127.0.0.1", time.UTC).Disable(t.Context(), p.admin, others[1], ""); err != nil {
				t.Fatal(err)
			}
			for question, got := range answers() {
				if want := alone[question]; !reflect.DeepEqual(got, want) {
					t.Errorf("%s: with another person's links\n got %v\nwant %v", question, got, want)
				}
			}

			// Both have something in every number and list, so that a leak would show.
			b := p.connect(t, p.newKey(t, other.user, users.ScopeRead))
			for _, arguments := range periods {
				tagged, _ := parsed(t, arguments)["tag"].(string)
				if tagged == owner.name || tagged == other.name {
					continue
				}
				mine, theirs := alone[overview+arguments], numbersOf(t, b.answer(t, overview, arguments))
				if len(mine) != 12 {
					t.Errorf("%s has the figures %v", arguments, mine)
				}
				for name := range mine {
					for _, value := range []any{mine[name], theirs[name]} {
						if list, ok := value.([]any); value == 0.0 || ok && len(list) == 0 {
							t.Errorf("%s: %s is %v, so a leak would not show", arguments, name, value)
						}
					}
				}
			}

			// One link at a time, also from a place in the other person's list.
			newest := slices.Clone(own)
			slices.Reverse(newest)
			if got := slices.Concat(a.pages(t, map[string]any{"limit": 1})...); !slices.Equal(got, newest) {
				t.Errorf("the pages have the links %v, want %v", got, newest)
			}
			cursor := parsed(t, b.answer(t, listing, `{"limit": 1}`))["next_cursor"]
			if got := slices.Concat(a.pages(t, map[string]any{"limit": 1, "cursor": cursor})...); !slices.Equal(got, newest) {
				t.Errorf("after another person's cursor come the links %v, want %v", got, newest)
			}
		})
	}
}

func TestNobodyElsesLinkIsConfirmed(t *testing.T) {
	const unknown = 999999
	p := newPenny(t)
	admin, user := p.people(t)
	idsOf := map[string][]int64{admin.name: p.addLinks(t, admin), user.name: p.addLinks(t, user)}
	service := links.NewService(p.pool, "127.0.0.1", time.UTC)
	if err := service.Disable(t.Context(), p.admin, idsOf[user.name][1], "Spam"); err != nil {
		t.Fatal(err)
	}
	// One's own deleted link is gone as well.
	gone := p.newLink(t, p.newKey(t, p.admin, users.ScopeReadWrite), `{"destination": "https://www.example.com/", "slug": "gone"}`)
	if err := service.Delete(t.Context(), p.admin, gone); err != nil {
		t.Fatal(err)
	}
	before := p.stored(t)

	// Arguments with an ID in place of the %d. Penny gets to see those in sent, so
	// there the link decides. Those in refused never get that far.
	sent := []string{`{"link_id": %d}`, `{"link_id": %d, "range": null}`, `{"link_id": %d, "range": ""}`, `{"link_id": %d, "range": "nope"}`,
		`{"link_id": %d, "range": 7}`, `{"link_id": %d, "range": "custom"}`, `{"link_id": %d, "range": "custom", "from": "2026-01-05"}`,
		`{"link_id": %d, "range": "custom", "from": "2026-02-30", "to": "x\u0000"}`, `{"link_id": %d, "range": "custom", "from": "2026-01-07", "to": "2026-01-05"}`,
		`{"link_id": %d, "from": "2026-01-05"}`, `{"link_id": %d, "range": "7d", "from": "", "to": ""}`}
	for _, r := range ranges[1:] {
		sent = append(sent, `{"link_id": %d, `+r.inputs+`}`)
	}
	refused := []string{`{"link_id": "%d"}`, `{"link_id": %d.0}`, `{"link_id": -%d}`, `{"link_id": %d, "range": ["7d"]}`, `{"link_id": %d, "to": true}`,
		`{"link_id": %d, "password": "open sesame"}`, `{"link_id": %d, "owner": "all", "user_id": 2}`, `{"link_id": %d, "tag": "shared"}`}
	notFound := (failure{kind: linkNotFound}).text(false)

	for _, tc := range []struct{ asks, other person }{{admin, user}, {user, admin}} {
		a := p.connect(t, p.newKey(t, tc.asks.user, users.ScopeReadWrite))
		// told is the whole result, and not only its text.
		told := func(ask string, id int64) string {
			t.Helper()
			_, result := a.call(t, linkFigures, fmt.Sprintf(ask, id))
			whole, err := json.Marshal(result, json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}
			return string(whole)
		}
		for i, ask := range slices.Concat(sent, refused) {
			want := told(ask, unknown)
			if text := a.refusal(t, linkFigures, fmt.Sprintf(ask, unknown)); (text == notFound) != (i < len(sent)) {
				t.Errorf("%s, %s: a link that does not exist gives %s", tc.asks.name, ask, text)
			}
			for _, id := range append(slices.Clone(idsOf[tc.other.name]), gone) {
				if got := told(ask, id); got != want {
					t.Errorf("%s, %s for link %d:\n got %s\nwant %s", tc.asks.name, ask, id, got, want)
				}
			}
			// With one's own link the answer is another one, so the link made the difference.
			if own := told(ask, idsOf[tc.asks.name][0]); (own == want) != (i >= len(sent)) {
				t.Errorf("%s, %s for their own link: got %s", tc.asks.name, ask, own)
			}
		}

		// A slug is taken for everyone alike, whoever has or had it.
		for _, slug := range []string{tc.asks.name + "-0", tc.other.name + "-0", tc.other.name + "-1", "gone"} {
			got := a.refusal(t, creating, with(validCalls[creating], "slug", `"`+slug+`"`))
			if want := (failure{kind: slugTaken}).text(true); got != want {
				t.Errorf("%s asks for the slug %s: got %s", tc.asks.name, slug, got)
			}
		}
	}
	p.wantUnchanged(t, before, 0)
}

func TestNoToolChangesALink(t *testing.T) {
	p := newPenny(t)
	admin, user := p.people(t)
	p.addLinks(t, admin)
	p.addLinks(t, user)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	before := p.stored(t)
	schemas := a.schemas(t)

	// What the API or another tool takes, what a link has, and what none of them knows.
	foreign := []string{"password", "fallback_url", "destination", "id", "q", "owner", "user_id", "disabled", "held_at", "deleted_at",
		"password_hash", "has_password", "clicks", "colour", "Password", "URL", "link_id ", "utm.source"}
	for _, schema := range schemas {
		foreign = slices.AppendSeq(foreign, maps.Keys(schema.Properties))
	}
	foreign = append(foreign, slices.Concat(requiredUTM, optionalUTM)...)

	wantRefused := func(tool, arguments, input string) {
		t.Helper()
		want := "Nothing was sent to Penny. " + input + ": this tool has no such input."
		if input == "password" || input == "utm.password" {
			want += " A link password can only be set in Penny's dashboard."
		}
		requests := p.requests.Load()
		if got := a.refusal(t, tool, arguments); got != want {
			t.Errorf("%s %s:\n got %s\nwant %s", tool, arguments, got, want)
		}
		if n := p.requests.Load() - requests; n != 0 {
			t.Errorf("%s %s: %d requests were sent", tool, arguments, n)
		}
	}
	values := []string{`"open sesame"`, `""`, `1`, `null`, `{"password": "open sesame"}`}
	for tool, schema := range schemas {
		for _, input := range foreign {
			if _, ok := schema.Properties[input]; ok {
				continue
			}
			for _, value := range values {
				wantRefused(tool, with(validCalls[tool], input, value), input)
			}
		}
	}
	utm := schemas[creating].Properties["utm"]
	for _, input := range foreign {
		if _, ok := utm.Properties[input]; ok {
			continue
		}
		for _, value := range values {
			arguments := `{` + someURL + `, "utm": ` + with(`{"source": "a", "medium": "b", "campaign": "c"}`, input, value) + `}`
			wantRefused(creating, arguments, "utm."+input)
		}
	}
	p.wantUnchanged(t, before, 0)

	// The calls that work leave the links alone too, those of the same owner as well.
	// The ones that read come first, while there is no new link that they could change.
	created := 0
	cursor := parsed(t, a.answer(t, listing, `{"limit": 1}`))["next_cursor"].(string)
	for _, creates := range []bool{false, true} {
		for _, call := range a.calls(t) {
			if call.creates != creates {
				continue
			}
			for _, arguments := range []string{call.arguments, strings.Replace(everyInput[call.name], "%s", cursor, 1)} {
				a.answer(t, call.name, arguments)
				if creates {
					created++
				}
			}
		}
		p.wantUnchanged(t, before, created)
	}
	for _, slug := range []string{"boss-0", "BOSS-0", "member-0", "every-input"} {
		a.refusal(t, creating, with(validCalls[creating], "slug", `"`+slug+`"`))
	}
	p.wantUnchanged(t, before, created)
}
