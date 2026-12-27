package web

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/analytics"
	"penny/internal/db/dbtest"
	"penny/internal/links"
	"penny/internal/users"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

const (
	testBase     = "https://links.example.com"
	testPassword = "correct horse battery"
	visitor      = "203.0.113.77"
)

type site struct {
	*Server
	t          *testing.T
	pool       *pgxpool.Pool
	logs       *bytes.Buffer
	setupToken string
}

// newSite starts Penny without an admin.
func newSite(t *testing.T, base string) *site {
	t.Helper()
	pool := dbtest.Pool(t)
	return newSiteOn(t, base, pool)
}

func newSiteOn(t *testing.T, base string, pool *pgxpool.Pool) *site {
	t.Helper()
	return newSiteIn(t, base, pool, time.UTC)
}

// newSiteIn starts Penny with an instance time zone.
func newSiteIn(t *testing.T, base string, pool *pgxpool.Pool, zone *time.Location) *site {
	t.Helper()
	return newSiteWith(t, base, pool, zone, plenty)
}

// plenty is a limit on requests that no test reaches by accident: many of them
// send far more with one key than a program normally may.
const plenty = 1_000_000

// newSiteWith also sets how many requests a key may make in a minute.
func newSiteWith(t *testing.T, base string, pool *pgxpool.Pool, zone *time.Location, apiRateLimit int) *site {
	t.Helper()
	baseURL, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	service := users.NewService(pool, zone)
	token, err := service.PrepareSetup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	recorder := analytics.NewRecorder(pool, baseURL.Hostname(), zone, log)
	t.Cleanup(func() { stopRecorder(recorder) })
	linkService := links.NewService(pool, baseURL.Hostname(), zone)
	server, err := New(Options{BaseURL: baseURL, Users: service, Links: linkService, Recorder: recorder,
		Analytics: analytics.NewService(pool, linkService, zone), TimeZone: zone, Ping: pool.Ping, Log: log,
		APIRateLimit: apiRateLimit})
	if err != nil {
		t.Fatal(err)
	}
	return &site{Server: server, t: t, pool: pool, logs: logs, setupToken: token}
}

// newReadySite starts Penny with an admin, and returns the admin's cookie.
func newReadySite(t *testing.T, base string) (*site, *http.Cookie) {
	t.Helper()
	s := newSite(t, base)
	res := s.post("/setup", s.setupValues())
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("setup: status %d", res.StatusCode)
	}
	return s, sessionCookie(t, res)
}

func (s *site) setupValues() url.Values {
	return url.Values{"token": {s.setupToken}, "name": {"Bita"}, "email": {"admin@example.com"}, "password": {testPassword}}
}

func sessionCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if strings.HasSuffix(c.Name, "penny_session") {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func (s *site) do(r *http.Request) *http.Response {
	r.RemoteAddr = visitor + ":4242"
	return s.doFrom(r)
}

// doFrom keeps the request's own address.
func (s *site) doFrom(r *http.Request) *http.Response {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Result()
}

func (s *site) getRequest(path string, cookies ...*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = s.baseURL.Host
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func (s *site) get(path string, cookies ...*http.Cookie) *http.Response {
	return s.do(s.getRequest(path, cookies...))
}

func (s *site) postRequest(path string, values url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	r.Host = s.baseURL.Host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func (s *site) post(path string, values url.Values, cookies ...*http.Cookie) *http.Response {
	r := s.postRequest(path, values)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return s.do(r)
}

func (s *site) count(query string) int {
	s.t.Helper()
	var n int
	if err := s.pool.QueryRow(s.t.Context(), query).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantStatus(t *testing.T, what string, res *http.Response, want int) {
	t.Helper()
	if res.StatusCode != want {
		t.Errorf("%s: status %d, want %d", what, res.StatusCode, want)
	}
}

func wantRedirect(t *testing.T, what string, res *http.Response, to string) {
	t.Helper()
	if got := res.Header.Get("Location"); got != to || res.StatusCode/100 != 3 {
		t.Errorf("%s: status %d to %q, want a redirect to %q", what, res.StatusCode, got, to)
	}
}
