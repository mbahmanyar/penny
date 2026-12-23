package web

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDeactivateReactivateAndRemove(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")

	wantOnPage(t, "an active user", body(t, s.get("/app/users/2/edit", admin)),
		"Deactivating logs this person out and stops their API keys at once, and can be undone.")
	wantRedirect(t, "deactivate", s.post("/app/users/2/deactivate", nil, admin), "/app/users?done=deactivated")
	wantRedirect(t, "the next request", s.get("/app", member), "/login?next=%2Fapp")
	wantStatus(t, "login", s.post("/login", credentials("member@example.com", testPassword)), 422)
	wantStatus(t, "link for a deactivated user", s.post("/app/users/2/password-link", nil, admin), 409)
	wantOnPage(t, "a deactivated user", body(t, s.get("/app/users/2/edit", admin)),
		"This person cannot log in, and their API keys do not work.",
		"Their password and API keys work again once you reactivate the account.")

	wantRedirect(t, "reactivate", s.post("/app/users/2/reactivate", nil, admin), "/app/users?done=reactivated")
	wantRedirect(t, "login again", s.post("/login", credentials("member@example.com", testPassword)), "/app")

	if page := body(t, s.get("/app/users/2/remove", admin)); !strings.Contains(page, "member@example.com") {
		t.Error("the confirmation does not name the account")
	}
	if n := s.count("SELECT count(*) FROM users"); n != 2 {
		t.Error("opening the confirmation removed the user")
	}
	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	for _, action := range []string{"", "/deactivate", "/reactivate", "/remove", "/password-link"} {
		wantStatus(t, "removed user"+action, s.post("/app/users/2"+action, userValues("X", "x@example.com", "user"), admin), 404)
	}
}

func TestRoleAppliesToTheNextRequest(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	wantStatus(t, "as a user", s.get("/app/users", member), 404)
	wantRedirect(t, "promote", s.post("/app/users/2", userValues("M", "member@example.com", "admin"), admin), "/app/users?done=saved")
	wantStatus(t, "as an admin", s.get("/app/users", member), 200)
	wantStatus(t, "removing oneself", s.post("/app/users/2/remove", nil, member), 409)
}

func TestLastAdminIsProtectedWithAReason(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	for path, res := range map[string]int{
		"demote":     s.post("/app/users/1", userValues("B", "admin@example.com", "user"), admin).StatusCode,
		"deactivate": s.post("/app/users/1/deactivate", nil, admin).StatusCode,
	} {
		if res != 409 {
			t.Errorf("%s: status %d", path, res)
		}
	}
	if page := body(t, s.post("/app/users/1/remove", nil, admin)); !strings.Contains(page, "last active admin") {
		t.Error("the page does not say why")
	}
}

// siteWithClicks starts Penny with links and clicks of an admin (Bita, 1), a
// user (Sara, 2) and a deactivated user (Omid, 3). The links have the same IDs
// as their owners: admins, saras and omids.
func siteWithClicks(t *testing.T) (s *site, admin, sara *http.Cookie) {
	t.Helper()
	s, admin = newReadySite(t, testBase)
	sara = s.addUser(admin, "sara@example.com", "user")
	omid := s.addUser(admin, "omid@example.com", "user")
	s.post("/app/users/2", userValues("Sara", "sara@example.com", "user"), admin)
	s.post("/app/users/3", userValues("Omid", "omid@example.com", "user"), admin)
	s.addLink(admin, url.Values{"slug": {"admins"}, "tags": {"both, admins-tag"}})
	s.addLink(sara, url.Values{"slug": {"saras"}, "tags": {"both, saras-tag"}})
	s.addLink(omid, url.Values{"slug": {"omids"}, "tags": {"omids-tag"}})
	wantRedirect(t, "deactivate", s.post("/app/users/3/deactivate", nil, admin), "/app/users?done=deactivated")
	s.addClicks("admins", stored{country: "DE"}, stored{bot: true})
	s.addClicks("saras", stored{country: "FR", visitor: 1}, stored{country: "FR", visitor: 2}, stored{bot: true},
		stored{at: time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)})
	s.addClicks("omids", stored{country: "AT"}, stored{country: "AT"}, stored{country: "AT"})
	return s, admin, sara
}

// slugsIn returns the links that the lines of a file are about.
func slugsIn(file string) (slugs []string) {
	for _, m := range regexp.MustCompile(`,`+testBase+`/([a-z]+),`).FindAllStringSubmatch(file, -1) {
		slugs = append(slugs, m[1])
	}
	return slugs
}

func TestAdminsChooseWhoseFiguresTheySee(t *testing.T) {
	s, admin, _ := siteWithClicks(t)
	allTags := []string{"admins-tag", "both", "omids-tag", "saras-tag"}
	for _, tc := range []struct {
		query, selected, clicks string
		slugs, tags             []string // the slugs in the order of the file
		file                    string
	}{
		{"", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?range=30d"},
		{"?owner=", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?range=30d"},
		{"?owner=1", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?owner=1&range=30d"},
		{"?owner=all", "all", "6", []string{"admins", "omids", "saras"}, allTags, "?owner=all&range=30d"},
		{"?owner=2", "2", "2", []string{"saras"}, []string{"both", "saras-tag"}, "?owner=2&range=30d"},
		{"?owner=3", "3", "3", []string{"omids"}, []string{"omids-tag"}, "?owner=3&range=30d"}, // deactivated
		// Together with the range and the tag.
		{"?owner=all&range=7d&tag=both", "all", "3", []string{"admins", "saras"}, allTags, "?owner=all&range=7d&tag=both"},
		{"?owner=2&range=custom&from=2026-01-05&to=2026-01-06&tag=saras-tag", "2", "1", []string{"saras"}, []string{"both", "saras-tag"},
			"?from=2026-01-05&owner=2&range=custom&tag=saras-tag&to=2026-01-06"},
		{"?owner=2&tag=admins-tag", "2", "0", nil, []string{"admins-tag", "both", "saras-tag"}, "?owner=2&range=30d&tag=admins-tag"},
		// Someone unknown has no links.
		{"?owner=99", "99", "0", nil, nil, "?owner=99&range=30d"},
		{"?owner=-1", "-1", "0", nil, nil, "?owner=-1&range=30d"},
		// These are not set.
		{"?owner=x", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?range=30d"},
		{"?owner=2x", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?range=30d"},
		{"?owner=ALL", "", "1", []string{"admins"}, []string{"admins-tag", "both"}, "?range=30d"},
	} {
		res := s.get("/app/analytics"+tc.query, admin)
		wantStatus(t, tc.query, res, 200)
		page := body(t, res)
		if got := total(page, "Total clicks"); got != tc.clicks {
			t.Errorf("%s: %s clicks, want %s", tc.query, got, tc.clicks)
		}
		wantOwnerChoice(t, tc.query, page, tc.selected)
		if got := optionsOf(page, "tag"); !slices.Equal(slices.Sorted(slices.Values(got)), append([]string{""}, tc.tags...)) {
			t.Errorf("%s: the tags are %q, want %q", tc.query, got, tc.tags)
		}

		// Every top link leads to a page that the admin may open.
		tops := topLinks(page)
		if len(tops) != len(tc.slugs) {
			t.Errorf("%s: the top links lead to %v, want those of %v", tc.query, tops, tc.slugs)
		}
		for _, address := range tops {
			res := s.get(address, admin)
			wantStatus(t, address, res, 200)
			if got := total(body(t, res), "Total clicks"); got == "" || got == "0" {
				t.Errorf("%s shows %q clicks", address, got)
			}
		}

		address := fileLink(page)
		if address != "/app/analytics.csv"+tc.file {
			t.Errorf("%s: the file is at %q, want %q", tc.query, address, tc.file)
		}
		offered, asked := body(t, s.get(address, admin)), body(t, s.get("/app/analytics.csv"+tc.query, admin))
		if got := slugsIn(offered); !slices.Equal(got, tc.slugs) || asked != offered {
			t.Errorf("%s: the file has %v, want %v, and with the page's own query\n%s", tc.query, got, tc.slugs, asked)
		}
	}

	// A refused range keeps the choice, on the page and for the file.
	const refused = "?range=custom&from=2026-02-30&to=2026-03-01&tag=both&owner="
	for _, path := range []string{"/app/analytics", "/app/analytics.csv"} {
		for owner, tag := range map[string]string{"all": "omids-tag", "2": "saras-tag"} {
			res := s.get(path+refused+owner, admin)
			wantStatus(t, path+" of "+owner, res, 422)
			page := body(t, res)
			wantOwnerChoice(t, path, page, owner)
			wantOnPage(t, path, page, "Enter a day that exists", `<option value="both" selected>`, `<option value="`+tag+`">`)
		}
	}
}

// The list has the same choice. After a removal, an old address must not look
// like the admin's own links.
func TestOwnerChoiceOfTheList(t *testing.T) {
	s, admin, sara := siteWithClicks(t)
	for query, selected := range map[string]string{
		"": "", "?owner=1": "", "?owner=0": "", "?owner=x": "", "?owner=all": "all", "?owner=2": "2", "?owner=3": "3", "?owner=99": "99",
	} {
		wantOwnerChoice(t, "list"+query, body(t, s.get("/app"+query, admin)), selected)
	}
	wantNotOnPage(t, "a user", body(t, s.get("/app?owner=99", sara)), "Unknown person", `name="owner"`)

	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	for _, path := range []string{"/app", "/app/analytics"} {
		page := body(t, s.get(path+"?owner=2", admin))
		wantOnPage(t, path, page, `<option value="2" selected>Unknown person</option>`)
		wantNotOnPage(t, path, page, testBase+"/saras", testBase+"/admins")
	}
}

// optionsOf returns the values that a choice offers.
func optionsOf(page, name string) (values []string) {
	_, page, _ = strings.Cut(page, `<select id="`+name+`" name="`+name+`">`)
	page, _, _ = strings.Cut(page, "</select>")
	for _, m := range regexp.MustCompile(`<option value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		values = append(values, m[1])
	}
	return values
}

// wantOwnerChoice checks the choice of siteWithClicks for the admin. Without a
// selected option, a browser selects the first one, "My links". Someone unknown
// is only offered while they are selected.
func wantOwnerChoice(t *testing.T, what, page, selected string) {
	t.Helper()
	wantOnPage(t, what, page, `<label for="owner">Show</label>`, ">My links</option>", ">All links</option>", ">Sara</option>", ">Omid</option>")
	wantNotOnPage(t, what, page, ">Bita</option>")
	offered := []string{"", "all", "3", "2"}
	unknown := selected != "" && !slices.Contains(offered, selected)
	if unknown {
		offered = append(offered, selected)
	}
	if got := optionsOf(page, "owner"); !slices.Equal(got, offered) {
		t.Errorf("%s: the choice offers %q, want %q", what, got, offered)
	}
	if got := strings.Contains(page, `<option value="`+selected+`" selected>Unknown person</option>`); got != unknown || !unknown && strings.Contains(page, "Unknown person") {
		t.Errorf("%s: the page has an unknown person: %t, want %t", what, got, unknown)
	}
	for _, value := range []string{"", "all", "2", "3"} {
		if got := strings.Contains(page, `<option value="`+value+`" selected>`); got != (value != "" && value == selected) {
			t.Errorf("%s: %q is selected: %t", what, value, got)
		}
	}
}

// For a user, the owner in the address changes nothing at all.
func TestUsersCannotChooseWhoseFiguresTheySee(t *testing.T) {
	s, _, sara := siteWithClicks(t)
	for _, tc := range []struct {
		query, clicks string
		status        int
	}{
		{"?range=30d", "2", 200},
		{"?range=90d&tag=both", "2", 200},
		{"?range=custom&from=2026-01-05&to=2026-01-05", "1", 200},
		{"?range=30d&tag=omids-tag", "0", 200},
		{"?range=custom&from=2026-02-30", "", 422},
	} {
		res := s.get("/app/analytics"+tc.query, sara)
		wantStatus(t, tc.query, res, tc.status)
		own, ownFile := body(t, res), body(t, s.get("/app/analytics.csv"+tc.query, sara))
		if got := total(own, "Total clicks"); got != tc.clicks {
			t.Errorf("%s: %s clicks, want %s", tc.query, got, tc.clicks)
		}
		wantNotOnPage(t, tc.query, own, "owner", "My links", "All links", "Bita", "Omid", "/admins", "/omids", "admins-tag", ">Germany<", ">Austria<")
		wantNotOnPage(t, tc.query, ownFile, "Bita", "Omid", "/admins", "/omids", "admins-tag")
		for _, owner := range []string{"all", "1", "2", "3", "99", "x"} {
			query := tc.query + "&owner=" + owner
			for path, want := range map[string]string{"/app/analytics": own, "/app/analytics.csv": ownFile} {
				res := s.get(path+query, sara)
				wantStatus(t, path+query, res, tc.status)
				if got := body(t, res); got != want {
					t.Errorf("%s%s: the answer differs from that without an owner:\n%s", path, query, got)
				}
			}
		}
	}
}

func TestFiguresOfOtherPeoplesLinksLookUnknown(t *testing.T) {
	s, admin, sara := siteWithClicks(t)
	for _, action := range []string{"", "/clicks.csv"} {
		for _, query := range []string{"", "?range=7d", "?range=custom&from=2026-02-30", "?owner=all"} {
			unknown := s.get("/app/links/99"+action+query, sara)
			wantStatus(t, "unknown", unknown, 404)
			want := body(t, unknown)
			for _, link := range []string{"/app/links/1", "/app/links/3"} {
				res := s.get(link+action+query, sara)
				wantStatus(t, link+action+query, res, 404)
				if body(t, res) != want {
					t.Errorf("%s: the page is not that of an unknown link", link+action+query)
				}
			}
		}
	}

	res := s.get("/app/links/2?range=7d", admin)
	wantStatus(t, "an admin", res, 200)
	page := body(t, res)
	if got := total(page, "Total clicks"); got != "2" || fileLink(page) != "/app/links/2/clicks.csv?range=7d" {
		t.Errorf("an admin: %s clicks and a file at %q", got, fileLink(page))
	}
	if got := slugsIn(body(t, s.get("/app/links/2/clicks.csv?range=7d", admin))); !slices.Equal(got, []string{"saras"}) {
		t.Errorf("an admin: the file is about %v", got)
	}
}

func TestDeletePageWarnsAboutTheFigures(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	wantOnPage(t, "delete page", body(t, s.get(path+"/delete", admin)),
		"The link's figures disappear from all totals and files, also those of past days.",
		"To stop it for a while, disable the link instead. This keeps its figures.",
		"The short address stops working for good, also where it is printed or already shared. It can never be used again, and this cannot be undone.")
}
