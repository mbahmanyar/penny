package web

import (
	"net/url"
	"path"
	"strings"
	"testing"
)

func TestSetPasswordLink(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	link := linkIn(t, s.post("/app/users", userValues("New", "new@example.com", "user"), admin))
	for range 3 { // a chat app may open it for a preview
		res := s.get(link)
		wantStatus(t, "open", res, 200)
		if !strings.Contains(body(t, res), "new@example.com") {
			t.Error("the page does not say whose password this is")
		}
	}
	wantStatus(t, "short password", s.post(link, url.Values{"password": {"short"}}), 422)
	wantRedirect(t, "save", s.post(link, url.Values{"password": {testPassword}}), "/app")

	for name, res := range map[string]int{
		"open again": s.get(link).StatusCode,
		"use again":  s.post(link, url.Values{"password": {testPassword}}).StatusCode,
		"unknown":    s.get("/set-password/nonsense").StatusCode,
	} {
		if res != 404 {
			t.Errorf("%s: status %d", name, res)
		}
	}
	if !strings.Contains(body(t, s.get(link)), "Ask your admin") {
		t.Error("the page does not say what to do")
	}

	newer := linkIn(t, s.post("/app/users/2/password-link", nil, admin))
	for _, l := range []string{link, newer} {
		if strings.Contains(s.logs.String(), path.Base(l)) {
			t.Error("the log contains a token")
		}
	}
	if !strings.Contains(s.logs.String(), `"route":"/set-password/:token"`) {
		t.Error("the log lacks the route")
	}
}
