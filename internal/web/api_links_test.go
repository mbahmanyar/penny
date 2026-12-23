package web

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/links"
	"penny/internal/users"
)

// apiLink is what contracts/api.md promises about a link.
type apiLink struct {
	ID          int64             `json:"id"`
	ShortURL    string            `json:"short_url"`
	Slug        string            `json:"slug"`
	Destination string            `json:"destination"`
	Title       string            `json:"title"`
	Tags        []string          `json:"tags"`
	UTM         map[string]string `json:"utm"`
	Status      string            `json:"status"`
	ExpiresAt   *string           `json:"expires_at"`
	FallbackURL string            `json:"fallback_url"`
	HasPassword bool              `json:"has_password"`
	Clicks      int64             `json:"clicks"`
	CreatedAt   string            `json:"created_at"`
	Disabled    *struct {
		At     string `json:"at"`
		Reason string `json:"reason"`
	} `json:"disabled_by_admin"`
}

var linkFields = []string{"id", "short_url", "slug", "destination", "title", "tags", "utm", "status", "expires_at",
	"fallback_url", "has_password", "clicks", "created_at", "disabled_by_admin"}

// createdLink checks a 201 and returns the link, and the text of the answer.
func createdLink(t *testing.T, what string, res *http.Response) (apiLink, string) {
	t.Helper()
	var link apiLink
	text := readJSON(t, what, res, 201, &link)
	for _, name := range linkFields {
		if !strings.Contains(text, `"`+name+`":`) {
			t.Errorf("%s: the answer lacks %s: %s", what, name, text)
		}
	}
	return link, text
}

// newAPISite starts Penny with a user who is not an admin, and that user's key.
func newAPISite(t *testing.T) (s *site, member *http.Cookie, key string) {
	t.Helper()
	s, admin := newReadySite(t, testBase)
	member = s.addUser(admin, "member@example.com", "user")
	return s, member, s.newKey(member, keyValues("Script", "read-write", ""))
}

const linksPath = "/api/v1/links"

func TestCreateLinkThroughTheAPI(t *testing.T) {
	s, member, key := newAPISite(t)
	link, text := createdLink(t, "every field", s.api(http.MethodPost, linksPath, key, `{
		"destination": " https://www.example.com/sale?a=1&b=2 ", "slug": "Summer", "title": "Summer <sale>",
		"tags": ["Summer", "newsletter", "summer"],
		"utm": {"source": "newsletter", "medium": "email", "campaign": "c", "term": "t", "content": "n"},
		"expires_at": "2099-08-31T23:59:58+02:00", "fallback_url": "https://www.example.com/later", "password": "open sesame"}`))
	created, err := time.Parse(time.RFC3339, link.CreatedAt)
	if err != nil || !strings.HasSuffix(link.CreatedAt, "Z") || time.Since(created).Abs() > time.Minute {
		t.Errorf("created_at is %q", link.CreatedAt)
	}
	if link.ExpiresAt == nil || *link.ExpiresAt != "2099-08-31T21:59:00Z" {
		t.Errorf("expires_at: %s", text)
	}
	if link.ID == 0 || link.ShortURL != testBase+"/summer" || link.Slug != "summer" ||
		link.Destination != "https://www.example.com/sale?a=1&b=2" || link.Title != "Summer <sale>" ||
		!slices.Equal(link.Tags, []string{"summer", "newsletter"}) || link.Status != "active" ||
		link.FallbackURL != "https://www.example.com/later" || !link.HasPassword || link.Clicks != 0 || link.Disabled != nil ||
		!maps.Equal(link.UTM, map[string]string{"source": "newsletter", "medium": "email", "campaign": "c", "term": "t", "content": "n"}) {
		t.Errorf("link: %s", text)
	}
	for _, private := range []string{"open sesame", "argon2", "hash", "member@example.com"} {
		if strings.Contains(text, private) {
			t.Errorf("the answer contains %q", private)
		}
	}
	if !strings.Contains(text, "sale?a=1&b=2") {
		t.Errorf("the destination is hard to read: %s", text)
	}
	if n := s.count(`SELECT count(*) FROM links l JOIN users u ON u.id = l.user_id
		WHERE u.email = 'member@example.com' AND l.slug = 'summer'`); n != 1 {
		t.Error("the link does not belong to the key's owner")
	}
	wantOnPage(t, "dashboard", body(t, s.get("/app", member)), "Summer &lt;sale&gt;")
	wantStatus(t, "the link asks for its password", s.visit(http.MethodGet, "links.example.com", "/summer"), 200)

	link, text = createdLink(t, "a destination alone", s.api(http.MethodPost, linksPath, key, oneLink))
	for _, want := range []string{`"expires_at":null`, `"disabled_by_admin":null`, `"tags":[]`, `"has_password":false`} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
	if len(link.UTM) != 5 || link.UTM["source"] != "" || link.Title != "" || link.FallbackURL != "" {
		t.Errorf("link: %s", text)
	}
	res := s.visit(http.MethodGet, "links.example.com", strings.TrimPrefix(link.ShortURL, testBase))
	wantStatus(t, "the short address", res, 302)
	if to := res.Header.Get("Location"); to != "https://www.example.com/sale" {
		t.Errorf("leads to %q", to)
	}
}

func TestEmptyFieldsOfANewLink(t *testing.T) {
	s, _, key := newAPISite(t)
	seen := map[string]bool{}
	for _, sent := range []string{
		oneLink,
		`{"destination": "https://www.example.com/", "slug": null, "title": null, "tags": null, "utm": null, "expires_at": null,
			"fallback_url": null, "password": null}`,
		`{"destination": "https://www.example.com/", "slug": "", "title": "", "tags": [], "utm": {}, "expires_at": "", "fallback_url": ""}`,
		`{"destination": "https://www.example.com/", "utm": {"source": null, "medium": "", "campaign": null, "term": null, "content": null}}`,
	} {
		link, text := createdLink(t, sent, s.api(http.MethodPost, linksPath, key, sent))
		if len(link.Slug) != 7 || seen[link.Slug] {
			t.Errorf("slug %q is not a new random one", link.Slug)
		}
		seen[link.Slug] = true
		if link.Title != "" || len(link.Tags) != 0 || strings.Join(slices.Collect(maps.Values(link.UTM)), "") != "" ||
			link.ExpiresAt != nil || link.FallbackURL != "" || link.HasPassword {
			t.Errorf("%s gives %s", sent, text)
		}
	}
}

func TestTakenSlugThroughTheAPI(t *testing.T) {
	s, _, key := newAPISite(t)
	const taken = `{"destination": "https://www.example.com/", "slug": "Summer"}`
	createdLink(t, "first", s.api(http.MethodPost, linksPath, key, taken))
	wantAPIError(t, "again", s.api(http.MethodPost, linksPath, key, taken), 409, "slug_taken")
	s.exec("UPDATE links SET deleted_at = now()")
	wantAPIError(t, "after deleting", s.api(http.MethodPost, linksPath, key, taken), 409, "slug_taken")

	for _, sent := range []string{
		`{"destination": "nope", "slug": "summer"}`, `{"slug": "summer"}`, `{"destination": 5, "slug": "summer"}`,
	} {
		fields := wantAPIError(t, "with a wrong field", s.api(http.MethodPost, linksPath, key, sent), 422, "invalid_fields")
		if names := slices.Collect(maps.Keys(fields)); !slices.Equal(names, []string{"destination"}) {
			t.Errorf("%s: %v", sent, fields)
		}
	}
}

func TestWrongFieldsThroughTheAPI(t *testing.T) {
	s, _, key := newAPISite(t)
	long := strings.Repeat("a", 201)
	const to = `"destination": "https://www.example.com/", `
	for sent, want := range map[string][]string{
		`{}`:                    {"destination"},
		`{"destination": null}`: {"destination"},
		`{"destination": ""}`:   {"destination"},
		`{"destination": "https://links.example.com/x"}`: {"destination"},

		// Everything that is wrong is named at once, whoever finds it.
		`{"destination": "nope", "slug": "a b", "title": "` + long + `", "tags": ["a,b"], "utm": {"source": "` + long + `",
			"medium": "` + long + `", "campaign": "` + long + `", "term": 1, "content": "` + long + `", "color": ""},
			"expires_at": "2001-01-01T00:00:00Z", "fallback_url": "nope", "password": "abc", "status": "active", "nope": {}}`: {
			"destination", "expires_at", "fallback_url", "nope", "password", "slug", "status", "tags", "title",
			"utm.campaign", "utm.color", "utm.content", "utm.medium", "utm.source", "utm.term"},

		`{` + to + `"status": null, "id": 1, "clicks": 5, "created_at": "2026-01-01T00:00:00Z", "owner": 1, "short_url": ""}`: {
			"clicks", "created_at", "id", "owner", "short_url", "status"},
		`{` + to + `"Title": "a", "utm_source": "a", "utm.medium": "a", "": 1}`: {"", "Title", "utm.medium", "utm_source"},
		`{"destination": ["a"], "slug": 5, "title": true, "tags": "a", "utm": "a", "expires_at": 5, "fallback_url": {}, "password": 5}`: {
			"destination", "expires_at", "fallback_url", "password", "slug", "tags", "title", "utm"},
		`{` + to + `"tags": ["a", 5]}`:                          {"tags"},
		`{` + to + `"tags": ["a", null]}`:                       {"tags"},
		`{` + to + `"utm": ["a"]}`:                              {"utm"},
		`{` + to + `"password": ""}`:                            {"password"},
		`{` + to + `"expires_at": "2099-01-01T12:00:00"}`:       {"expires_at"},
		`{` + to + `"expires_at": "2099-01-01"}`:                {"expires_at"},
		`{` + to + `"expires_at": "2099-02-30T12:00:00Z"}`:      {"expires_at"},
		`{` + to + `"expires_at": "tomorrow"}`:                  {"expires_at"},
		`{` + to + `"expires_at": "9999-12-31T23:59:00-05:00"}`: {"expires_at"},
	} {
		fields := wantAPIError(t, sent, s.api(http.MethodPost, linksPath, key, sent), 422, "invalid_fields")
		if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, want) {
			t.Errorf("%s:\nnames %q\nwant  %q", sent, names, want)
		}
		for name, message := range fields {
			if message == "" || strings.Contains(message, "json") || strings.Contains(message, "Go ") {
				t.Errorf("%s: the message for %s is %q", sent, name, message)
			}
		}
	}

	fields := wantAPIError(t, "messages", s.api(http.MethodPost, linksPath, key, `{"destination": 5, "title": "`+long+`"}`),
		422, "invalid_fields")
	if fields["title"] != "Use at most 200 characters." || fields["destination"] == "Enter the address that the link should lead to." {
		t.Errorf("messages: %v", fields)
	}
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestBodiesThatAreNotOneObject(t *testing.T) {
	s, _, key := newAPISite(t)
	for _, sent := range []string{
		"", " ", "nonsense", "destination=https%3A%2F%2Fwww.example.com", "null", "5", `"text"`, "[]", "[" + oneLink + "]",
		oneLink + " x", oneLink + oneLink, oneLink[:len(oneLink)-1], `{"destination": "https://www.example.com/",}`,
		`{"title": "a", "title": "b"}`, "{\"title\": \"\xff\"}", `{"utm": {"source": "a", "source": "b"}}`,
	} {
		wantAPIError(t, fmt.Sprintf("%q", sent), s.api(http.MethodPost, linksPath, key, sent), 400, "invalid_request")
	}
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestQueryOfANewLink(t *testing.T) {
	s, _, key := newAPISite(t)
	for query, want := range map[string][]string{
		"nope=1": {"nope"}, "slug=summer": {"slug"}, "a=1&a=2&b": {"a", "b"}, "utm_source=x": {"utm_source"},
	} {
		fields := wantAPIError(t, query, s.api(http.MethodPost, linksPath+"?"+query, key, oneLink), 422, "invalid_fields")
		if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, want) {
			t.Errorf("%s: %v", query, fields)
		}
	}
	fields := wantAPIError(t, "query and body", s.api(http.MethodPost, linksPath+"?nope=1", key, `{"title": 5}`), 422, "invalid_fields")
	if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, []string{"destination", "nope", "title"}) {
		t.Errorf("query and body: %v", fields)
	}
	for _, query := range []string{"a=%zz", "a;b", "%ff=1", "a=%ff"} {
		r := s.apiRequest(http.MethodPost, linksPath, key, oneLink)
		r.URL.RawQuery = query
		wantAPIError(t, query, s.do(r), 400, "invalid_request")
	}
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
	wantStatus(t, "an empty query", s.api(http.MethodPost, linksPath+"?", key, oneLink), 201)
}

// Creating a link takes no parameters, so the known ones are tested here.
func TestKnownParameters(t *testing.T) {
	s := newSite(t, testBase)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/links?q=a%20b&tag=x&tag=y&nope=1", nil)
	query, problems, ok := s.readQuery(c, "q", "tag", "status")
	if want := (users.FieldErrors{"tag": repeatedParam, "nope": unknownParam}); !ok || !maps.Equal(problems, want) {
		t.Errorf("problems: %v, %v", problems, ok)
	}
	if query.Get("q") != "a b" || query.Has("status") {
		t.Errorf("query: %v", query)
	}
}

func TestAPILogsHoldNothingPrivate(t *testing.T) {
	s, _, key := newAPISite(t)
	s.logs.Reset()
	const link = `{"destination": "https://www.example.com/secret-path", "slug": "secret-slug", "title": "secret-title", "password": "secret-word"}`
	for _, sent := range []string{
		link, link, link + "secret", `{"slug": "secret`, `{"secret-field": 1}`, `{"expires_at": "secret-time", "slug": "secret!"}`,
		`{"tags": "secret", "utm": {"secret": 1}}`, strings.Repeat("secret", maxBody),
	} {
		s.api(http.MethodPost, linksPath, key, sent)
		s.api(http.MethodPost, linksPath+"?secret="+url.QueryEscape(key), key, sent)
		s.api(http.MethodPost, linksPath, unknownKey, sent)
		s.api(http.MethodPost, linksPath+"/secret", key, sent)
	}
	logs := s.logs.String()
	for _, private := range []string{"secret", key[len("penny_"):], unknownKey[len("penny_"):], visitor} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
	if !strings.Contains(logs, `"route":"/api/v1/links","status":201`) || !strings.Contains(logs, `"status":409`) {
		t.Errorf("the log lacks the requests: %s", logs)
	}
}

func TestHeldLinkInTheAPI(t *testing.T) {
	s := newSite(t, testBase)
	at := time.Date(2030, 1, 1, 2, 0, 0, 0, time.FixedZone("ahead", 2*60*60))
	answer, err := json.Marshal(s.linkAnswer(links.Link{HeldAt: &at, DisabledAt: &at, HeldReason: "Wrong shop"}))
	if want := `"disabled_by_admin":{"at":"2030-01-01T00:00:00Z","reason":"Wrong shop"}`; err != nil ||
		!strings.Contains(string(answer), want) || !strings.Contains(string(answer), `"status":"disabled"`) {
		t.Errorf("got %s, %v", answer, err)
	}
}
