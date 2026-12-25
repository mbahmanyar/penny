package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"penny/internal/links"
)

// ask is a request to an address. Its query starts with a question mark.
type ask struct{ query, body string }

// apiRoutes has every route of the API: what each limit on keys is checked for.
// Those for one link need no more than a line here. The first request of each
// succeeds with one's own link; the others are ones that this address might answer
// differently for a link that exists.
var apiRoutes = []struct {
	method, path string
	asks         []ask
}{
	{http.MethodPost, linksPath, []ask{{body: oneLink}}},
	{http.MethodGet, linksPath, []ask{{}}},
	{http.MethodGet, linksPath + "/:id", []ask{{}}},
	{http.MethodPatch, linksPath + "/:id", []ask{{body: `{"title": "New"}`}, {body: `{}`}, {body: `{"status": "active"}`},
		{body: `{"password": null}`}, {body: `{"destination": "nope"}`}, {body: `{"slug": "new"}`}}},
	{http.MethodDelete, linksPath + "/:id", []ask{{}}},
	{http.MethodGet, linksPath + "/:id/stats", []ask{{query: "?range=7d"}, {query: "?range=nope"}, {query: "?range=custom"}}},
	{http.MethodGet, linksPath + "/:id/qr", []ask{{query: "?format=png"}, {query: "?format=gif"}, {query: "?size=256"}}},
	{http.MethodGet, statsPath, []ask{{query: "?range=7d"}, {query: "?tag=x"}, {query: "?range=nope"}}},
}

// wrongAsks are wrong at every address that reads this part of a request.
var wrongAsks = []ask{{query: "?nope=1"}, {query: "?a=%zz"}, {body: `{"nope": 1}`}, {body: "nonsense"},
	{body: strings.Repeat("a", maxBody+1)}}

// A route that is missing from the table would escape the checks below. The
// services limit a key only in which links it reaches: an admin's key would pass
// there for managing people. So no route may be about people or keys.
//
// The checks here cover the list and the addresses of one link, and
// TestTheOverviewCountsOnlyOwnLinks covers the overview. A new kind of route, such
// as a file of all links, needs its own check of whose links it reaches.
//
// Only the description needs no key. It is the same for everyone.
func TestAPIRoutesAreAllChecked(t *testing.T) {
	var registered, checked []string
	for _, r := range newSite(t, testBase).engine.Routes() {
		if strings.HasPrefix(r.Path, "/api/") && r.Method+" "+r.Path != "GET /api/openapi.yaml" {
			registered = append(registered, r.Method+" "+r.Path)
		}
	}
	const oneLinkPath = linksPath + "/:id"
	for _, r := range apiRoutes {
		checked = append(checked, r.method+" "+r.path)
		if r.path != linksPath && r.path != oneLinkPath && !strings.HasPrefix(r.path, oneLinkPath+"/") && r.path != statsPath {
			t.Errorf("%s is neither the list, nor about one link, nor the overview", r.path)
		}
	}
	slices.Sort(registered)
	slices.Sort(checked)
	if !slices.Equal(registered, checked) {
		t.Errorf("the API has the routes\n%q, but the table has\n%q", registered, checked)
	}
}

// stored is everything that a refused request must leave alone.
func (s *site) stored() (text string) {
	s.t.Helper()
	if err := s.pool.QueryRow(s.t.Context(), `SELECT concat_ws(E'\n',
		(SELECT string_agg(l::text, E'\n' ORDER BY id) FROM links l),
		(SELECT string_agg(u::text, E'\n' ORDER BY id) FROM users u),
		(SELECT string_agg((to_jsonb(k) - 'last_used_at')::text, E'\n' ORDER BY id) FROM api_keys k),
		(SELECT count(*) FROM audit_log))`).Scan(&text); err != nil {
		s.t.Fatal(err)
	}
	return text
}

func (s *site) wantUnchanged(before string) {
	s.t.Helper()
	if after := s.stored(); after != before {
		s.t.Errorf("the database changed from\n%s\nto\n%s", before, after)
	}
}

// linkID creates a link through the pages and returns its ID.
func (s *site) linkID(cookie *http.Cookie, values url.Values) string {
	s.t.Helper()
	return strings.TrimPrefix(s.addLink(cookie, values), "/app/links/")
}

// wantHidden checks that at every address, a link gives this key the same answer,
// headers included, as one that does not exist, whatever is sent, and that nothing
// changes.
func (s *site) wantHidden(whose, key, id string) {
	s.t.Helper()
	before := s.stored()
	for _, r := range apiRoutes {
		if !strings.Contains(r.path, ":id") {
			continue
		}
		for _, a := range slices.Concat(r.asks, wrongAsks) {
			answer := func(id string) string {
				res := s.api(r.method, strings.ReplaceAll(r.path, ":id", id)+a.query, key, a.body)
				return fmt.Sprint(res.StatusCode, " ", body(s.t, res), " ", res.Header)
			}
			what := fmt.Sprintf("%s, link %s: %s %s%s %.30s", whose, id, r.method, r.path, a.query, a.body)
			unknown := answer("999999")
			if !strings.HasPrefix(unknown, `404 {"error":{"code":"not_found"`) {
				s.t.Errorf("%s: a link that does not exist gives %s", what, unknown)
			}
			if got := answer(id); got != unknown {
				s.t.Errorf("%s: got %s, but a link that does not exist gives %s", what, got, unknown)
			}
		}
	}
	s.wantUnchanged(before)
}

func TestKeysReachNobodyElsesLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	people := []struct {
		name   string
		cookie *http.Cookie
	}{
		{"an admin", admin},
		{"a user", s.addUser(admin, "member@example.com", "user")},
		{"another admin", s.addUser(admin, "other@example.com", "admin")},
	}
	var linksOf [3][]string
	for i, p := range people {
		linksOf[i] = []string{s.linkID(p.cookie, url.Values{"title": {"Before"}, "password": {"open sesame"}}), s.linkID(p.cookie, url.Values{})}
	}
	// An admin may switch this one on, but not with a key.
	held := "/app/links/" + linksOf[1][1]
	wantRedirect(t, "hold", s.post(held+"/disable", url.Values{"back": {held}}, admin), held+"?done=disabled")

	for i, p := range people {
		key := s.newKey(p.cookie, keyValues("Script", "read-write", ""))
		for other := range people {
			if other != i {
				for _, id := range linksOf[other] {
					s.wantHidden(p.name, key, id)
				}
			}
		}
		// The same requests work with one's own link, so the link is what stopped them.
		for _, r := range apiRoutes {
			id := s.linkID(p.cookie, url.Values{})
			path := strings.ReplaceAll(r.path, ":id", id) + r.asks[0].query
			if res := s.api(r.method, path, key, r.asks[0].body); res.StatusCode/100 != 2 {
				t.Errorf("%s: %s %s for their own link gives %d", p.name, r.method, r.path, res.StatusCode)
			}
		}
	}
}

func TestEveryAPIRouteAsksForAKey(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	id := s.linkID(admin, url.Values{})
	reading := s.newKey(admin, keyValues("Reader", "read", ""))
	before := s.stored()
	for _, r := range apiRoutes {
		what, path, sent := r.method+" "+r.path, strings.ReplaceAll(r.path, ":id", id)+r.asks[0].query, r.asks[0].body
		wantAPIError(t, what+" without a key", s.api(r.method, path, "", sent), 401, "invalid_key")
		wantAPIError(t, what+" with an unknown key", s.api(r.method, path, unknownKey, sent), 401, "invalid_key")
		req := s.apiRequest(r.method, path, "", sent)
		req.AddCookie(admin)
		wantAPIError(t, what+" with a session", s.do(req), 401, "invalid_key")
		if res := s.api(r.method, path, reading, sent); r.method == http.MethodGet {
			wantStatus(t, what+" with a key that may only read", res, 200)
		} else {
			wantAPIError(t, what+" with a key that may only read", res, 403, "read_only_key")
		}
	}
	s.wantUnchanged(before)
}

func TestAdminsListOnlyTheirOwnLinksWithAKey(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member, other := s.addUser(admin, "member@example.com", "user"), s.addUser(admin, "other@example.com", "admin")
	s.addLink(admin, url.Values{"slug": {"mine"}, "tags": {"shared"}})
	s.addLink(member, url.Values{"slug": {"members"}, "tags": {"shared"}})
	held := s.addLink(member, url.Values{"slug": {"members-held"}, "tags": {"shared"}})
	wantRedirect(t, "hold", s.post(held+"/disable", url.Values{"back": {held}}, admin), held+"?done=disabled")
	s.addLink(other, url.Values{"slug": {"others"}, "tags": {"shared"}})
	key, members := s.newKey(admin, keyValues("Script", "read", "")), s.newKey(member, keyValues("Script", "read", ""))

	list := func(what string, query url.Values, want ...string) {
		t.Helper()
		if got, next, _ := s.listed(key, query); !slices.Equal(got, want) || next != nil {
			t.Errorf("%s, %v: got %v and the cursor %v, want %v", what, query, got, next, want)
		}
	}
	above := cursorText(links.Mark{CreatedAt: time.Now().Add(time.Hour), ID: 999999})
	list("all", nil, "mine")
	list("all", url.Values{"tag": {"shared"}, "limit": {"100"}}, "mine")
	list("all", url.Values{"cursor": {above}}, "mine")
	list("another's", url.Values{"q": {"members"}})
	list("another's", url.Values{"status": {"disabled"}})
	for _, query := range []string{"?owner=all", "?owner=2", "?user_id=2", "?everyone=true"} {
		wantAPIError(t, query, s.api(http.MethodGet, linksPath+query, key, ""), 422, "invalid_fields")
	}

	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	list("with the moved links", nil, "members-held", "members", "mine")
	list("a moved link", url.Values{"status": {"disabled"}}, "members-held")
	linkIs(t, "a moved link", s.api(http.MethodGet, linksPath+"/3", key, ""), 200)
	wantAPIError(t, "the removed user", s.api(http.MethodGet, linksPath, members, ""), 401, "invalid_key")
}

// The clicks of each person differ in everything that the overview tells, so a
// click on someone else's link would show in every part of it.
func TestTheOverviewCountsOnlyOwnLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member, other := s.addUser(admin, "member@example.com", "user"), s.addUser(admin, "other@example.com", "admin")
	s.addLink(admin, url.Values{"slug": {"admins"}, "tags": {"shared, admins"}})
	s.addLink(member, url.Values{"slug": {"members"}, "tags": {"shared, members"}})
	held := s.addLink(member, url.Values{"slug": {"members-held"}, "tags": {"shared"}})
	s.addLink(other, url.Values{"slug": {"others"}, "tags": {"shared"}})
	wantRedirect(t, "hold", s.post(held+"/disable", url.Values{"back": {held}}, admin), held+"?done=disabled")

	of := func(c stored, visitors ...byte) (clicks []stored) {
		for _, c.visitor = range visitors {
			clicks = append(clicks, c)
		}
		return clicks
	}
	s.addClicks("admins", of(stored{country: "DE", device: "desktop", browser: "Firefox", system: "Windows", site: "a.example.org"}, 1)...)
	members := stored{country: "FR", device: "mobile", browser: "Safari", system: "iOS", site: "m.example.org"}
	s.addClicks("members-held", of(members, 2, 3)...)
	members.qr = true
	s.addClicks("members", of(members, 4, 5, 6)...)
	s.addClicks("others", of(stored{country: "AT", device: "tablet", browser: "Edge", system: "Linux", site: "o.example.org"}, 7, 8, 9, 10)...)
	s.addClicks("admins", stored{bot: true})
	s.addClicks("members", stored{bot: true}, stored{bot: true})
	s.addClicks("others", stored{bot: true}, stored{bot: true}, stored{bot: true})

	read := func(cookie *http.Cookie) string { return s.newKey(cookie, keyValues("Report", "read", "")) }
	adminsKey, membersKey, othersKey := read(admin), read(member), read(other)
	const (
		admins       = "1 clicks, 1 visitors, 1 bots, 0 by QR code, 1 others, 1 over time: Germany 1, Desktop 1, Firefox 1, Windows 1, a.example.org 1; admins 1"
		theMembers   = "5 clicks, 5 visitors, 2 bots, 3 by QR code, 2 others, 5 over time: France 5, Mobile 5, Safari 5, iOS 5, m.example.org 5; members 3, members-held 2"
		theOthers    = "4 clicks, 4 visitors, 3 bots, 0 by QR code, 4 others, 4 over time: Austria 4, Tablet 4, Edge 4, Linux 4, o.example.org 4; others 4"
		withTheMoved = "6 clicks, 6 visitors, 3 bots, 3 by QR code, 3 others, 6 over time: France 5, Germany 1, Mobile 5, Desktop 1, Safari 5, Firefox 1, " +
			"iOS 5, Windows 1, m.example.org 5, a.example.org 1; members 3, members-held 2, admins 1"
		nothing = "0 clicks, 0 visitors, 0 bots, 0 by QR code, 0 others, 0 over time: ; "
	)
	counts := func(what, key, query, sent, want string) {
		t.Helper()
		f, _ := overviewOf(t, what+query, s.api(http.MethodGet, statsPath+query, key, sent))
		var overTime int64
		for _, p := range f.OverTime.Values {
			overTime += p.Clicks
		}
		var entries, top []string
		for _, e := range slices.Concat(f.Countries, f.Devices, f.Browsers, f.Systems, f.Sites) {
			entries = append(entries, fmt.Sprint(e.Name, " ", e.Clicks))
		}
		for _, l := range f.TopLinks {
			top = append(top, fmt.Sprint(l.Slug, " ", l.Clicks))
			linkIs(t, what+query+": "+l.Slug, s.api(http.MethodGet, fmt.Sprint(linksPath, "/", l.ID), key, ""), 200)
		}
		if got := fmt.Sprintf("%d clicks, %d visitors, %d bots, %d by QR code, %d others, %d over time: %s; %s", f.Clicks, f.Visitors,
			f.Bots, f.FromQR, f.Others, overTime, strings.Join(entries, ", "), strings.Join(top, ", ")); got != want {
			t.Errorf("%s%s: got\n%s, want\n%s", what, query, got, want)
		}
	}
	all := func(what, key, want string) {
		t.Helper()
		for _, query := range []string{"", "?range=7d", "?range=24h", "?tag=shared", "?tag=Shared&range=90d"} {
			counts(what, key, query, "", want)
		}
		// A body is not read, so it cannot choose an owner either.
		counts(what+" with a body", key, "", `{"owner": "all", "user_id": 2}`, want)
		for _, query := range []string{"?owner=all", "?owner=1", "?owner=2", "?owner=3&tag=shared", "?owner_id=2", "?user_id=2", "?everyone=true"} {
			wantAPIError(t, what+query, s.api(http.MethodGet, statsPath+query, key, ""), 422, "invalid_fields")
		}
	}
	all("an admin", adminsKey, admins)
	all("a user", membersKey, theMembers)
	all("another admin", othersKey, theOthers)
	counts("an admin, another's tag", adminsKey, "?tag=members", "", nothing)
	counts("a user, another's tag", membersKey, "?tag=admins", "", nothing)

	wantRedirect(t, "make an admin", s.post("/app/users/2", userValues("Someone", "member@example.com", "admin"), admin), "/app/users?done=saved")
	all("a user who became an admin", membersKey, theMembers)

	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	all("an admin with the moved links", adminsKey, withTheMoved)
	counts("an admin, the tag of a moved link", adminsKey, "?tag=members", "",
		"3 clicks, 3 visitors, 2 bots, 3 by QR code, 0 others, 3 over time: France 3, Mobile 3, Safari 3, iOS 3, m.example.org 3; members 3")
	all("another admin after the move", othersKey, theOthers)
	wantAPIError(t, "the removed user", s.api(http.MethodGet, statsPath, membersKey, ""), 401, "invalid_key")
}

func TestKeysOpenNothingInTheDashboard(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.linkID(admin, url.Values{})
	key := s.newKey(admin, keyValues("Script", "read-write", ""))
	before, found := s.stored(), 0
	for _, r := range s.engine.Routes() {
		if r.Path != "/app" && !strings.HasPrefix(r.Path, "/app/") {
			continue
		}
		found++
		path, to := strings.ReplaceAll(r.Path, ":id", "1"), "/login"
		if r.Method == http.MethodGet {
			to += "?next=" + url.QueryEscape(path)
		}
		req := s.postRequest(path, nil)
		req.Method = r.Method
		req.Header.Set("Authorization", "Bearer "+key)
		wantRedirect(t, r.Method+" "+r.Path, s.do(req), to)
	}
	if found == 0 {
		t.Error("the dashboard has no routes")
	}
	s.wantUnchanged(before)
}

func TestARoleDoesNotChangeWhatAKeyReaches(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	mine := s.linkID(admin, url.Values{"slug": {"mine"}})
	for _, role := range []string{"user", "admin"} {
		email, slug := "the-"+role+"@example.com", "of-the-"+role
		person := s.addUser(admin, email, role)
		id := s.linkID(person, url.Values{"slug": {slug}})
		key := s.newKey(person, keyValues("Script", "read-write", ""))
		userID := s.count("SELECT max(id) FROM users")
		var first string
		for _, now := range []string{role, "admin", "user", "admin"} {
			wantRedirect(t, "change the role", s.post(fmt.Sprintf("/app/users/%d", userID), userValues("Someone", email, now), admin),
				"/app/users?done=saved")
			what := role + " who is now " + now
			s.wantHidden(what, key, mine)
			_, own := linkIs(t, what, s.api(http.MethodGet, linksPath+"/"+id, key, ""), 200)
			slugs, _, list := s.listed(key, nil)
			if first == "" {
				first = own + list
			}
			if !slices.Equal(slugs, []string{slug}) || own+list != first {
				t.Errorf("%s: gets %s and the list %s", what, own, list)
			}
		}
	}
}
