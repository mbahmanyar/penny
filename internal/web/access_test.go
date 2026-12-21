package web

import (
	"strings"
	"testing"
)

func TestDeactivateReactivateAndRemove(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")

	wantRedirect(t, "deactivate", s.post("/app/users/2/deactivate", nil, admin), "/app/users?done=deactivated")
	wantRedirect(t, "the next request", s.get("/app", member), "/login?next=%2Fapp")
	wantStatus(t, "login", s.post("/login", credentials("member@example.com", testPassword)), 422)
	wantStatus(t, "link for a deactivated user", s.post("/app/users/2/password-link", nil, admin), 409)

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
