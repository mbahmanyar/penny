package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

var linkPattern = regexp.MustCompile(regexp.QuoteMeta(testBase) + `(/set-password/[A-Za-z0-9_-]{43})`)

func userValues(name, email, role string) url.Values {
	return url.Values{"name": {name}, "email": {email}, "role": {role}}
}

// linkIn finds the path of the set-password link on a page.
func linkIn(t *testing.T, res *http.Response) string {
	t.Helper()
	wantStatus(t, "page with a link", res, 200)
	found := linkPattern.FindStringSubmatch(body(t, res))
	if found == nil {
		t.Fatal("no link on the page")
	}
	return found[1]
}

// addUser adds someone through the pages and returns their cookie.
func (s *site) addUser(admin *http.Cookie, email, role string) *http.Cookie {
	s.t.Helper()
	path := linkIn(s.t, s.post("/app/users", userValues("Someone", email, role), admin))
	res := s.post(path, url.Values{"password": {testPassword}})
	wantRedirect(s.t, "set password", res, "/app")
	return sessionCookie(s.t, res)
}

func TestAddUserThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	wantStatus(t, "form", s.get("/app/users/new", admin), 200)
	member := s.addUser(admin, "member@example.com", "user")
	page := body(t, s.get("/app/users", admin))
	for _, want := range []string{"member@example.com", "admin@example.com", "Active"} {
		if !strings.Contains(page, want) {
			t.Errorf("the list lacks %q", want)
		}
	}
	if strings.Contains(body(t, s.get("/app", member)), `href="/app/users"`) {
		t.Error("a user sees the link to user management")
	}

	res := s.post("/app/users", userValues("Again", "Member@example.com", "user"), admin)
	wantStatus(t, "duplicate email", res, 422)
	if page := body(t, res); !strings.Contains(page, "already uses this email") || !strings.Contains(page, `value="Again"`) {
		t.Error("the problem is not shown, or the form was cleared")
	}
}

func TestUserManagementIsHiddenFromUsers(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	for _, path := range []string{"/app/users", "/app/users/new", "/app/users/1/edit", "/app/users/1/remove"} {
		wantStatus(t, "GET "+path, s.get(path, member), 404)
	}
	for _, path := range []string{"/app/users", "/app/users/1", "/app/users/1/password-link",
		"/app/users/1/deactivate", "/app/users/1/reactivate", "/app/users/1/remove"} {
		wantStatus(t, "POST "+path, s.post(path, userValues("X", "x@example.com", "admin"), member), 404)
	}
	if n := s.count("SELECT count(*) FROM users WHERE deactivated_at IS NULL"); n != 2 {
		t.Errorf("%d users", n)
	}
	if n := s.count("SELECT count(*) FROM users WHERE role = 'admin' AND email = 'admin@example.com'"); n != 1 {
		t.Error("the admin was changed")
	}
}

func TestEditUserThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addUser(admin, "tpyo@example.com", "user")
	if page := body(t, s.get("/app/users/2/edit", admin)); !strings.Contains(page, `value="tpyo@example.com"`) {
		t.Error("the form is empty")
	}
	wantRedirect(t, "save", s.post("/app/users/2", userValues("Fixed", "typo@example.com", "user"), admin), "/app/users?done=saved")
	wantRedirect(t, "new email", s.post("/login", credentials("typo@example.com", testPassword)), "/app")
	wantStatus(t, "old email", s.post("/login", credentials("tpyo@example.com", testPassword)), 422)
	wantStatus(t, "bad email", s.post("/app/users/2", userValues("Fixed", "nope", "user"), admin), 422)
	for _, id := range []string{"99", "abc", "-1", "99999999999999999999"} {
		wantStatus(t, "user "+id, s.get("/app/users/"+id+"/edit", admin), 404)
	}
}

func TestPagesSayWhichPasswordLinksStop(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	s.addUser(admin, "member@example.com", "user")
	s.addUser(admin, "other@example.com", "admin")
	const (
		email      = "Changing the email cancels an open set-password link. Create a new one afterwards."
		demote     = "If this person stops being an admin, everybody's open set-password links stop working."
		deactivate = "This person is an admin, so deactivating or removing the account also stops everybody's open set-password links."
		remove     = "This person is an admin, so everybody's open set-password links stop working too."
	)
	wantNotOnPage(t, "a new user", body(t, s.get("/app/users/new", admin)), email, "everybody's")
	page := body(t, s.get("/app/users/2/edit", admin))
	wantOnPage(t, "a user", page, email, "An open set-password link stops working for good; create a new one after reactivating.")
	wantNotOnPage(t, "a user", page, "everybody's")
	wantNotOnPage(t, "removing a user", body(t, s.get("/app/users/2/remove", admin)), "everybody's")
	wantOnPage(t, "an admin", body(t, s.get("/app/users/3/edit", admin)), email, demote, deactivate)
	wantOnPage(t, "removing an admin", body(t, s.get("/app/users/3/remove", admin)), remove)

	wantRedirect(t, "deactivate the user", s.post("/app/users/2/deactivate", nil, admin), "/app/users?done=deactivated")
	wantOnPage(t, "a deactivated user", body(t, s.get("/app/users/2/edit", admin)),
		"An earlier set-password link does not, so create a new one if this person needs it.")

	invited := linkIn(t, s.post("/app/users", userValues("New", "new@example.com", "user"), admin))
	wantStatus(t, "an invitation", s.get(invited), 200)
	wantRedirect(t, "deactivate the admin", s.post("/app/users/3/deactivate", nil, admin), "/app/users?done=deactivated")
	res := s.get(invited)
	wantStatus(t, "the invitation afterwards", res, 404)
	wantOnPage(t, "the invitation afterwards", body(t, res), "cancelled", "Ask your admin for a new link.")
	wantOnPage(t, "a deactivated admin", body(t, s.get("/app/users/3/edit", admin)), "everybody's open set-password links")
}
