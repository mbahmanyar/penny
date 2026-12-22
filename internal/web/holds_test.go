package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestAdminHoldsALink(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(member, url.Values{"slug": {"theirs"}})
	other := s.addLink(member, url.Values{"slug": {"other"}})
	mine := s.addLink(admin, url.Values{"slug": {"mine"}})

	page := body(t, s.get(path, admin))
	wantOnPage(t, "their link", page, `name="reason"`, `maxlength="200"`, "Reason (optional)", "Shown to Someone.")
	wantNotOnPage(t, "own link", body(t, s.get(mine, admin)), `name="reason"`)
	wantNotOnPage(t, "the owner's page", body(t, s.get(path, member)), `name="reason"`)

	wantRedirect(t, "hold", s.post(path+"/disable", url.Values{"back": {path}, "reason": {"<b>Old offer</b>"}}, admin),
		path+"?done=disabled")
	wantStatus(t, "visitors", s.get("/theirs"), http.StatusGone)

	page = body(t, s.get(path, member))
	wantOnPage(t, "held, owner", page, "Bita switched this link off on ", "&lt;b&gt;Old offer&lt;/b&gt;", path+"/edit",
		path+"/delete")
	wantNotOnPage(t, "held, owner", page, "<b>Old offer", path+"/enable")
	if !regexp.MustCompile(`switched this link off on \d{1,2} \w{3} \d{4}, \d{2}:\d{2}`).MatchString(page) {
		t.Error("the owner's page lacks when the link was held")
	}
	page = body(t, s.get("/app", member))
	wantOnPage(t, "held, owner's list", page, "Off by admin", "/app/links/2/disable")
	wantNotOnPage(t, "held, owner's list", page, "/app/links/1/enable")

	res := s.post(path+"/enable", url.Values{"back": {path}}, member)
	wantStatus(t, "enable by the owner", res, 403)
	wantOnPage(t, "enable by the owner", body(t, res), "Bita switched this link off on ", "Ask an admin to switch it on.",
		`href="`+path+`"`)
	wantStatus(t, "still off", s.get("/theirs"), http.StatusGone)

	page = body(t, s.get("/app?owner=all", admin))
	wantOnPage(t, "held, admin's list", page, "Off by admin", "/app/links/1/enable")
	wantOnPage(t, "held, admin's page", body(t, s.get(path, admin)), "Bita switched this link off on ", path+"/enable")

	res = s.post(other+"/disable", url.Values{"back": {other}, "reason": {strings.Repeat("a", 201)}}, admin)
	wantStatus(t, "long reason", res, http.StatusUnprocessableEntity)
	wantOnPage(t, "long reason", body(t, res), "Use at most 200 characters.", `name="reason"`)
	wantRedirect(t, "not held", s.get("/other"), target)

	wantRedirect(t, "one click", s.post(other+"/disable", url.Values{"back": {"/app?owner=all"}}, admin),
		"/app?done=disabled&owner=all")
	page = body(t, s.get(other, member))
	wantOnPage(t, "held without a reason", page, "Bita switched this link off on ")
	if n := s.count("SELECT count(*) FROM links WHERE held_at IS NOT NULL AND held_reason = ''"); n != 1 {
		t.Error("the list's disable did not hold the link without a reason")
	}

	wantRedirect(t, "enable", s.post(path+"/enable", url.Values{"back": {path}}, admin), path+"?done=enabled")
	wantRedirect(t, "works again", s.get("/theirs"), target)
	wantNotOnPage(t, "after enabling", body(t, s.get(path, member)), "switched this link off", "Old offer")

	if strings.Contains(s.logs.String(), "Old offer") {
		t.Error("the reason is in the logs")
	}
	if n := s.count("SELECT count(*) FROM audit_log a WHERE a::text LIKE '%Old offer%'"); n != 0 {
		t.Error("the reason is in the audit log")
	}
}
