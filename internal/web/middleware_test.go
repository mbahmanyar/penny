package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"penny/internal/db"
	"penny/internal/db/dbtest"
)

func TestSecurityHeaders(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	for path, res := range map[string]*http.Response{
		"/app": s.get("/app", cookie), "/nope": s.get("/nope"), "/app without a session": s.get("/app"),
	} {
		for name, want := range map[string]string{
			"Content-Security-Policy":   contentPolicy,
			"X-Content-Type-Options":    "nosniff",
			"Referrer-Policy":           "same-origin",
			"Cache-Control":             "private, no-store",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := res.Header.Get(name); got != want {
				t.Errorf("%s: %s = %q", path, name, got)
			}
		}
	}
}

func TestNoHSTSOnPlainHTTP(t *testing.T) {
	s := newSite(t, "http://localhost:8080")
	if got := s.get("/setup").Header.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestOnlyTheConfiguredHostAnswers(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	for host, want := range map[string]int{
		"links.example.com": 200, "LINKS.example.com": 200, "links.example.com:443": 200,
		"links.example.com:8080": 404, "other.example.com": 404, "203.0.113.5": 404,
	} {
		r := httptest.NewRequest(http.MethodGet, "/app", nil)
		r.Host = host
		r.AddCookie(cookie)
		wantStatus(t, host, s.do(r), want)
	}
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	r.Host = "127.0.0.1:8080"
	wantStatus(t, "health check on another host", s.do(r), 200)
}

func TestCrossOriginChangesAreRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		headers map[string]string
		want    int
	}{
		"same origin":               {map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": testBase}, 422},
		"origin only":               {map[string]string{"Origin": testBase}, 422},
		"other site":                {map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, 403},
		"other subdomain":           {map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://evil.example.com"}, 403},
		"other origin, old browser": {map[string]string{"Origin": "https://evil.example"}, 403},
		"hidden origin":             {map[string]string{"Origin": "null"}, 403},
	} {
		s := newSite(t, testBase)
		values := s.setupValues()
		values.Set("password", "short") // valid enough to reach the form, creates nothing
		r := s.postRequest("/setup", values)
		for k, v := range tc.headers {
			r.Header.Set(k, v)
		}
		wantStatus(t, name, s.do(r), tc.want)
	}
}

func TestLargeBodyIsRefused(t *testing.T) {
	s := newSite(t, testBase)
	values := s.setupValues()
	values.Set("name", strings.Repeat("a", maxBody))
	wantStatus(t, "64 KB form", s.post("/setup", values), http.StatusRequestEntityTooLarge)
	if n := s.count("SELECT count(*) FROM users"); n != 0 {
		t.Error("an account was created")
	}
}

func TestLogsHoldNothingPrivate(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	s.engine.GET("/panic/:token", func(*gin.Context) { panic("secret-panic") })
	s.engine.GET("/crash/:token", func(c *gin.Context) {
		var empty []string
		_ = empty[len(c.Param("token"))]
	})

	for _, path := range []string{"/panic/secret-path", "/crash/secret-path", "/missing/secret-path"} {
		r := httptest.NewRequest(http.MethodGet, path+"?q=secret-query", nil)
		r.Host = s.baseURL.Host
		r.Header.Set("X-Forwarded-For", "198.51.100.9")
		r.Header.Set("User-Agent", "secret-agent")
		r.AddCookie(cookie)
		res := s.do(r)
		if strings.HasPrefix(path, "/missing") {
			wantStatus(t, path, res, 404)
		} else {
			wantStatus(t, path, res, 500)
			if strings.Contains(body(t, res), "secret") {
				t.Errorf("%s: the page shows internal details", path)
			}
		}
	}
	s.post("/app", url.Values{"field": {"secret-value"}}, cookie)

	logs := s.logs.String()
	for _, private := range []string{
		visitor, "198.51.100.9", "secret-", cookie.Value, testPassword, s.setupToken, "admin@example.com",
	} {
		if strings.Contains(logs, private) {
			t.Errorf("the log contains %q", private)
		}
	}
	for _, expected := range []string{`"route":"/panic/:token"`, `"route":"unmatched"`, "index out of range", `"status":500`} {
		if !strings.Contains(logs, expected) {
			t.Errorf("the log lacks %s", expected)
		}
	}
}

func TestDatabaseFailureShowsAPlainPage(t *testing.T) {
	pool := dbtest.Empty(t)
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	s := newSiteOn(t, testBase, pool)
	pool.Close()
	res := s.get("/app")
	wantStatus(t, "/app", res, 500)
	page := body(t, res)
	if !strings.Contains(page, "Something went wrong") || strings.Contains(page, "pool") {
		t.Errorf("page = %s", page)
	}
	res = s.get("/healthz")
	wantStatus(t, "/healthz", res, 503)
	if got := body(t, res); got != "unavailable" {
		t.Errorf("health check says %q", got)
	}
}
