package web

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"penny/internal/config"
)

var testProxy = config.Proxy{Header: "X-Forwarded-For", Trusted: []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8:ffff::/48"),
}}

func TestVisitorAddress(t *testing.T) {
	for name, tc := range map[string]struct {
		connection string
		values     []string
		want       string
	}{
		"forged, from an untrusted address": {"203.0.113.77:1", []string{"198.51.100.1"}, "203.0.113.77"},
		"single value":                      {"192.0.2.1:1", []string{"198.51.100.1"}, "198.51.100.1"},
		"list with a forged start":          {"192.0.2.1:1", []string{"10.9.9.9, 198.51.100.1, 192.0.2.7"}, "198.51.100.1"},
		"repeated header":                   {"192.0.2.1:1", []string{"10.9.9.9", "198.51.100.1"}, "198.51.100.1"},
		"only proxies":                      {"192.0.2.1:1", []string{"192.0.2.8, 192.0.2.7"}, "192.0.2.1"},
		"no header":                         {"192.0.2.1:1", nil, "192.0.2.1"},
		"not an address":                    {"192.0.2.1:1", []string{"198.51.100.1, unknown"}, "192.0.2.1"},
		"IPv6":                              {"[2001:db8:ffff::1]:1", []string{"2001:db8:1::5"}, "2001:db8:1::5"},
		"IPv4 inside IPv6":                  {"[::ffff:192.0.2.1]:1", []string{"::ffff:198.51.100.1"}, "198.51.100.1"},
	} {
		s := &Server{proxy: testProxy}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tc.connection
		r.Header["X-Forwarded-For"] = tc.values
		got, _ := s.visitorAddress(&gin.Context{Request: r})
		if got.String() != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
}

func TestForgedHeaderDoesNotAvoidTheLimit(t *testing.T) {
	s, _ := newReadySite(t, testBase)
	s.proxy = testProxy
	login := func(from, forwarded string) int {
		r := s.postRequest("/login", credentials("admin@example.com", "wrong password"))
		r.RemoteAddr = from
		r.Header.Set("X-Forwarded-For", forwarded)
		return s.doFrom(r).StatusCode
	}
	for i := range 5 {
		if got := login("203.0.113.77:1", "198.51.100."+string(rune('1'+i))); got != 422 {
			t.Fatalf("attempt %d: status %d", i+1, got)
		}
	}
	if got := login("203.0.113.77:1", "198.51.100.200"); got != 429 {
		t.Errorf("a new forged address avoided the limit: status %d", got)
	}
	if got := login("192.0.2.1:1", "198.51.100.201"); got != 422 {
		t.Errorf("another visitor behind the proxy: status %d", got)
	}
	if got := login("192.0.2.1:1", "203.0.113.77"); got != 429 {
		t.Errorf("the same visitor through the proxy: status %d", got)
	}
}

func TestUnusedForwardingHeaderWarnsOnce(t *testing.T) {
	const warning = `"level":"WARN"`
	for name, tc := range map[string]struct {
		proxy      config.Proxy
		connection string
		header     string
		want       int
	}{
		"nothing configured":       {config.Proxy{}, "192.0.2.1:1", "X-Forwarded-For", 1},
		"nothing configured, CDN":  {config.Proxy{}, "192.0.2.1:1", "CF-Connecting-IP", 1},
		"range does not match":     {testProxy, "172.30.0.1:1", "X-Forwarded-For", 1},
		"another header is in use": {testProxy, "192.0.2.1:1", "X-Real-IP", 1},
		"configured":               {testProxy, "192.0.2.1:1", "X-Forwarded-For", 0},
		"no proxy, no header":      {config.Proxy{}, "203.0.113.77:1", "", 0},
	} {
		s := newSite(t, testBase)
		s.proxy = tc.proxy
		for range 3 {
			r := httptest.NewRequest(http.MethodGet, "/setup", nil)
			r.Host = s.baseURL.Host
			r.RemoteAddr = tc.connection
			if tc.header != "" {
				r.Header.Set(tc.header, "198.51.100.1")
			}
			s.doFrom(r)
		}
		logs := s.logs.String()
		if n := strings.Count(logs, warning); n != tc.want {
			t.Errorf("%s: %d warnings, want %d", name, n, tc.want)
		}
		if strings.Contains(logs, "198.51.100.1") || strings.Contains(logs, "192.0.2.1") {
			t.Errorf("%s: the log contains an address", name)
		}
	}
}
