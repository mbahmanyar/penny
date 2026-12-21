package web

import (
	"strings"
	"testing"
)

func TestStaticFiles(t *testing.T) {
	s := newSite(t, testBase)
	address := s.assets.url("app.css")
	res := s.get(address)
	wantStatus(t, address, res, 200)
	if got := res.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := res.Header.Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if !strings.Contains(body(t, s.get("/setup")), address) {
		t.Error("pages do not link to the current version")
	}
	if got := s.get("/static/app.css?v=old").Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("old version: Cache-Control = %q", got)
	}
}

func TestEveryStaticFileHasAType(t *testing.T) {
	assets, err := loadAssets()
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range assets.byName {
		if file.contentType == "" {
			t.Errorf("%s has no content type", name)
		}
	}
}

func TestUnknownStaticFile(t *testing.T) {
	s := newSite(t, testBase)
	for _, path := range []string{"/static/", "/static/nope.css", "/static/../server.go"} {
		wantStatus(t, path, s.get(path), 404)
	}
}
