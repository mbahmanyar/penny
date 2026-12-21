package web

import (
	"strings"
	"testing"
)

// The failing case is in TestDatabaseFailureShowsAPlainPage.
func TestHealth(t *testing.T) {
	s := newSite(t, testBase)
	res := s.get("/healthz")
	wantStatus(t, "/healthz", res, 200)
	if got := body(t, res); got != "ok" {
		t.Errorf("body = %q", got)
	}
	if strings.Contains(s.logs.String(), healthPath) {
		t.Error("a healthy check fills the log")
	}
}
