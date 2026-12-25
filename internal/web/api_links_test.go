package web

import (
	"encoding/base64"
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
	return linkIs(t, what, res, 201)
}

// linkIs checks that an answer is a link, and returns it with its text.
func linkIs(t *testing.T, what string, res *http.Response, status int) (apiLink, string) {
	t.Helper()
	var link apiLink
	text := readJSON(t, what, res, status, &link)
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

// apiPage is what contracts/api.md promises about a list.
type apiPage struct {
	Links      []apiLink `json:"links"`
	NextCursor *string   `json:"next_cursor"`
}

// listed reads one page, and returns its slugs and the text of the answer.
func (s *site) listed(key string, query url.Values) (slugs []string, next *string, text string) {
	s.t.Helper()
	var page apiPage
	what := "list " + query.Encode()
	text = readJSON(s.t, what, s.api(http.MethodGet, linksPath+"?"+query.Encode(), key, ""), 200, &page)
	if !strings.Contains(text, `"links":[`) || !strings.Contains(text, `"next_cursor":`) {
		s.t.Errorf("%s: %s", what, text)
	}
	slugs = []string{}
	for _, link := range page.Links {
		slugs = append(slugs, link.Slug)
	}
	return slugs, page.NextCursor, text
}

func TestListLinksThroughTheAPI(t *testing.T) {
	s, _, key := newAPISite(t)
	if slugs, next, text := s.listed(key, nil); len(slugs) != 0 || next != nil || text != `{"links":[],"next_cursor":null}` {
		t.Errorf("without links: %s", text)
	}
	s.exec(`INSERT INTO links (user_id, slug, destination, created_at)
		SELECT 2, 'link-' || n, 'https://www.example.com/', now() - interval '1 hour' + (n / 4) * interval '1 microsecond'
		FROM generate_series(1, 60) n`)
	s.exec("INSERT INTO links (user_id, slug, destination) VALUES (1, 'someone-elses', 'https://www.example.com/')")
	want := make([]string, 60)
	for i := range want {
		want[i] = fmt.Sprintf("link-%d", 60-i)
	}
	for limit, pages := range map[string][]int{
		"": {25, 25, 10}, "20": {20, 20, 20}, "60": {60}, "100": {60}, "59": {59, 1},
	} {
		var got []string
		var sizes []int
		query := url.Values{}
		if limit != "" {
			query.Set("limit", limit)
		}
		for {
			slugs, next, _ := s.listed(key, query)
			got, sizes = append(got, slugs...), append(sizes, len(slugs))
			if next == nil || len(sizes) > 5 {
				break
			}
			if *next == "" || url.QueryEscape(*next) != *next {
				t.Errorf("the cursor %q must be encoded for an address", *next)
			}
			query.Set("cursor", *next)
			s.exec("INSERT INTO links (user_id, slug, destination) VALUES (2, $1, 'https://www.example.com/')",
				fmt.Sprintf("new-%s-%d", limit, len(sizes)))
		}
		s.exec("UPDATE links SET deleted_at = now() WHERE slug LIKE 'new-%'")
		if !slices.Equal(got, want) || !slices.Equal(sizes, pages) {
			t.Errorf("limit %q: pages of %v:\ngot  %v\nwant %v", limit, sizes, got, want)
		}
	}
}

func TestFiltersOfTheList(t *testing.T) {
	s, member, key := newAPISite(t)
	paths := map[string]string{}
	for _, values := range []url.Values{
		{"slug": {"one"}, "title": {"Banana"}, "tags": {"fruit, yellow"}},
		{"slug": {"two"}, "title": {"Apple 100%"}, "tags": {"fruit"}},
		{"slug": {"three"}, "destination": {"https://www.example.com/banana"}, "tags": {"fruit"}},
		{"slug": {"four"}, "title": {"banana"}, "tags": {"fruit"}, "expires_at": {"2099-01-01T12:00"}},
	} {
		paths[values.Get("slug")] = s.addLink(member, values)
	}
	wantRedirect(t, "disable", s.post(paths["three"]+"/disable", nil, member), "/app?done=disabled")
	s.expire("four")
	for _, tc := range []struct {
		query url.Values
		want  []string
	}{
		{url.Values{"q": {" BANANA "}}, []string{"four", "three", "one"}},
		{url.Values{"q": {"100%"}}, []string{"two"}},
		{url.Values{"q": {""}, "tag": {""}, "status": {""}}, []string{"four", "three", "two", "one"}},
		{url.Values{"tag": {"Yellow"}}, []string{"one"}},
		{url.Values{"tag": {"fru"}}, []string{}},
		{url.Values{"status": {"active"}}, []string{"two", "one"}},
		{url.Values{"status": {"disabled"}}, []string{"three"}},
		{url.Values{"status": {"expired"}}, []string{"four"}},
		{url.Values{"q": {"banana"}, "tag": {"fruit"}, "status": {"active"}}, []string{"one"}},
	} {
		got, _, _ := s.listed(key, tc.query)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v: %v, want %v", tc.query, got, tc.want)
		}
		// The dashboard shows the same links for the same words.
		page := body(t, s.get("/app?"+tc.query.Encode(), member))
		for slug := range paths {
			if strings.Contains(page, testBase+"/"+slug) != slices.Contains(got, slug) {
				t.Errorf("%v: the dashboard does not agree about %s", tc.query, slug)
			}
		}
	}

	// The filters go along with the marker.
	first, next, _ := s.listed(key, url.Values{"q": {"banana"}, "limit": {"2"}})
	if !slices.Equal(first, []string{"four", "three"}) || next == nil {
		t.Fatalf("first page: %v, %v", first, next)
	}
	if rest, next, _ := s.listed(key, url.Values{"q": {"banana"}, "limit": {"2"}, "cursor": {*next}}); !slices.Equal(rest, []string{"one"}) || next != nil {
		t.Errorf("second page: %v, %v", rest, next)
	}
}

func TestWrongParametersOfTheList(t *testing.T) {
	s, member, key := newAPISite(t)
	s.addLink(member, url.Values{"slug": {"theirs"}})
	encoded := func(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) }
	for query, want := range map[string][]string{
		"limit=0": {"limit"}, "limit=101": {"limit"}, "limit=-1": {"limit"}, "limit=": {"limit"}, "limit=ten": {"limit"},
		"limit=1.5": {"limit"}, "limit=99999999999999999999": {"limit"}, "status=held": {"status"}, "status=Active": {"status"},
		"cursor=": {"cursor"}, "cursor=nonsense": {"cursor"}, "cursor=%25": {"cursor"}, "cursor=" + encoded(""): {"cursor"},
		"cursor=" + encoded("1766500000000000"): {"cursor"}, "cursor=" + encoded("a.b"): {"cursor"},
		"cursor=" + encoded("1766500000000000.1.1"): {"cursor"}, "cursor=" + encoded("1766500000000000.99999999999999999999"): {"cursor"},
		// Times that the database does not know.
		"cursor=" + encoded("9223372036854775807.1"): {"cursor"}, "cursor=" + encoded("-9223372036854775808.1"): {"cursor"},
		"page=2": {"page"}, "sort=title&owner=all": {"owner", "sort"}, "q=a&q=b": {"q"}, "tag=a&tag=b": {"tag"},
		"limit=0&status=x&cursor=x&nope=1&tag=a&tag=b": {"cursor", "limit", "nope", "status", "tag"},
		"limit=5&limit=x": {"limit"},
	} {
		fields := wantAPIError(t, query, s.api(http.MethodGet, linksPath+"?"+query, key, ""), 422, "invalid_fields")
		if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, want) {
			t.Errorf("%s: %v, want %v", query, fields, want)
		}
	}
	for _, query := range []string{"q=%zz", "q=%ff", "q=a;b"} {
		wantAPIError(t, query, s.api(http.MethodGet, linksPath+"?"+query, key, ""), 400, "invalid_request")
	}

	// An invented marker that looks right shows a place in one's own list.
	s.exec("INSERT INTO links (user_id, slug, destination) VALUES (1, 'someone-elses', 'https://www.example.com/')")
	for text, want := range map[string][]string{
		"32503680000000000.5": {"theirs"}, "0.1": {}, "-1000000000000000.-1": {}, "0.9223372036854775807": {},
	} {
		if got, next, _ := s.listed(key, url.Values{"cursor": {encoded(text)}}); !slices.Equal(got, want) || next != nil {
			t.Errorf("cursor %s: %v, %v", text, got, next)
		}
	}
}

func TestReadOneLinkThroughTheAPI(t *testing.T) {
	s, member, key := newAPISite(t)
	created, first := createdLink(t, "create", s.api(http.MethodPost, linksPath, key,
		`{"destination": "https://www.example.com/sale", "tags": ["b", "a"], "expires_at": "2099-01-01T12:00:00Z"}`))
	path := fmt.Sprintf("%s/%d", linksPath, created.ID)
	reading := s.newKey(member, keyValues("Reader", "read", ""))
	for _, with := range []string{key, reading} {
		if _, text := linkIs(t, "get", s.api(http.MethodGet, path, with, ""), 200); text != first {
			t.Errorf("got %s, but creating gave %s", text, first)
		}
		if _, _, text := s.listed(with, nil); text != `{"links":[`+first+`],"next_cursor":null}` {
			t.Errorf("the list gives %s, but creating gave %s", text, first)
		}
	}
	fields := wantAPIError(t, "a parameter", s.api(http.MethodGet, path+"?fields=id", key, ""), 422, "invalid_fields")
	if len(fields) != 1 || fields["fields"] == "" {
		t.Errorf("a parameter: %v", fields)
	}
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		wantAPIError(t, method+" with a key that may only read", s.api(method, path, reading, `{"title": "New"}`), 403, "read_only_key")
	}
	if _, text := linkIs(t, "still there", s.api(http.MethodGet, path, key, ""), 200); text != first {
		t.Errorf("a key that may only read changed the link to %s", text)
	}
}

func TestLinksThatAreNotThereInTheAPI(t *testing.T) {
	s, member, key := newAPISite(t)
	s.addLink(member, url.Values{"slug": {"deleted"}})
	s.exec("UPDATE links SET deleted_at = now()")
	s.exec("INSERT INTO links (user_id, slug, destination) VALUES (1, 'someone-elses', 'https://www.example.com/')")
	for _, id := range []string{"1", "2", "999999", "0", "-1", "abc", "1.0", "deleted", "99999999999999999999", "1%20", "%00"} {
		for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
			// The link comes before what is wrong with the request.
			for query, sent := range map[string]string{"": `{"title": "New"}`, "?nope=1": `{"nope": 1}`, "?a=%zz": "nonsense",
				"?b": strings.Repeat("a", maxBody+1)} {
				wantAPIError(t, method+" "+id+query, s.api(method, linksPath+"/"+id+query, key, sent), 404, "not_found")
			}
		}
	}
	if n := s.count("SELECT count(*) FROM links WHERE slug = 'someone-elses' AND title = '' AND deleted_at IS NULL"); n != 1 {
		t.Error("someone else's link changed")
	}
}

func TestChangeLinkThroughTheAPI(t *testing.T) {
	s, member, key := newAPISite(t)
	link, _ := createdLink(t, "create", s.api(http.MethodPost, linksPath, key, `{
		"destination": "https://www.example.com/sale", "slug": "summer", "title": "Summer", "tags": ["a", "b"],
		"utm": {"source": "s", "medium": "m", "campaign": "c", "term": "t", "content": "n"},
		"expires_at": "2099-08-31T21:59:00Z", "fallback_url": "https://www.example.com/later", "password": "open sesame"}`))
	path := fmt.Sprintf("%s/%d", linksPath, link.ID)
	// Each change is made to the link as the one before left it.
	utm := func(pairs ...string) map[string]string {
		out := maps.Clone(link.UTM)
		for i := 0; i < len(pairs); i += 2 {
			out[pairs[i]] = pairs[i+1]
		}
		return out
	}
	expiry := func(at string) *string { return &at }
	for _, tc := range []struct {
		sent   string
		change func()
	}{
		{`{}`, func() {}},
		{`{"title": "Autumn"}`, func() { link.Title = "Autumn" }},
		{`{"destination": " https://www.example.com/new "}`, func() { link.Destination = "https://www.example.com/new" }},
		{`{"tags": ["C", "c"]}`, func() { link.Tags = []string{"c"} }},
		{`{"utm": {"medium": "print"}}`, func() { link.UTM = utm("medium", "print") }},
		{`{"utm": {"source": null, "term": ""}}`, func() { link.UTM = utm("source", "", "term", "") }},
		{`{"utm": {}}`, func() {}},
		{`{"expires_at": "2098-01-01T01:00:59+01:00"}`, func() { link.ExpiresAt = expiry("2098-01-01T00:00:00Z") }},
		{`{"status": "disabled"}`, func() { link.Status = "disabled" }},
		{`{"status": "active", "title": ""}`, func() { link.Status, link.Title = "active", "" }},
		{`{"password": "another one"}`, func() {}},
		{`{"password": null}`, func() { link.HasPassword = false }},
		{`{"fallback_url": null, "expires_at": null}`, func() { link.FallbackURL, link.ExpiresAt = "", nil }},
		{`{"title": "Back", "utm": null, "tags": null}`, func() {
			link.Title, link.Tags = "Back", []string{}
			link.UTM = utm("medium", "", "campaign", "", "content", "")
		}},
	} {
		tc.change()
		want, _ := json.Marshal(link, json.Deterministic(true))
		got, text := linkIs(t, tc.sent, s.api(http.MethodPatch, path, key, tc.sent), 200)
		if answer, _ := json.Marshal(got, json.Deterministic(true)); string(answer) != string(want) {
			t.Errorf("%s:\ngot  %s\nwant %s", tc.sent, answer, want)
		}
		if _, now := linkIs(t, "get after "+tc.sent, s.api(http.MethodGet, path, key, ""), 200); now != text {
			t.Errorf("%s: the answer is %s, but the link is %s", tc.sent, text, now)
		}
	}
	wantRedirect(t, "visitors", s.visit(http.MethodGet, "links.example.com", "/summer"), "https://www.example.com/new")
	wantOnPage(t, "dashboard", body(t, s.get("/app", member)), "Back", testBase+"/summer")

	linkIs(t, "disable", s.api(http.MethodPatch, path, key, `{"status": "disabled"}`), 200)
	wantStatus(t, "visitors of a disabled link", s.visit(http.MethodGet, "links.example.com", "/summer"), 410)
	if n := s.count("SELECT count(*) FROM audit_log WHERE event LIKE 'link%'"); n != 0 {
		t.Errorf("%d audit entries", n)
	}
}

func TestWrongChangesThroughTheAPI(t *testing.T) {
	s, _, key := newAPISite(t)
	link, _ := createdLink(t, "create", s.api(http.MethodPost, linksPath, key,
		`{"destination": "https://www.example.com/sale", "title": "Summer", "password": "open sesame"}`))
	path := fmt.Sprintf("%s/%d", linksPath, link.ID)
	_, before := linkIs(t, "before", s.api(http.MethodGet, path, key, ""), 200)
	long := strings.Repeat("a", 201)
	for sent, want := range map[string][]string{
		`{"title": "New", "slug": "autumn"}`:                     {"slug"},
		`{"title": "New", "destination": null}`:                  {"destination"},
		`{"title": "New", "destination": ""}`:                    {"destination"},
		`{"title": "New", "status": null}`:                       {"status"},
		`{"title": "New", "status": "expired"}`:                  {"status"},
		`{"title": "New", "status": true}`:                       {"status"},
		`{"title": "New", "password": ""}`:                       {"password"},
		`{"title": "New", "tags": ["a,b"]}`:                      {"tags"},
		`{"title": "New", "expires_at": "2001-01-01T00:00:00Z"}`: {"expires_at"},
		`{"title": "New", "expires_at": "2099-01-01T00:00:00"}`:  {"expires_at"},
		`{"title": "New", "id": 5, "owner": 1, "clicks": 5, "created_at": "2026-01-01T00:00:00Z", "short_url": "", "has_password": false,
			"disabled_by_admin": null}`: {"clicks", "created_at", "disabled_by_admin", "has_password", "id", "owner", "short_url"},
		// What reading and what the rules find is named together.
		`{"title": 5, "destination": "nope", "utm": {"source": "` + long + `", "color": ""}, "password": "abc", "status": "x"}`: {
			"destination", "password", "status", "title", "utm.color", "utm.source"},
	} {
		fields := wantAPIError(t, sent, s.api(http.MethodPatch, path, key, sent), 422, "invalid_fields")
		if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, want) {
			t.Errorf("%s:\nnames %q\nwant  %q", sent, names, want)
		}
	}
	fields := wantAPIError(t, "with a parameter", s.api(http.MethodPatch, path+"?title=New", key, `{"destination": ""}`), 422, "invalid_fields")
	if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, []string{"destination", "title"}) {
		t.Errorf("with a parameter: %v", fields)
	}
	for _, sent := range []string{"", "[]", "null", `{"title": "a"} x`, `{"title": "a", "title": "b"}`} {
		wantAPIError(t, sent, s.api(http.MethodPatch, path, key, sent), 400, "invalid_request")
	}
	wantAPIError(t, "too large", s.api(http.MethodPatch, path, key, strings.Repeat(" ", maxBody+1)), 413, "too_large")
	if _, after := linkIs(t, "after", s.api(http.MethodGet, path, key, ""), 200); after != before {
		t.Errorf("a refused change was saved: %s", after)
	}
}

// BASE_URL can become the host that a link already leads to. The other fields
// must stay open to changes.
func TestStoredValuesDoNotStopAChange(t *testing.T) {
	s, _, key := newAPISite(t)
	const now = "https://links.example.com/x"
	s.exec("INSERT INTO links (user_id, slug, destination, fallback_url) VALUES (2, 'old', $1, $1)", now)
	path := linksPath + "/1"
	for _, sent := range []string{`{"status": "disabled"}`, `{"title": "x"}`, `{"status": "active"}`, `{}`} {
		if link, text := linkIs(t, sent, s.api(http.MethodPatch, path, key, sent), 200); link.Destination != now || link.FallbackURL != now {
			t.Errorf("%s: %s", sent, text)
		}
	}
	for sent, want := range map[string][]string{
		`{"destination": "` + now + `"}`: {"destination"}, `{"destination": "` + now + `", "nope": 1}`: {"destination", "nope"}, `{"title": 5}`: {"title"},
	} {
		fields := wantAPIError(t, sent, s.api(http.MethodPatch, path, key, sent), 422, "invalid_fields")
		if names := slices.Sorted(maps.Keys(fields)); !slices.Equal(names, want) {
			t.Errorf("%s: %v", sent, fields)
		}
	}
}

func TestHeldLinkThroughTheAPI(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	key := s.newKey(member, keyValues("Script", "read-write", ""))
	page := s.addLink(member, url.Values{"slug": {"theirs"}, "title": {"Before"}})
	wantRedirect(t, "hold", s.post(page+"/disable", url.Values{"back": {page}, "reason": {"Old <offer>"}}, admin), page+"?done=disabled")
	path := linksPath + "/1"

	link, text := linkIs(t, "get", s.api(http.MethodGet, path, key, ""), 200)
	if link.Status != "disabled" || link.Disabled == nil || link.Disabled.Reason != "Old <offer>" || !strings.HasSuffix(link.Disabled.At, "Z") {
		t.Errorf("a held link: %s", text)
	}
	if _, _, list := s.listed(key, url.Values{"status": {"disabled"}}); list != `{"links":[`+text+`],"next_cursor":null}` {
		t.Errorf("in the list: %s", list)
	}
	wantAPIError(t, "activate", s.api(http.MethodPatch, path, key, `{"status": "active", "title": "After"}`), 409, "link_held")
	fields := wantAPIError(t, "activate with a wrong field", s.api(http.MethodPatch, path, key, `{"status": "active", "title": 5}`),
		422, "invalid_fields")
	if len(fields) != 1 || fields["title"] == "" {
		t.Errorf("activate with a wrong field: %v", fields)
	}
	if _, after := linkIs(t, "after", s.api(http.MethodGet, path, key, ""), 200); after != text {
		t.Errorf("the refused change left %s", after)
	}
	if link, _ := linkIs(t, "another change", s.api(http.MethodPatch, path, key, `{"title": "After", "status": "disabled"}`), 200); link.Title != "After" ||
		link.Disabled == nil || link.Disabled.Reason != "Old <offer>" {
		t.Errorf("another change: %+v", link)
	}

	// Removing the owner moves the link, hold included, to the admin.
	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	entries := s.count("SELECT count(*) FROM audit_log")
	own := s.newKey(admin, keyValues("Own", "read-write", ""))
	if link, text := linkIs(t, "activate as an admin", s.api(http.MethodPatch, path, own, `{"status": "active"}`), 200); link.Status != "active" ||
		link.Disabled != nil {
		t.Errorf("activated: %s", text)
	}
	wantRedirect(t, "visitors", s.get("/theirs"), target)
	if n := s.count("SELECT count(*) FROM audit_log"); n != entries+1 { // the key
		t.Errorf("%d new audit entries", n-entries)
	}
}

func TestDeleteLinkThroughTheAPI(t *testing.T) {
	s, member, key := newAPISite(t)
	page := s.addLink(member, url.Values{"slug": {"theirs"}})
	path := linksPath + "/1"
	entries := s.count("SELECT count(*) FROM audit_log")
	fields := wantAPIError(t, "a parameter", s.api(http.MethodDelete, path+"?force=1", key, ""), 422, "invalid_fields")
	if len(fields) != 1 || fields["force"] == "" {
		t.Errorf("a parameter: %v", fields)
	}
	wantRedirect(t, "before", s.get("/theirs"), target)

	res := s.api(http.MethodDelete, path, key, "")
	wantStatus(t, "delete", res, 204)
	if text := body(t, res); text != "" || res.Header.Get("Content-Type") != "" || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("delete answers %q with %v", text, res.Header)
	}
	wantStatus(t, "visitors", s.get("/theirs"), 404)
	wantStatus(t, "dashboard", s.get(page, member), 404)
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		wantAPIError(t, method+" after deleting", s.api(method, path, key, `{}`), 404, "not_found")
	}
	if slugs, _, _ := s.listed(key, nil); len(slugs) != 0 {
		t.Errorf("still in the list: %v", slugs)
	}
	wantAPIError(t, "its slug", s.api(http.MethodPost, linksPath, key, `{"destination": "https://www.example.com/", "slug": "theirs"}`),
		409, "slug_taken")
	if n := s.count("SELECT count(*) FROM audit_log"); n != entries {
		t.Errorf("%d new audit entries", n-entries)
	}
}

func TestFindingAndChangingLogsNothingPrivate(t *testing.T) {
	s, member, key := newAPISite(t)
	s.addLink(member, url.Values{"slug": {"secret-slug"}, "destination": {"https://www.example.com/secret"}, "tags": {"secret-tag"}})
	s.logs.Reset()
	for _, query := range []string{"q=secret-search", "tag=secret-tag", "status=secret", "cursor=secret", "secret=1", "q=secret&q=%zz"} {
		s.api(http.MethodGet, linksPath+"?"+query, key, "")
		s.api(http.MethodGet, linksPath+"/1?"+query, key, "")
		s.api(http.MethodDelete, linksPath+"/1?"+query, key, "")
	}
	for _, sent := range []string{`{"destination": "https://www.example.com/secret-path", "title": "secret"}`, `{"destination": "secret"}`,
		`{"secret": 1}`, `{"password": "secret-word"}`, "secret", `{"expires_at": "secret"}`} {
		s.api(http.MethodPatch, linksPath+"/1", key, sent)
	}
	s.api(http.MethodGet, linksPath+"/secret-slug", key, "")
	s.api(http.MethodDelete, linksPath+"/1", key, "secret")
	logs := s.logs.String()
	for _, private := range []string{"secret", key[len("penny_"):], visitor} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
	for _, want := range []string{`"route":"/api/v1/links","status":200`, `"route":"/api/v1/links/:id","status":422`,
		`"method":"PATCH","route":"/api/v1/links/:id","status":200`, `"route":"/api/v1/links/:id","status":204`} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log lacks %s", want)
		}
	}
}
