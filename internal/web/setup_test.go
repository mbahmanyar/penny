package web

import (
	"strings"
	"testing"
)

func TestEveryPageLeadsToSetupUntilThereIsAnAdmin(t *testing.T) {
	s := newSite(t, testBase)
	for _, path := range []string{"/", "/app", "/app/users", "/login", "/nope"} {
		wantRedirect(t, path, s.get(path), "/setup")
	}
	wantRedirect(t, "a form", s.post("/login", nil), "/setup")
	wantStatus(t, "/setup", s.get("/setup"), 200)
}

func TestSetupShowsProblemsAndKeepsWhatWasTyped(t *testing.T) {
	s := newSite(t, testBase)
	values := s.setupValues()
	values.Set("token", "wrong")
	values.Set("name", `Bita "<b>"`)
	res := s.post("/setup", values)
	wantStatus(t, "wrong token", res, 422)
	page := body(t, res)
	if !strings.Contains(page, "This setup token is not valid") || !strings.Contains(page, `aria-invalid="true"`) {
		t.Error("the problem is not shown")
	}
	if !strings.Contains(page, `value="Bita &#34;&lt;b&gt;&#34;"`) {
		t.Error("the name was not kept, or not escaped")
	}
	if strings.Contains(page, testPassword) {
		t.Error("the password was sent back")
	}
	if n := s.count("SELECT count(*) FROM users"); n != 0 {
		t.Error("an account was created")
	}
}

func TestSetupSignsInAndThenCloses(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	if page := body(t, s.get("/app", cookie)); !strings.Contains(page, "Welcome, Bita") {
		t.Errorf("start page = %s", page)
	}
	wantRedirect(t, "/", s.get("/", cookie), "/app")
	wantStatus(t, "GET /setup", s.get("/setup"), 404)
	wantStatus(t, "POST /setup", s.post("/setup", s.setupValues()), 404)
	if n := s.count("SELECT count(*) FROM users"); n != 1 {
		t.Errorf("%d users", n)
	}
}
