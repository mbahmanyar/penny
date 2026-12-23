package mcp

import (
	"encoding/json/v2"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"penny/internal/destination/examples"
	"penny/internal/users"
)

const (
	creating = "create_utm_link"
	someUTM  = `"utm": {"source": "instagram", "medium": "social", "campaign": "summer-sale-2027"}`
	someURL  = `"url": "https://www.example.com/sale?size=m#new"`
)

func TestCreateALink(t *testing.T) {
	p := newPenny(t)
	member := p.addUser(t, "member@example.com")
	key := p.newKey(t, member, users.ScopeReadWrite)
	a := p.connect(t, key)

	text := a.answer(t, creating, `{`+someURL+`, `+someUTM+`}`)
	link := parsed(t, text)
	id, slug, created := link["id"], link["slug"], link["created_at"]
	if want := map[string]any{
		"id": id, "short_url": p.URL + "/" + slug.(string), "slug": slug, "destination": "https://www.example.com/sale?size=m#new",
		"title": "", "tags": []any{},
		"utm":    map[string]any{"source": "instagram", "medium": "social", "campaign": "summer-sale-2027", "term": "", "content": ""},
		"status": "active", "expires_at": nil, "fallback_url": "", "has_password": false, "clicks": 0.0, "created_at": created,
		"disabled_by_admin": nil,
	}; !reflect.DeepEqual(link, want) {
		t.Errorf(" got %v\nwant %v", link, want)
	}
	if owner := p.number(t, "SELECT user_id FROM links WHERE id = $1", int64(id.(float64))); owner != member.ID {
		t.Errorf("the link belongs to user %d, want %d", owner, member.ID)
	}

	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link["short_url"].(string), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Client().Transport.RoundTrip(r) // this follows no redirect
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	const want = "https://www.example.com/sale?size=m&utm_source=instagram&utm_medium=social&utm_campaign=summer-sale-2027#new"
	if got := res.Header.Get("Location"); res.StatusCode != http.StatusFound || got != want {
		t.Errorf("the short address leads to %q with status %d, want %q", got, res.StatusCode, want)
	}

	a.refusal(t, creating, `{}`)
	a.refusal(t, creating, `{`+someUTM+`}`)
	if output := a.end(t); !strings.Contains(output, slug.(string)) {
		t.Errorf("the output is not that of the session: %s", output)
	}
}

func TestEveryInputIsSaved(t *testing.T) {
	p := newPenny(t)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	link := parsed(t, a.answer(t, creating, `{`+someURL+`, "slug": "Summer_1", "title": "Sommer: \"günstig\" \u2600", "tags": ["Shop", "summer sale"],
		"expires_at": "2099-06-30T23:30:45+02:00",
		"utm": {"source": "google", "medium": "cpc", "campaign": "summer", "term": "red shoes", "content": "Größe M"}}`))
	for name, want := range map[string]any{
		"slug": "summer_1", "short_url": p.URL + "/summer_1", "title": "Sommer: \"günstig\" ☀", "tags": []any{"shop", "summer sale"},
		"expires_at": "2099-06-30T21:30:00Z",
		"utm":        map[string]any{"source": "google", "medium": "cpc", "campaign": "summer", "term": "red shoes", "content": "Größe M"},
	} {
		if !reflect.DeepEqual(link[name], want) {
			t.Errorf("%s is %v, want %v", name, link[name], want)
		}
	}
}

func TestCreatingIsRefusedBeforeSending(t *testing.T) {
	p := newPenny(t)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	const (
		required = "required. Work it out from what the person said, or ask."
		noInput  = "this tool has no such input."
	)
	without := func(problems map[string]string) map[string]string { // utm, or anything in it
		all := map[string]string{"utm": "send an object with source, medium and campaign.",
			"utm.source": required, "utm.medium": required, "utm.campaign": required}
		maps.Copy(all, problems)
		return all
	}
	for arguments, want := range map[string]map[string]string{
		`null`:                                    without(nil),
		`{}`:                                      without(nil),
		`{` + someURL + `}`:                       without(nil),
		`{` + someURL + `, "utm": null}`:          without(nil),
		`{` + someURL + `, "utm": "source=a"}`:    without(nil),
		`{` + someURL + `, "utm": "{\"a\": 1}"}`:  without(nil),
		`{` + someURL + `, "utm": 5}`:             without(nil),
		`{` + someURL + `, "utm": true}`:          without(nil),
		`{` + someURL + `, "utm": ["a","b","c"]}`: without(nil),
		`{` + someURL + `, "source": "a", "medium": "b", "campaign": "c"}`: without(map[string]string{
			"source": noInput, "medium": noInput, "campaign": noInput}),

		`{` + someURL + `, "utm": {}}`: {"utm.source": required, "utm.medium": required, "utm.campaign": required},
		`{` + someURL + `, "utm": {"source": null, "medium": "", "campaign": " \t\n\u00a0\u3000"}}`: {
			"utm.source": required, "utm.medium": required, "utm.campaign": required},
		`{` + someURL + `, "utm": {"source": "a", "medium": "b", "term": "x"}}`:         {"utm.campaign": required},
		`{` + someURL + `, "utm": {"\u0073ource": "a", "medium": "b", "campaign": ""}}`: {"utm.campaign": required},
		`{` + someURL + `, "utm": {"Source": "a", "medium": "b", "campaign": "c"}}`:     {"utm.source": required, "utm.Source": noInput},

		`{` + someURL + `, ` + someUTM + `, "password": "open sesame", "fallback_url": "https://example.com", "status": "disabled", "destination": "x"}`: {
			"password": noInput + " A link password can only be set in Penny's dashboard.", "fallback_url": noInput,
			"status": noInput, "destination": noInput},
		`{` + someURL + `, "utm": {"source": "a", "medium": "b", "campaign": "c", "password": "x", "id": null, "": 1}}`: {
			"utm.password": noInput + " A link password can only be set in Penny's dashboard.", "utm.id": noInput, "utm.": noInput},
		// Everything in one answer, but what Penny would find comes later.
		`{"url": "nonsense", "colour": 1, "utm": {"source": 5, "medium": " ", "shape": {}}, "tags": "a,b"}`: {
			"colour": noInput, "utm.shape": noInput, "utm.medium": required, "utm.campaign": required},

		// The API and the connector could disagree on which of the two counts.
		`{` + someURL + `, "utm": {"source": "a", "source": "", "medium": "b", "campaign": "c"}}`:      {"arguments": badArguments},
		`{` + someURL + `, "utm": {"source": "a", "\u0073ource": "", "medium": "b", "campaign": "c"}}`: {"arguments": badArguments},
		`{` + someURL + `, ` + someUTM + `, "utm": {}}`:                                                {"arguments": badArguments},
	} {
		before := p.requests.Load()
		text := a.refusal(t, creating, arguments)
		if want := (failure{kind: inputRefused, fields: want}).text(true); text != want {
			t.Errorf("%s:\n got %s\nwant %s", arguments, text, want)
		}
		if sent := p.requests.Load() - before; sent != 0 {
			t.Errorf("%s: %d requests were sent", arguments, sent)
		}
	}
	if n := p.number(t, "SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestCreatingIsRefusedByPenny(t *testing.T) {
	p := newPenny(t)
	a := p.connect(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	a.answer(t, creating, `{`+someURL+`, `+someUTM+`, "slug": "sale"}`)
	const wrong = "Nothing was saved. Correct these inputs:\n"
	for _, tc := range []struct{ arguments, want string }{
		{`{` + someURL + `, ` + someUTM + `, "slug": "SALE"}`,
			"This slug is or was in use, so no link was created. Choose another one, or leave it out for a random one."},
		{`{` + someUTM + `}`, wrong + "url: Enter the address that the link should lead to."},
		{`{"url": "example", "slug": "a!", "title": 5, "tags": "a,b", "expires_at": "2099-06-30",
			"utm": {"source": "` + strings.Repeat("a", 201) + `", "medium": 1, "campaign": "c"}}`, wrong +
			"expires_at: Send a time with its offset from UTC, like 2030-12-31T18:00:00Z.\n" +
			"slug: Use 3 to 50 characters.\n" +
			"tags: Send a list of texts.\n" +
			"title: Send a text.\n" +
			"url: Enter a complete address that starts with https:// or http://.\n" +
			"utm.medium: Send a text.\n" +
			"utm.source: Use at most 200 characters."},
		{`{` + someURL + `, "utm": {"\u0073ource": "a", "medium": "b", "campaign": 2027}}`, wrong + "utm.campaign: Send a text."},
		{`{` + someURL + `, ` + someUTM + `, "expires_at": "2099-06-30T18:00:00"}`,
			wrong + "expires_at: Send a time with its offset from UTC, like 2030-12-31T18:00:00Z."},
		{`{` + someURL + `, ` + someUTM + `, "expires_at": "2020-06-30T18:00:00Z"}`, wrong + "expires_at: Choose a time in the future."},
		{`{` + someURL + `, ` + someUTM + `, "tags": ["summer,sale"]}`, wrong + "tags: Do not use a comma within a tag."},
		{`{` + someURL + `, ` + someUTM + `, "slug": "login"}`, wrong + "slug: This word is reserved. Choose another one."},
		{`{"url": "` + p.URL + `/sale", ` + someUTM + `}`, wrong + "url: A link cannot lead back to Penny itself."},
		{`{` + someURL + `, ` + someUTM + `, "title": "` + strings.Repeat("a", 65<<10) + `"}`,
			"Penny could not read this request, so nothing was saved. Shorten the texts and try again."},
		{`{` + someURL + `, ` + someUTM + `, "title": "` + strings.Repeat("a", 1<<20) + `"}`,
			"Penny could not read this request, so nothing was saved. Shorten the texts and try again."},
	} {
		if got := a.refusal(t, creating, tc.arguments); got != tc.want {
			t.Errorf("%.300s:\n got %s\nwant %s", tc.arguments, got, tc.want)
		}
	}
	if n := p.number(t, "SELECT count(*) FROM links"); n != 1 {
		t.Errorf("there are %d links, want only the first", n)
	}
}

// The tool and the API must judge the same values alike, and save the same link.
func TestCreatingFollowsTheRulesOfTheAPI(t *testing.T) {
	p := newPenny(t)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	a := p.connect(t, key)

	var cases []string // the inputs
	add := func(url, utm string, others ...string) {
		all := []string{`"url": ` + url, `"utm": {` + utm + `}`}
		cases = append(cases, `{`+strings.Join(append(all, others...), ", ")+`}`)
	}
	quoted := func(text string) string {
		q, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return string(q)
	}
	const (
		address = `"https://www.example.com/sale"`
		labels  = `"source": "instagram", "medium": "social", "campaign": "sale"`
	)
	for _, example := range examples.All {
		add(quoted(example.Address), labels)
	}
	path := func(length int) string {
		const start = "https://www.example.com/"
		return start + strings.Repeat("ü", length-len(start))
	}
	for _, url := range []string{
		`null`, `""`, `" "`, `7`, `["https://www.example.com"]`, `"www.example.com"`, `"ftp://example.com"`, `"https://"`, `"HTTPS://EXAMPLE.COM"`,
		`" https://www.example.com "`, `"https:\/\/www.example.com\/\u0061"`, `"https://www.example.com/\n"`, `"https://exa mple.com"`,
		quoted(p.URL), quoted(p.URL + "/login"), quoted(path(2048)), quoted(path(2049)),
	} {
		add(url, labels)
	}
	for _, utm := range []string{
		`"source": 5, "medium": "b", "campaign": "c"`, `"source": ["a"], "medium": {}, "campaign": true`,
		`"source": " Insta gram ", "medium": "B&b=c", "campaign": "بهار"`, `"source": "a\u0000", "medium": "b\nc", "campaign": "c"`,
		labels + `, "term": null, "content": ""`, labels + `, "term": " ", "content": " a "`, labels + `, "term": 1.50, "content": []`,
		labels + `, "term": ` + quoted(strings.Repeat("ü", 200)), labels + `, "term": ` + quoted(strings.Repeat("ü", 201)),
	} {
		add(address, utm)
	}
	aTag, tenTags := `"`+strings.Repeat("ü", 50)+`"`, `"1","2","3","4","5","6","7","8","9","10"`
	for name, values := range map[string][]string{
		"slug": {`null`, `""`, `" "`, `"Sum_mer-1"`, `" sale "`, `"ab"`, `"abc"`, quoted(strings.Repeat("a", 50)), quoted(strings.Repeat("a", 51)),
			`"a b"`, `"größe"`, `"admin"`, `"API"`, `5`, `["sale"]`},
		"title": {`null`, `""`, `" a  b "`, `"<b>\"x\"</b> \ud83c\udf1e"`, `"a\tb"`, `5`, `false`, `{}`,
			quoted(strings.Repeat("ü", 200)), quoted(strings.Repeat("ü", 201))},
		"tags": {`null`, `[]`, `[""]`, `[" "]`, `["Shop", " shop ", "SHOP"]`, `["ÜBER"]`, `["a,b"]`, `[",", ""]`, `"shop"`, `{"0": "shop"}`, `[null]`,
			`["a", 5]`, `[["a"]]`, `["a\nb"]`, `[` + aTag + `]`, `[` + aTag[:len(aTag)-1] + `ü"]`, `[` + tenTags + `]`, `[` + tenTags + `,"11"]`,
			`[` + tenTags + `,"10"," "]`},
		"expires_at": {`null`, `""`, `" "`, `"2099-06-30T18:00:00Z"`, `"2099-06-30T18:00:59.999+03:30"`, `"2099-06-30T18:00:00-12:00"`,
			`"2099-06-30t18:00:00z"`, `"2099-06-30 18:00:00Z"`, `"2099-06-30T18:00Z"`, `"2099-06-30T18:00:00"`, `"2099-06-30"`, `"2099-02-30T18:00:00Z"`,
			`"tomorrow"`, `4086000000`, `"2020-01-01T00:00:00Z"`, `"9999-12-31T23:59:00Z"`, `"9999-12-31T23:59:00-01:00"`, `"10000-01-01T00:00:00Z"`},
	} {
		for _, value := range values {
			add(address, labels, `"`+name+`": `+value)
		}
	}
	add(`""`, labels, `"slug": "a"`, `"title": 5`, `"tags": ["a,b"]`, `"expires_at": "2020-01-01T00:00:00Z"`)
	add(address, labels, `"slug": "sale"`, `"title": "Sale"`, `"tags": ["a", "b"]`, `"expires_at": "2099-01-01T00:00:00Z"`)
	cases = append(cases, `{"utm": {`+labels+`}}`)

	// Each link is removed again, so that both can have the same slug.
	saved := func(inputs, text string) map[string]any {
		link := parsed(t, text)
		if n := p.number(t, "WITH gone AS (DELETE FROM links RETURNING id) SELECT count(*) FROM gone"); n != 1 {
			t.Fatalf("%s: %d links were saved", inputs, n)
		}
		if created, err := time.Parse(time.RFC3339, link["created_at"].(string)); err != nil || time.Since(created) > time.Minute {
			t.Errorf("%s: created at %v", inputs, link["created_at"])
		}
		delete(link, "id")
		delete(link, "created_at")
		if len(link["slug"].(string)) == 7 { // a random one, because no case has one of this length
			delete(link, "slug")
			delete(link, "short_url")
		}
		return link
	}
	accepted := 0
	for _, inputs := range cases {
		text, result := a.call(t, creating, inputs)
		var byTool map[string]any
		if !result.IsError {
			byTool = saved(inputs, text)
		}
		status, answer := p.api(t, http.MethodPost, "/api/v1/links", key, strings.Replace(inputs, `"url"`, `"destination"`, 1))
		switch status {
		case http.StatusCreated:
			accepted++
			if byAPI := saved(inputs, answer); result.IsError {
				t.Errorf("%s: only the tool refuses it: %s", inputs, text)
			} else if !reflect.DeepEqual(byTool, byAPI) {
				t.Errorf("%s:\nthe tool saves %v\n and the API %v", inputs, byTool, byAPI)
			}
		case http.StatusUnprocessableEntity:
			var refused struct {
				Error struct {
					Fields map[string]string `json:"fields"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(answer), &refused); err != nil {
				t.Fatal(err)
			}
			problems := refused.Error.Fields
			if problem, ok := problems["destination"]; ok {
				delete(problems, "destination")
				problems["url"] = problem
			}
			if want := (failure{kind: inputsWrong, fields: problems}).text(true); !result.IsError || text != want {
				t.Errorf("%s:\n the tool says %s\nand the API %s", inputs, text, want)
			}
		default:
			t.Errorf("%s: the API answers with status %d: %s", inputs, status, answer)
		}
	}
	if refused := len(cases) - accepted; accepted < 50 || refused < 50 {
		t.Errorf("%d were accepted and %d refused, so the table does not say much", accepted, refused)
	}
}
