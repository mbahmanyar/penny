package mcp

import (
	"encoding/json/jsontext"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tools of all three forms that a tool can have. They have names of their own, so
// that these tests do not depend on the tools that Penny offers.
var (
	adding = tool{
		about:  &sdk.Tool{Name: "add", InputSchema: jsontext.Value(`{"type": "object"}`)},
		inputs: []string{"url", "utm", "title", "tags"},
		method: http.MethodPost, path: "/api/v1/links", names: map[string]string{"url": "destination"}, answer: linkFields,
		check: func(inputs map[string]jsontext.Value) map[string]string {
			if inputs["utm"] == nil {
				return map[string]string{"utm.source": missingUTM, "utm.medium": missingUTM}
			}
			return nil
		},
	}
	searching = tool{
		about:  &sdk.Tool{Name: "search", InputSchema: jsontext.Value(`{"type": "object"}`)},
		inputs: []string{"query", "tag", "limit"},
		method: http.MethodGet, path: "/api/v1/links", names: map[string]string{"query": "q"}, answer: listFields,
	}
	counting = tool{
		about:  &sdk.Tool{Name: "count", InputSchema: jsontext.Value(`{"type": "object"}`)},
		inputs: []string{"link_id", "range"},
		method: http.MethodGet, path: "/api/v1/links/{link_id}/stats", answer: figureFields,
	}
	madeUp = []tool{adding, searching, counting}
)

// noCheck is a tool that creates and has no check of its own.
func noCheck() tool {
	t := adding
	t.check = nil
	return t
}

func TestInputsThatAreCreatedFrom(t *testing.T) {
	for in, want := range map[string]string{
		``:           `{}`,
		`null`:       `{}`,
		` { } `:      `{}`,
		`{"url":""}`: `{"destination":""}`,
		`{"url": "https://example.com/?a=<b>&c", "title": null, "tags": []}`: `{"destination":"https://example.com/?a=<b>&c","tags":[],"title":null}`,
		// Not of the right kind, or not as a program would write it. That is for the API to judge.
		`{"title": 1.50e2, "tags": {"a": [true, null]}, "url": 12345678901234567890}`: `{"destination":12345678901234567890,"tags":{"a":[true,null]},"title":1.50e2}`,
		`{"title": "\u0041\/é\n"}`:                    `{"title":"\u0041\/é\n"}`,
		`{"utm": {"source": " a ", "password": "x"}}`: `{"utm":{"source":" a ","password":"x"}}`,
	} {
		r, f := noCheck().request([]byte(in))
		if f != nil {
			t.Errorf("%s: refused: %+v", in, *f)
			continue
		}
		if string(r.body) != want || r.method != http.MethodPost || r.path != "/api/v1/links" || r.query != nil || r.ofLink ||
			!slices.Equal(r.answer, linkFields) {
			t.Errorf("%s:\n got %+v with the body %s\nwant %s", in, r, r.body, want)
		}
	}
}

func TestInputsThatAreReadWith(t *testing.T) {
	for _, tc := range []struct {
		tool
		in   string
		path string
		want url.Values
	}{
		{searching, ``, "/api/v1/links", url.Values{}},
		{searching, `null`, "/api/v1/links", url.Values{}},
		{searching, `{"query": null, "tag": null, "limit": null}`, "/api/v1/links", url.Values{}},
		{searching, `{"query": "", "tag": "a&b=\"ü\" \u0041", "limit": 5}`, "/api/v1/links",
			url.Values{"q": {""}, "tag": {`a&b="ü" A`}, "limit": {"5"}}},
		{searching, `{"query": 2027, "limit": "5"}`, "/api/v1/links", url.Values{"q": {"2027"}, "limit": {"5"}}},
		{searching, `{"limit": -1.50}`, "/api/v1/links", url.Values{"limit": {"-1.50"}}},
		{counting, `{"link_id": 7}`, "/api/v1/links/7/stats", url.Values{}},
		{counting, `{"link_id": 9223372036854775807, "range": "7d"}`, "/api/v1/links/9223372036854775807/stats", url.Values{"range": {"7d"}}},
	} {
		r, f := tc.request([]byte(tc.in))
		if f != nil {
			t.Errorf("%s: refused: %+v", tc.in, *f)
			continue
		}
		if r.method != http.MethodGet || r.path != tc.path || r.query.Encode() != tc.want.Encode() || r.body != nil ||
			r.ofLink != (tc.about == counting.about) || !slices.Equal(r.answer, tc.answer) {
			t.Errorf("%s: got %+v, want %s with %v", tc.in, r, tc.path, tc.want)
		}
	}
}

func TestRefusedInputs(t *testing.T) {
	server := newFake(t, answering(http.StatusOK, aList))
	c := clientFor(t, server.URL)
	noObject := map[string]string{"arguments": badArguments}
	noID := map[string]string{"link_id": badLinkID}
	for _, tc := range []struct {
		tool
		in   string
		want map[string]string
	}{
		{noCheck(), `[]`, noObject},
		{noCheck(), `"url"`, noObject},
		{noCheck(), `0`, noObject},
		{noCheck(), `false`, noObject},
		{noCheck(), `{"url": "a", "url": "b"}`, noObject},
		{noCheck(), `{"url": "a", "\u0075rl": "a"}`, noObject},
		{noCheck(), `{"utm": {"source": "a", "source": "b"}}`, noObject},
		{noCheck(), `{"title": "\ud800"}`, noObject},
		{noCheck(), `{"url": "a"} {}`, noObject},
		{noCheck(), `{"url":`, noObject},
		{noCheck(), `{"url": "https://example.com", "password": "x", "colour": null, "destination": "x", "URL": "x", "link_id": 1}`, map[string]string{
			"password": unknownInput("password"), "colour": unknownInput("colour"), "destination": unknownInput("destination"),
			"URL": unknownInput("URL"), "link_id": unknownInput("link_id")}},
		{adding, `{"password": "x"}`, map[string]string{
			"password": unknownInput("password"), "utm.source": missingUTM, "utm.medium": missingUTM}},
		{searching, `{"q": "x", "query": {}, "tag": ["x"], "limit": true}`, map[string]string{
			"q": unknownInput("q"), "query": "send a text.", "tag": "send a text.", "limit": "send a whole number."}},
		{searching, `{"query": true, "tag": false, "limit": []}`, map[string]string{
			"query": "send a text.", "tag": "send a text.", "limit": "send a whole number."}},
		{counting, ``, noID},
		{counting, `{}`, noID},
		{counting, `{"link_id": null}`, noID},
		{counting, `{"link_id": 0}`, noID},
		{counting, `{"link_id": -0}`, noID},
		{counting, `{"link_id": -1}`, noID},
		{counting, `{"link_id": 1.5}`, noID},
		{counting, `{"link_id": 1e3}`, noID},
		{counting, `{"link_id": "5"}`, noID},
		{counting, `{"link_id": "5/../6"}`, noID},
		{counting, `{"link_id": [5]}`, noID},
		{counting, `{"link_id": true}`, noID},
		{counting, `{"link_id": 9223372036854775808}`, noID},
		{counting, `{"range": 7.5, "from": "x"}`, map[string]string{"link_id": badLinkID, "from": unknownInput("from")}},
	} {
		_, f := tc.request([]byte(tc.in))
		if f == nil || f.kind != inputRefused || !maps.Equal(f.fields, tc.want) {
			t.Errorf("%s: got %+v, want %v", tc.in, f, tc.want)
			continue
		}
		result := tc.call(t.Context(), c, []byte(tc.in))
		if text := resultText(t, result); !result.IsError || text != f.text(true) || result.StructuredContent != nil {
			t.Errorf("%s: the result is %+v with the text %q", tc.in, result, text)
		}
	}
	if n := server.requests.Load(); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

// resultText is the only content of a result.
func resultText(t *testing.T, result *sdk.CallToolResult) string {
	t.Helper()
	if len(result.Content) != 1 {
		t.Fatalf("the result has %d parts", len(result.Content))
	}
	content, ok := result.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("the result has a %T", result.Content[0])
	}
	return content.Text
}

func TestErrorsNameTheInputsOfTheTool(t *testing.T) {
	const wrong = `{"error": {"code": "invalid_fields", "message": "internal words", "fields": {` +
		`"destination": "Enter a destination.", "q": "Use fewer characters.", "utm.source": "Use at most 200 characters."}}}`
	c := clientFor(t, newFake(t, answering(http.StatusUnprocessableEntity, wrong)).URL)
	for _, tc := range []struct {
		tool
		want string
	}{
		{noCheck(), "Nothing was saved. Correct these inputs:\n" +
			"q: Use fewer characters.\nurl: Enter a destination.\nutm.source: Use at most 200 characters."},
		{searching, "Correct these inputs:\n" +
			"destination: Enter a destination.\nquery: Use fewer characters.\nutm.source: Use at most 200 characters."},
	} {
		result := tc.call(t.Context(), c, nil)
		if got := resultText(t, result); !result.IsError || got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.about.Name, got, tc.want)
		}
	}
}

func TestWhatACallSends(t *testing.T) {
	server := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		if got := strings.Join([]string{r.Method, r.RequestURI, string(sent)}, " "); got !=
			`POST /api/v1/links {"destination":"https://example.com","utm":{"source":"a"}}` {
			t.Errorf("got %s", got)
		}
		answering(http.StatusCreated, aLink)(w, r)
	})
	result := adding.call(t.Context(), clientFor(t, server.URL), []byte(`{"utm": {"source": "a"}, "url": "https://example.com"}`))
	if got := resultText(t, result); result.IsError || got != aLink {
		t.Errorf("got %+v with the text %s", result, got)
	}
	if n := server.requests.Load(); n != 1 {
		t.Errorf("%d requests", n)
	}
}
