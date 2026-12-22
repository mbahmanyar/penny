package web

import (
	"bytes"
	"image/png"
	"net/http"
	"net/url"
	"testing"
)

func TestLinkPage(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"summer-sale"}, "tags": {"spring"}, "utm_source": {"news"}})
	page := body(t, s.get(path+"?done=created", admin))
	wantOnPage(t, "link page", page, "ready to share", `data-copy="https://links.example.com/summer-sale"`, "spring",
		target+"?utm_source=news", `src="`+path+`/qr"`, `alt="QR code for https://links.example.com/summer-sale?src=qr"`,
		`href="`+path+`/qr?format=png&amp;size=256&amp;download=1"`, `href="`+path+`/qr?format=png&amp;size=1024&amp;download=1"`,
		`href="`+path+`/qr?download=1"`, `href="`+path+`/edit"`, `action="`+path+`/disable"`,
		`name="back" value="`+path+`"`, `href="`+path+`/delete"`)
	wantNotOnPage(t, "link page", page, "Do not print")
	wantOnPage(t, "list", body(t, s.get("/app", admin)), `href="`+path+`"`)

	wantRedirect(t, "save", s.post(path, url.Values{"destination": {target}}, admin), path+"?done=saved")
	wantOnPage(t, "saved", body(t, s.get(path+"?done=saved", admin)), "The changes are saved")
	wantRedirect(t, "disable from the page", s.post(path+"/disable", url.Values{"back": {path}}, admin), path+"?done=disabled")
	wantOnPage(t, "disabled", body(t, s.get(path, admin)), `action="`+path+`/enable"`, "Disabled")

	form := body(t, s.get(path+"/edit", admin))
	wantOnPage(t, "edit form", form, `href="`+path+`"`, "Back to link")
	wantNotOnPage(t, "edit form", form, "data-copy", "/disable", "/delete")
	wantOnPage(t, "delete page", body(t, s.get(path+"/delete", admin)), `href="`+path+`"`)
}

func TestQRCodes(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	path := s.addLink(admin, url.Values{"slug": {"summer-sale"}})

	res := s.get(path+"/qr", admin)
	wantStatus(t, "svg", res, 200)
	if got := res.Header.Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("svg: Content-Type %q", got)
	}
	if res.Header.Get("Content-Disposition") != "" || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("svg: headers %v", res.Header)
	}
	wantOnPage(t, "svg", body(t, res), "<svg", `viewBox="0 0 `)

	for size, name := range map[string]string{"256": "summer-sale-qr-256.png", "512": "summer-sale-qr-512.png", "1024": "summer-sale-qr-1024.png", "": "summer-sale-qr-512.png"} {
		query := "?format=png&download=1"
		if size != "" {
			query += "&size=" + size
		}
		res := s.get(path+"/qr"+query, admin)
		wantStatus(t, "png "+size, res, 200)
		if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="`+name+`"` || res.Header.Get("Content-Type") != "image/png" {
			t.Errorf("png %s: %q, %q", size, got, res.Header.Get("Content-Type"))
		}
		img, err := png.Decode(bytes.NewReader([]byte(body(t, res))))
		if want := map[string]int{"256": 256, "1024": 1024, "": 512}[size]; err != nil || (want != 0 && img.Bounds().Dx() != want) {
			t.Errorf("png %s: %v", size, err)
		}
	}
	if got := s.get(path+"/qr?download=1", admin).Header.Get("Content-Disposition"); got != `attachment; filename="summer-sale-qr.svg"` {
		t.Errorf("svg download: %q", got)
	}
	for _, query := range []string{"?format=gif", "?format=png&size=300", "?format=svg&size=256", "?size=abc"} {
		wantStatus(t, "qr"+query, s.get(path+"/qr"+query, admin), 404)
	}
}

func TestQRCodesOfOtherPeoplesLinks(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	deleted := s.addLink(admin, url.Values{"slug": {"gone"}})
	s.post(deleted+"/delete", nil, admin)

	for _, action := range []string{"", "/qr", "/qr?format=png"} {
		theirs, unknown := s.get(path+action, member), s.get("/app/links/99"+action, member)
		wantStatus(t, "theirs"+action, theirs, 404)
		if body(t, theirs) != body(t, unknown) {
			t.Errorf("%s: the two pages differ", action)
		}
		wantStatus(t, "deleted"+action, s.get(deleted+action, admin), 404)
		wantStatus(t, "signed out"+action, s.get(path+action), http.StatusSeeOther)
	}
	other := s.addLink(member, url.Values{"slug": {"theirs"}})
	page := body(t, s.get(other, admin))
	wantOnPage(t, "admin", page, "Only Someone can change this link.", "QR code for https://links.example.com/theirs?src=qr")
	wantStatus(t, "admin qr", s.get(other+"/qr", admin), 200)
}

func TestPrintWarningOnTheLinkPage(t *testing.T) {
	s, admin := newReadySite(t, "http://localhost:8080")
	path := s.addLink(admin, url.Values{"slug": {"sale"}})
	page := body(t, s.get(path, admin))
	wantOnPage(t, "local address", page, "Do not print", `href="`+path+`/qr?format=png&amp;size=512&amp;download=1"`)
}
