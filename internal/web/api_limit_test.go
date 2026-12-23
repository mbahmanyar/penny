package web

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"penny/internal/attempts"
	"penny/internal/db/dbtest"
)

// newLimitedSite starts Penny with an admin, a limit on requests and a clock that
// moves only when the test says so.
func newLimitedSite(t *testing.T, limit int) (s *site, admin *http.Cookie, advance func(time.Duration)) {
	t.Helper()
	s = newSiteWith(t, testBase, dbtest.Pool(t), time.UTC, limit)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.apiRequests = attempts.New(time.Minute, func() time.Time { return now })
	admin = sessionCookie(t, s.post("/setup", s.setupValues()))
	return s, admin, func(d time.Duration) { now = now.Add(d) }
}

// wantLimited checks the answer beyond the limit.
func wantLimited(t *testing.T, what string, res *http.Response, wait string) {
	t.Helper()
	if got := res.Header.Get("Retry-After"); got != wait {
		t.Errorf("%s: Retry-After is %q, want %q", what, got, wait)
	}
	wantAPIError(t, what, res, 429, "rate_limited")
}

func TestRequestsWithAKeyAreLimited(t *testing.T) {
	s, admin, advance := newLimitedSite(t, 5)
	key, other := s.newKey(admin, keyValues("Script", "read-write", "")), s.newKey(admin, keyValues("Other", "read-write", ""))
	for i := range 5 {
		res := s.api(http.MethodPost, linksPath, key, oneLink)
		wantStatus(t, "within the limit", res, 201)
		if got := res.Header.Get("Retry-After"); got != "" {
			t.Errorf("request %d: Retry-After is %q", i+1, got)
		}
		advance(10 * time.Second)
	}
	// The requests came after 0, 10, 20, 30 and 40 seconds; now it is 50.
	s.exec("UPDATE api_keys SET last_used_at = NULL")
	s.logs.Reset()
	before := s.stored()
	for _, r := range apiRoutes {
		path := strings.ReplaceAll(r.path, ":id", "1") + r.asks[0].query
		wantLimited(t, r.method+" "+r.path, s.api(r.method, path, key, r.asks[0].body), "10")
	}
	wantLimited(t, "a wrong request", s.api(http.MethodPost, linksPath+"?a=%zz", key, "nonsense"), "10")
	s.wantUnchanged(before)
	if n := s.count("SELECT count(*) FROM api_keys WHERE last_used_at IS NOT NULL"); n != 0 {
		t.Error("a refused request was noted as the last use")
	}
	logs := s.logs.String()
	if strings.Contains(logs, `"ERROR"`) || !strings.Contains(logs, `"status":429`) || !strings.Contains(logs, `"user_id":1`) {
		t.Errorf("log: %s", logs)
	}

	// Nobody else notices.
	wantStatus(t, "another key", s.api(http.MethodGet, linksPath, other, ""), 200)
	wantStatus(t, "the dashboard", s.get("/app", admin), 200)
	wantStatus(t, "a short link", s.visit(http.MethodGet, "links.example.com", "/"+s.slug(1)), 302)

	// The wait is in whole seconds, rounded up, and never 0.
	advance(9*time.Second - time.Millisecond)
	wantLimited(t, "a little more than a second before", s.api(http.MethodGet, linksPath, key, ""), "2")
	advance(time.Second)
	wantLimited(t, "a moment before", s.api(http.MethodGet, linksPath, key, ""), "1")
	advance(time.Millisecond)
	wantStatus(t, "after the wait", s.api(http.MethodGet, linksPath, key, ""), 200)
	wantLimited(t, "only one request was free again", s.api(http.MethodGet, linksPath, key, ""), "10")
}

// slug returns the slug of a link, which may be a random one.
func (s *site) slug(id int) (slug string) {
	s.t.Helper()
	if err := s.pool.QueryRow(s.t.Context(), "SELECT slug FROM links WHERE id = $1", id).Scan(&slug); err != nil {
		s.t.Fatal(err)
	}
	return slug
}

func TestWhatCountsTowardsTheLimit(t *testing.T) {
	s, admin, advance := newLimitedSite(t, 5)
	key, reading := s.newKey(admin, keyValues("Script", "read-write", "")), s.newKey(admin, keyValues("Reader", "read", ""))
	get := func(key string) *http.Response { return s.api(http.MethodGet, linksPath, key, "") }

	// Requests that fail for another reason count.
	wantAPIError(t, "no such link", s.api(http.MethodGet, linksPath+"/999999", key, ""), 404, "not_found")
	wantAPIError(t, "wrong fields", s.api(http.MethodPost, linksPath, key, `{}`), 422, "invalid_fields")
	wantAPIError(t, "a wrong parameter", s.api(http.MethodGet, linksPath+"?nope=1", key, ""), 422, "invalid_fields")
	wantAPIError(t, "nonsense", s.api(http.MethodPost, linksPath, key, "nonsense"), 400, "invalid_request")
	wantAPIError(t, "too much", s.api(http.MethodPost, linksPath, key, strings.Repeat("a", maxBody+1)), 413, "too_large")
	wantLimited(t, "after five failures", get(key), "60")
	for range 5 {
		wantAPIError(t, "may only read", s.api(http.MethodPost, linksPath, reading, oneLink), 403, "read_only_key")
	}
	// The limit comes before the right to write.
	wantLimited(t, "may only read, after five", s.api(http.MethodPost, linksPath, reading, oneLink), "60")

	// Refused requests do not count: whoever keeps trying gets through again.
	for range 59 {
		advance(time.Second)
		if res := get(key); res.StatusCode != 429 {
			t.Fatalf("within the minute: status %d", res.StatusCode)
		}
	}
	advance(time.Second)
	for range 5 {
		wantStatus(t, "a minute later", get(key), 200)
	}
	wantLimited(t, "the sixth a minute later", get(key), "60")

	// Neither do requests that never get as far as a key's own limit.
	advance(time.Minute)
	for range 10 {
		wantAPIError(t, "an unknown address", s.api(http.MethodGet, "/api/v1/nope", key, ""), 404, "not_found")
		wantAPIError(t, "an unknown method", s.api(http.MethodPut, linksPath, key, oneLink), 404, "not_found")
		wrongHost := s.apiRequest(http.MethodGet, linksPath, key, "")
		wrongHost.Host = "old.example.com"
		wantAPIError(t, "another host", s.do(wrongHost), 404, "not_found")
		wantAPIError(t, "no key", get(""), 401, "invalid_key")
		wantAPIError(t, "an unknown key", get(unknownKey), 401, "invalid_key")
	}
	for range 5 {
		wantStatus(t, "after requests that do not count", get(key), 200)
	}
	s.exec("UPDATE api_keys SET revoked_at = now() WHERE name = 'Script'")
	wantAPIError(t, "a revoked key beyond its limit", get(key), 401, "invalid_key")
}

func TestSimultaneousRequestsCannotPassTheLimit(t *testing.T) {
	s, admin, advance := newLimitedSite(t, 5)
	key := s.newKey(admin, keyValues("Script", "read-write", ""))
	for round := range 2 {
		var created, refused atomic.Int32
		var wg sync.WaitGroup
		for range 40 {
			wg.Go(func() {
				switch res := s.api(http.MethodPost, linksPath, key, oneLink); res.StatusCode {
				case 201:
					created.Add(1)
				case 429:
					refused.Add(1)
				}
			})
		}
		wg.Wait()
		if created.Load() != 5 || refused.Load() != 35 {
			t.Errorf("%d requests were answered and %d refused, want 5 and 35", created.Load(), refused.Load())
		}
		if n := s.count("SELECT count(*) FROM links"); n != 5*(round+1) {
			t.Errorf("there are %d links, want %d", n, 5*(round+1))
		}
		advance(time.Minute)
	}
}

func TestTheLimitIs120UnlessSet(t *testing.T) {
	s, admin, _ := newLimitedSite(t, 0)
	key := s.newKey(admin, keyValues("Script", "read", ""))
	for i := range 120 {
		if res := s.api(http.MethodGet, linksPath, key, ""); res.StatusCode != 200 {
			t.Fatalf("request %d: status %d", i+1, res.StatusCode)
		}
	}
	wantLimited(t, "request 121", s.api(http.MethodGet, linksPath, key, ""), "60")
}
