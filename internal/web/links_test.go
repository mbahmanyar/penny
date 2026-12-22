package web

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func wantOnPage(t *testing.T, what, page string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(page, part) {
			t.Errorf("%s: the page lacks %q", what, part)
		}
	}
}

func wantNotOnPage(t *testing.T, what, page string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(page, part) {
			t.Errorf("%s: the page contains %q", what, part)
		}
	}
}

func TestCreateLinkThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	wantOnPage(t, "empty list", body(t, s.get("/app", admin)), "There are no links here yet", `href="/app/links/new"`)
	wantStatus(t, "form", s.get("/app/links/new", admin), 200)

	path := s.addLink(admin, url.Values{})
	page := body(t, s.get(path+"?done=created", admin))
	short := regexp.MustCompile(`data-copy="(https://links\.example\.com/[a-z2-9]{7})"`).FindStringSubmatch(page)
	if short == nil {
		t.Fatal("no short address to copy")
	}
	wantOnPage(t, "created", page, "ready to share", target)
	wantRedirect(t, "visit", s.get(strings.TrimPrefix(short[1], testBase)), target)
	wantOnPage(t, "list", body(t, s.get("/app", admin)), short[1], target, "1 link")

	s.addLink(admin, url.Values{"slug": {"Sale"}})
	values := url.Values{"destination": {target}, "slug": {"SALE"}, "title": {"Kept <title>"}, "tags": {"a, b"}, "utm_source": {"kept"}}
	res := s.post("/app/links", values, admin)
	wantStatus(t, "taken slug", res, 422)
	wantOnPage(t, "taken slug", body(t, res), "already taken", `value="SALE"`, "Kept &lt;title&gt;", `value="a, b"`, `value="kept"`,
		`id="slug-note"`, target+"?utm_source=kept")
	for _, slug := range []string{"app", "a b"} {
		wantStatus(t, "slug "+slug, s.post("/app/links", url.Values{"destination": {target}, "slug": {slug}}, admin), 422)
	}
	wantStatus(t, "own host", s.post("/app/links", url.Values{"destination": {testBase + "/sale"}}, admin), 422)
	wantRedirect(t, "signed out", s.post("/app/links", url.Values{"destination": {target}}), "/login")
	if n := s.count("SELECT count(*) FROM links"); n != 2 {
		t.Errorf("%d links, want 2", n)
	}
}

func TestListKeepsItsView(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, title, tags, created_at)
		SELECT 1, 'link-' || n, 'https://example.com', 'Title & more', '{spring sale}', now() + n * interval '1 second'
		FROM generate_series(1, 60) n`); err != nil {
		t.Fatal(err)
	}
	page := body(t, s.get("/app?q=title&tag=spring+sale&status=active&sort=oldest&page=2", admin))
	wantOnPage(t, "second page", page, "Page 2 of 3", "60 links", "link-26<", "link-50<", `value="title"`,
		`<option value="spring sale" selected>`, `<option value="active" selected>`, `<option value="oldest" selected>`,
		`href="/app?page=3&amp;q=title&amp;sort=oldest&amp;status=active&amp;tag=spring&#43;sale"`,
		`href="/app?q=title&amp;sort=oldest&amp;status=active&amp;tag=spring&#43;sale"`,
		`name="back" value="/app?page=2&amp;`)
	wantNotOnPage(t, "second page", page, "link-25<", "link-51<")
	wantOnPage(t, "unknown values", body(t, s.get("/app?page=x&status=x&sort=x&owner=x&done=x", admin)), "Page 1 of 3", "link-60<")
	wantOnPage(t, "past the end", body(t, s.get("/app?page=99", admin)), "Page 3 of 3")
	wantOnPage(t, "no match", body(t, s.get("/app?q=nothing", admin)), "No links match", "0 links")
}

func TestClicksInTheListOfLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	// The number is that of the link, not of the clicks that are still stored.
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, title, tags, click_count, created_at)
		SELECT 1, 'link-' || n, 'https://example.com', 'Title', '{summer}', n / 2, now() + n * interval '1 second'
		FROM generate_series(1, 60) n`); err != nil {
		t.Fatal(err)
	}
	s.addClicks("link-60", stored{}, stored{bot: true})
	order := func(page string) string {
		slugs := []string{}
		for _, m := range regexp.MustCompile(`<span class="muted">`+testBase+`/(link-\d+)</span>`).FindAllStringSubmatch(page, -1) {
			slugs = append(slugs, m[1])
		}
		return strings.Join(slugs, " ")
	}

	page := body(t, s.get("/app", admin))
	wantOnPage(t, "list", page, `<th scope="col" class="count">Clicks (all time)</th>`,
		// A phone does not show the heads of the columns.
		`<td class="count">30<span class="phone"> clicks, all time</span></td>`,
		`<option value="clicks">Most clicks</option>`, `<option value="clicks-asc">Fewest clicks</option>`)

	page = body(t, s.get("/app?sort=clicks&q=link&tag=summer&status=active&page=2", admin))
	wantOnPage(t, "most clicks", page, `<option value="clicks" selected>`, "Page 2 of 3",
		`href="/app?page=3&amp;q=link&amp;sort=clicks&amp;status=active&amp;tag=summer"`,
		`href="/app?q=link&amp;sort=clicks&amp;status=active&amp;tag=summer"`,
		`name="back" value="/app?page=2&amp;q=link&amp;sort=clicks&amp;status=active&amp;tag=summer"`)
	if got := order(page); !strings.HasPrefix(got, "link-35 link-34 ") || !strings.HasSuffix(got, " link-12 link-11") {
		t.Errorf("most clicks: %s", got)
	}
	page = body(t, s.get("/app?sort=clicks-asc", admin))
	wantOnPage(t, "fewest clicks", page, `<option value="clicks-asc" selected>`, `href="/app?page=2&amp;sort=clicks-asc"`,
		`<td class="count">0<span class="phone"> clicks, all time</span></td>`,
		`<td class="count">1<span class="phone"> click, all time</span></td>`)
	if got := order(page); !strings.HasPrefix(got, "link-1 link-3 link-2 link-5 link-4 ") {
		t.Errorf("fewest clicks: %s", got)
	}
}

func TestChangeLinkThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})

	wantRedirect(t, "edit", s.post(path, url.Values{"destination": {"https://example.com/new"}, "slug": {"other"}, "tags": {"a"}}, admin), path+"?done=saved")
	wantRedirect(t, "after the edit", s.get("/sale"), "https://example.com/new")
	wantStatus(t, "the ignored slug", s.get("/other"), 404)
	res := s.post(path, url.Values{"destination": {"nope"}}, admin)
	wantStatus(t, "bad edit", res, 422)
	wantOnPage(t, "bad edit", body(t, res), `value="nope"`, testBase+"/sale")

	for back, want := range map[string]string{
		"/app?page=2&q=a%26b": "/app?done=disabled&page=2&q=a%26b", "https://evil.example": "/app?done=disabled",
		"//evil.example": "/app?done=disabled", "/app/%zz": "/app?done=disabled", "": "/app?done=disabled",
	} {
		wantRedirect(t, "disable, back to "+back, s.post(path+"/disable", url.Values{"back": {back}}, admin), want)
	}
	wantStatus(t, "disabled", s.get("/sale"), 410)
	wantOnPage(t, "disabled", body(t, s.get("/app", admin)), "/enable", "Disabled")
	wantRedirect(t, "enable", s.post(path+"/enable", nil, admin), "/app?done=enabled")
	wantRedirect(t, "enabled", s.get("/sale"), "https://example.com/new")

	wantOnPage(t, "confirmation", body(t, s.get(path+"/delete", admin)), testBase+"/sale", "never be used again")
	wantRedirect(t, "opening the confirmation", s.get("/sale"), "https://example.com/new")
	wantRedirect(t, "delete", s.post(path+"/delete", nil, admin), "/app?done=deleted")
	wantStatus(t, "deleted", s.get("/sale"), 404)
	wantStatus(t, "edit page after deletion", s.get(path+"/edit", admin), 404)
	wantNotOnPage(t, "list", body(t, s.get("/app", admin)), "/sale")
}

func TestHtmxAfterTheSessionEnded(t *testing.T) {
	s, _ := newReadySite(t, testBase)
	r := s.postRequest("/app/links/preview", url.Values{})
	r.Header.Set("HX-Request", "true")
	res := s.do(r)
	wantStatus(t, "htmx", res, 200)
	if got := res.Header.Get("HX-Redirect"); got != "/login" {
		t.Errorf("HX-Redirect = %q", got)
	}
}

func TestPreview(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	for _, destination := range []string{"", "nope", testBase} {
		res := s.post("/app/links/preview", url.Values{"destination": {destination}}, admin)
		wantStatus(t, "preview", res, 200)
		wantOnPage(t, "preview of "+destination, body(t, res), `class="muted"`)
	}
	s.post("/app/links/preview", url.Values{"destination": {target}}, admin)
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Error("the preview saved a link")
	}
}

func TestScriptsAreOnlyLoadedWhereNeeded(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	wantOnPage(t, "list", body(t, s.get("/app", admin)), "htmx.min.js", `"allowEval":false`)
	wantNotOnPage(t, "login", body(t, s.get("/login")), "htmx", "tags.js")
	wantNotOnPage(t, "visitor", body(t, s.get("/unknown", admin)), "<script")
}

func TestOtherPeoplesLinksLookUnknown(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(admin, url.Values{"slug": {"sale"}, "tags": {"secret-tag"}})

	for _, action := range []string{"GET ", "GET /qr", "GET /edit", "GET /delete", "POST ", "POST /disable", "POST /enable", "POST /delete"} {
		method, action, _ := strings.Cut(action, " ")
		request := func(path string) *http.Response {
			if method == http.MethodGet {
				return s.get(path+action, member)
			}
			return s.post(path+action, url.Values{"destination": {"nope"}}, member)
		}
		theirs, unknown := request(path), request("/app/links/99")
		wantStatus(t, method+action, theirs, 404)
		wantStatus(t, method+action+" for an unknown link", unknown, 404)
		if body(t, theirs) != body(t, unknown) {
			t.Errorf("%s%s: the two pages differ", method, action)
		}
	}
	wantRedirect(t, "still works", s.get("/sale"), target)
	for _, owner := range []string{"all", "1", ""} {
		page := body(t, s.get("/app?owner="+owner, member))
		wantNotOnPage(t, "owner="+owner, page, "/sale", "secret-tag", "All links", "Bita")
	}
}

func TestAdminSeesEveryLink(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(member, url.Values{"slug": {"theirs"}, "tags": {"their-tag"}})
	s.addLink(admin, url.Values{"slug": {"mine"}, "tags": {"my-tag"}})

	wantNotOnPage(t, "own links", body(t, s.get("/app", admin)), "/theirs", "their-tag")
	wantOnPage(t, "all links", body(t, s.get("/app?owner=all", admin)), "/theirs", "/mine", `<span class="muted">Someone</span>`,
		`<option value="all" selected>`, `href="/app?owner=all&amp;tag=their-tag"`)
	page := body(t, s.get("/app?owner=2&q=the", admin))
	wantOnPage(t, "one owner", page, "/theirs", `<option value="2" selected>`)
	wantNotOnPage(t, "one owner", page, "/mine")

	page = body(t, s.get(path, admin))
	wantOnPage(t, "their link", page, "Only Someone can change this link.", path+"/disable")
	wantNotOnPage(t, "their link", page, path+"/edit", path+"/delete")
	page = body(t, s.get("/app?owner=all", admin))
	wantOnPage(t, "all links", page, `href="/app/links/2/edit"`, `/app/links/1/disable`)
	wantNotOnPage(t, "all links", page, `href="/app/links/1/edit"`)

	const refusal = "Only Someone can change this link. You can switch it off or on."
	entries := s.count("SELECT count(*) FROM audit_log")
	for what, res := range map[string]*http.Response{
		"edit form":    s.get(path+"/edit", admin),
		"delete form":  s.get(path+"/delete", admin),
		"save":         s.post(path, url.Values{"destination": {"https://example.com/fixed"}}, admin),
		"invalid save": s.post(path, url.Values{"destination": {"nope"}}, admin),
		"delete":       s.post(path+"/delete", nil, admin),
	} {
		wantStatus(t, what, res, 403)
		page := body(t, res)
		wantOnPage(t, what, page, refusal, `href="`+path+`"`)
		wantNotOnPage(t, what, page, `name="destination"`, "Delete link")
	}
	wantRedirect(t, "unchanged", s.get("/theirs"), target)
	if n := s.count("SELECT count(*) FROM audit_log"); n != entries {
		t.Error("a refused change was written to the audit log")
	}

	mine := "/app/links/2"
	page = body(t, s.get(mine, admin))
	wantOnPage(t, "own link", page, mine+"/edit", mine+"/delete")
	wantNotOnPage(t, "own link", page, "can change this link")
	wantStatus(t, "own edit form", s.get(mine+"/edit", admin), 200)
	wantRedirect(t, "own edit", s.post(mine, url.Values{"destination": {"https://example.com/fixed"}}, admin), mine+"?done=saved")
	wantRedirect(t, "edited", s.get("/mine"), "https://example.com/fixed")
	wantStatus(t, "own delete form", s.get(mine+"/delete", admin), 200)
	wantRedirect(t, "own delete", s.post(mine+"/delete", nil, admin), "/app?done=deleted")
}

func TestRemovingAUserNamesTheirLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	wantOnPage(t, "without links", body(t, s.get("/app/users/2/remove", admin)), "no short links")
	for i := range 3 {
		s.addLink(member, url.Values{"slug": {fmt.Sprintf("link-%d", i)}})
	}
	s.post("/app/links/1/delete", nil, member)
	wantOnPage(t, "with links", body(t, s.get("/app/users/2/remove", admin)), "2 short links move to you")

	wantRedirect(t, "deactivate", s.post("/app/users/2/deactivate", nil, admin), "/app/users?done=deactivated")
	wantRedirect(t, "after deactivation", s.get("/link-1"), target)
	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	wantRedirect(t, "after removal", s.get("/link-1"), target)
	wantStatus(t, "deleted link", s.get("/link-0"), 404)
	wantOnPage(t, "the admin's links", body(t, s.get("/app", admin)), "/link-1", "/link-2")
}
