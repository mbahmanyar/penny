package web

import (
	"bufio"
	"encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/gin-gonic/gin"

	"penny/internal/db"
	"penny/internal/db/dbtest"
)

// unknownKey has the right form but was never created.
const unknownKey = "penny_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

const oneLink = `{"destination": "https://www.example.com/sale"}`

func (s *site) apiRequest(method, path, key, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = s.baseURL.Host
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	return r
}

// api sends a request as a program does, with a key and a JSON body.
func (s *site) api(method, path, key, body string) *http.Response {
	return s.do(s.apiRequest(method, path, key, body))
}

// readJSON reads an answer of the API, and checks what they all have in common.
func readJSON(t *testing.T, what string, res *http.Response, status int, into any) string {
	t.Helper()
	wantStatus(t, what, res, status)
	for name, want := range map[string]string{
		"Content-Type": "application/json; charset=utf-8", "Cache-Control": "private, no-store",
		"X-Content-Type-Options": "nosniff", "Location": "", "Set-Cookie": "",
	} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%s: %s is %q, want %q", what, name, got, want)
		}
	}
	for name := range res.Header {
		if strings.HasPrefix(name, "Access-Control-") {
			t.Errorf("%s: has the header %s", what, name)
		}
	}
	text := body(t, res)
	if err := json.Unmarshal([]byte(text), into, json.RejectUnknownMembers(true)); err != nil {
		t.Errorf("%s: %v in %s", what, err, text)
	}
	return text
}

// wantAPIError checks the shape of an error and returns the wrong fields.
func wantAPIError(t *testing.T, what string, res *http.Response, status int, code string) map[string]string {
	t.Helper()
	var got struct {
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Fields  map[string]string `json:"fields"`
		} `json:"error"`
	}
	text := readJSON(t, what, res, status, &got)
	if got.Error.Code != code || got.Error.Message == "" {
		t.Errorf("%s: got %s, want the code %s and a message", what, text, code)
	}
	if hasFields := strings.Contains(text, `"fields"`); hasFields != (code == "invalid_fields") {
		t.Errorf("%s: wrong fields are named: %v", what, hasFields)
	}
	if challenge := res.Header.Get("WWW-Authenticate"); (challenge == "Bearer") != (status == 401) {
		t.Errorf("%s: WWW-Authenticate is %q", what, challenge)
	}
	return got.Error.Fields
}

func (s *site) exec(statement string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(s.t.Context(), statement, args...); err != nil {
		s.t.Fatal(err)
	}
}

// newOwnSite starts Penny with an admin, on a database that the test may damage.
func newOwnSite(t *testing.T) (s *site, key string) {
	t.Helper()
	pool := dbtest.Empty(t)
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	s = newSiteOn(t, testBase, pool)
	admin := sessionCookie(t, s.post("/setup", s.setupValues()))
	return s, s.newKey(admin, keyValues("Script", "read-write", ""))
}

func TestKeysThatDoNotWork(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	write := keyValues("Script", "read-write", "")
	working, revoked, expired := s.newKey(admin, write), s.newKey(admin, write), s.newKey(admin, write)
	s.exec("UPDATE api_keys SET revoked_at = now() WHERE last4 = $1", revoked[len(revoked)-4:])
	s.exec("UPDATE api_keys SET expires_on = '2020-01-01' WHERE last4 = $1", expired[len(expired)-4:])
	member := s.addUser(admin, "member@example.com", "user")
	deactivated := s.newKey(member, write)
	s.exec("UPDATE users SET deactivated_at = now() WHERE email = 'member@example.com'")

	var first string
	refuse := func(what, path, authorization string, cookies ...*http.Cookie) {
		t.Helper()
		r := s.apiRequest(http.MethodPost, path, "", oneLink)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		res := s.do(r)
		wantAPIError(t, what, res, 401, "invalid_key")
		again := s.do(r.Clone(t.Context()))
		text := body(t, again)
		if first == "" {
			first = text
		}
		if text != first {
			t.Errorf("%s: %s, but others get %s", what, text, first)
		}
	}
	const path = "/api/v1/links"
	refuse("no key", path, "")
	refuse("an unknown key", path, "Bearer "+unknownKey)
	refuse("a wrong form", path, "Bearer nonsense")
	refuse("a revoked key", path, "Bearer "+revoked)
	refuse("an expired key", path, "Bearer "+expired)
	refuse("a key of a deactivated user", path, "Bearer "+deactivated)
	refuse("another scheme", path, "Basic "+working)
	refuse("no scheme", path, working)
	refuse("a key with more after it", path, "Bearer "+working+" x")
	refuse("a key in the query", path+"?key="+working+"&access_token="+working, "")
	refuse("a session", path, "", admin)
	refuse("a session and a wrong key", path, "Bearer "+unknownKey, admin)
	refuse("a session token as the key", path, "Bearer "+admin.Value)

	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
	wantStatus(t, "the working key", s.api(http.MethodPost, path, working, oneLink), 201)

	r := s.apiRequest(http.MethodGet, "/app", working, "")
	wantRedirect(t, "a key in the dashboard", s.do(r), "/login?next=%2Fapp")
}

func TestReadOnlyKeysChangeNothing(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	key := s.newKey(admin, keyValues("Reader", "read", ""))
	// The right to write comes before what is wrong with the request.
	for _, sent := range []string{oneLink, `{"nope": 1}`, "nonsense", strings.Repeat("a", maxBody+1)} {
		wantAPIError(t, "create", s.api(http.MethodPost, "/api/v1/links?nope=1", key, sent), 403, "read_only_key")
	}
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestUnknownAPIAddresses(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	key := s.newKey(admin, keyValues("Script", "read-write", ""))
	for _, with := range []string{"", unknownKey, key} {
		for _, path := range []string{"/api/", "/api/v1", "/api/v1/", "/api/v1/nope", "/api/v2/links", "/api/v1/links/",
			"/api/v1/nope?a=%zz", "/api%2Fv1%2Fnope"} {
			wantAPIError(t, "GET "+path, s.api(http.MethodGet, path, with, ""), 404, "not_found")
			wantAPIError(t, "POST "+path, s.api(http.MethodPost, path, with, strings.Repeat("a", maxBody+1)), 404, "not_found")
		}
		for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions, "PROPFIND"} {
			wantAPIError(t, method, s.api(method, "/api/v1/links", with, oneLink), 404, "not_found")
		}
		for _, host := range []string{"old.example.com", "links.example.com:8080", "203.0.113.5"} {
			for _, path := range []string{"/api/v1/links", "/api/v1/nope"} {
				r := s.apiRequest(http.MethodPost, path, with, oneLink)
				r.Host = host
				wantAPIError(t, host+path, s.do(r), 404, "not_found")
			}
		}
	}
	if n := s.count("SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}

	// Pages and short links beside the API stay as they were.
	s.addLink(admin, map[string][]string{"slug": {"api-guide"}})
	wantStatus(t, "a slug that starts like the API", s.visit(http.MethodGet, "links.example.com", "/api-guide"), 302)
	for _, path := range []string{"/api", "/nope/api/v1"} {
		res := s.get(path)
		wantStatus(t, path, res, 404)
		wantOnPage(t, path, body(t, res), "Page not found")
	}
}

func TestAPIBeforeSetup(t *testing.T) {
	s := newSite(t, testBase)
	for _, key := range []string{"", unknownKey} {
		wantAPIError(t, "before setup", s.api(http.MethodPost, "/api/v1/links", key, oneLink), 401, "invalid_key")
	}
	wantAPIError(t, "unknown address before setup", s.api(http.MethodGet, "/api/v1/nope", "", ""), 404, "not_found")
}

func TestAPIReadsWhatProgramsSend(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	key := s.newKey(admin, keyValues("Script", "read-write", ""))
	const path = "/api/v1/links"
	send := func(sent string, headers map[string]string) *http.Response {
		r := s.apiRequest(http.MethodPost, path, key, sent)
		for name, value := range headers {
			r.Header.Set(name, value)
		}
		return s.do(r)
	}
	wantStatus(t, "curl -d", send(oneLink, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}), 201)
	wantStatus(t, "no content type", send(oneLink, map[string]string{"Content-Type": ""}), 201)
	wantStatus(t, "from another site", send(oneLink,
		map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}), 201)
	wantStatus(t, "a lowercase scheme", send(oneLink, map[string]string{"Authorization": "bearer " + key}), 201)

	padding := strings.Repeat(" ", maxBody-len(oneLink))
	wantStatus(t, "64 KB", send(oneLink+padding, nil), 201)
	wantAPIError(t, "more than 64 KB", send(oneLink+padding+" ", nil), 413, "too_large")
	wantAPIError(t, "a form of more than 64 KB", send("title="+strings.Repeat("a", maxBody),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}), 413, "too_large")
}

func TestLastUseIsStored(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	key := s.newKey(admin, keyValues("Script", "read-write", ""))
	s.newKey(admin, keyValues("Unused", "read-write", ""))
	wantStatus(t, "create", s.api(http.MethodPost, "/api/v1/links", key, oneLink), 201)
	if n := s.count(`SELECT count(*) FROM api_keys WHERE (name = 'Script') = (last_used_at IS NOT NULL)
		AND (last_used_at IS NULL OR last_used_at > now() - interval '1 minute')`); n != 2 {
		t.Errorf("the last use fits for %d keys, want 2", n)
	}
}

func TestARequestDoesNotFailWithTheLastUse(t *testing.T) {
	s, key := newOwnSite(t)
	s.exec(`CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	s.exec("CREATE TRIGGER refuse BEFORE UPDATE ON api_keys FOR EACH ROW EXECUTE FUNCTION refuse()")
	wantStatus(t, "create", s.api(http.MethodPost, "/api/v1/links", key, oneLink), 201)
	if logs := s.logs.String(); !strings.Contains(logs, `"level":"ERROR"`) || strings.Contains(logs, key[len("penny_"):]) {
		t.Errorf("log: %s", logs)
	}
}

func TestAPIErrorsHideTheInside(t *testing.T) {
	s, key := newOwnSite(t)
	const private = "secret-value"
	s.engine.GET("/api/v1/panic/:text", func(*gin.Context) { panic(private) })
	s.engine.GET("/api/v1/crash/:text", func(c *gin.Context) {
		var empty []string
		_ = empty[len(c.Param("text"))]
	})
	hidden := func(what string, res *http.Response) {
		t.Helper()
		copied := body(t, res)
		res.Body = http.NoBody
		for _, text := range []string{private, "index out of range", "SQLSTATE", "pool", "constraint", "goroutine"} {
			if strings.Contains(copied, text) {
				t.Errorf("%s: the answer shows %q", what, text)
			}
		}
	}
	for what, send := range map[string]func() *http.Response{
		"panic": func() *http.Response { return s.api(http.MethodGet, "/api/v1/panic/"+private, key, "") },
		"crash": func() *http.Response { return s.api(http.MethodGet, "/api/v1/crash/"+private, key, "") },
	} {
		wantAPIError(t, what, send(), 500, "internal")
		hidden(what, send())
	}

	// The database quotes the whole row in the details of this error.
	s.exec("ALTER TABLE links ADD CONSTRAINT refused CHECK (slug <> 'secret-value')")
	create := func() *http.Response {
		return s.api(http.MethodPost, "/api/v1/links", key,
			`{"destination": "https://www.example.com/secret-value", "slug": "secret-value", "title": "secret-value"}`)
	}
	wantAPIError(t, "refused by the database", create(), 500, "internal")
	hidden("refused by the database", create())

	s.pool.Close()
	wantAPIError(t, "no database", create(), 500, "internal")
	hidden("no database", create())
	wantAPIError(t, "no key and no database", s.api(http.MethodPost, "/api/v1/links", "", oneLink), 401, "invalid_key")
	wantAPIError(t, "unknown address, no database", s.api(http.MethodGet, "/api/v1/nope", key, ""), 404, "not_found")

	logs := s.logs.String()
	for _, text := range []string{private, key[len("penny_"):]} {
		if strings.Contains(logs, text) {
			t.Errorf("the log contains %q", text)
		}
	}
	for _, text := range []string{`"route":"/api/v1/panic/:text"`, "index out of range", "SQLSTATE", "closed pool"} {
		if !strings.Contains(logs, text) {
			t.Errorf("the log lacks %s", text)
		}
	}
}

// Whatever stops a key does so with the very next request, and nothing else
// stops it.
func TestWhatStopsAKey(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	create := func(name string) string { return s.newKey(member, keyValues(name, "read-write", "2099-12-31")) }
	revoked, expired, key := create("Revoked"), create("Expired"), create("Script")
	send := func(key string) *http.Response { return s.api(http.MethodPost, "/api/v1/links", key, oneLink) }
	works := func(what, key string) {
		t.Helper()
		wantStatus(t, what, send(key), 201)
	}
	stopped := func(what, key string) {
		t.Helper()
		wantAPIError(t, what, send(key), 401, "invalid_key")
	}
	works("before revoking", revoked)
	wantRedirect(t, "revoke", s.post("/app/settings/keys/1/revoke", nil, member), "/app/settings?done=revoked")
	stopped("after revoking", revoked)

	works("before its last day", expired)
	s.exec("UPDATE api_keys SET expires_on = (now() AT TIME ZONE 'UTC')::date - 1 WHERE name = 'Expired'")
	stopped("after its last day", expired)

	works("another key", key)
	const next = "a different password"
	wantRedirect(t, "change the password", s.post("/app/settings/password", passwords(testPassword, next), member),
		"/app/settings?done=password")
	works("after a password change", key)
	link := linkIn(t, s.post("/app/users/2/password-link", nil, admin))
	works("after a new set-password link", key)
	res := s.post(link, url.Values{"password": {testPassword}})
	wantRedirect(t, "set a password", res, "/app")
	works("after a password set by link", key)
	wantRedirect(t, "log out everywhere", s.post("/app/settings/logout-everywhere", nil, sessionCookie(t, res)), "/login")
	works("after logging out everywhere", key)

	wantRedirect(t, "deactivate", s.post("/app/users/2/deactivate", nil, admin), "/app/users?done=deactivated")
	stopped("after deactivating", key)
	wantRedirect(t, "reactivate", s.post("/app/users/2/reactivate", nil, admin), "/app/users?done=reactivated")
	works("after reactivating", key)
	stopped("a revoked key after reactivating", revoked)
	stopped("an expired key after reactivating", expired)

	wantStatus(t, "create a link", s.api(http.MethodPost, "/api/v1/links", key,
		`{"destination": "https://www.example.com/sale", "slug": "theirs"}`), 201)
	wantRedirect(t, "remove", s.post("/app/users/2/remove", nil, admin), "/app/users?done=removed")
	stopped("after removing the user", key)
	wantRedirect(t, "their link", s.get("/theirs"), "https://www.example.com/sale")
	wantOnPage(t, "the admin's links", body(t, s.get("/app", admin)), testBase+"/theirs")
}

// midway is a body that calls between after its first half was read.
type midway struct {
	parts   []string
	between func()
}

func (m *midway) Read(p []byte) (int, error) {
	if len(m.parts) == 0 {
		return 0, io.EOF
	}
	if len(m.parts) == 1 {
		m.between()
	}
	n := copy(p, m.parts[0])
	m.parts = m.parts[1:]
	return n, nil
}

// What stops a key also stops a request that had begun but was not complete.
func TestAKeyIsCheckedAfterTheWholeRequestArrived(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	id := s.linkID(member, url.Values{"title": {"Before"}})
	for stop, statement := range map[string]string{
		"revoked":              "UPDATE api_keys SET revoked_at = now()",
		"the user deactivated": "UPDATE users SET deactivated_at = now() WHERE email = 'member@example.com'",
	} {
		for _, r := range []struct{ method, path, first, second string }{
			{http.MethodPost, linksPath, `{"title": "Late", `, `"destination": "https://www.example.com/sale"}`},
			{http.MethodPatch, linksPath + "/" + id, `{"title": `, `"Late"}`},
		} {
			key := s.newKey(member, keyValues("Script", "read-write", ""))
			var before string
			req := s.apiRequest(r.method, r.path, key, "")
			req.Body = io.NopCloser(&midway{parts: []string{r.first, r.second}, between: func() {
				s.exec(statement)
				before = s.stored()
			}})
			wantAPIError(t, stop+", "+r.method, s.do(req), 401, "invalid_key")
			s.wantUnchanged(before)
			s.exec("UPDATE users SET deactivated_at = NULL")
		}
	}
}

func TestTheKeyComesBeforeWhatIsWrongWithTheBody(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	id := s.linkID(admin, url.Values{})
	reading, writing := s.newKey(admin, keyValues("Reader", "read", "")), s.newKey(admin, keyValues("Script", "read-write", ""))
	bodies := map[string]struct {
		body   func() io.Reader
		status int
		code   string
	}{
		"too large": {func() io.Reader { return strings.NewReader(strings.Repeat("a", maxBody+1)) }, 413, "too_large"},
		"broken off": {func() io.Reader {
			return io.MultiReader(strings.NewReader(oneLink), iotest.ErrReader(io.ErrUnexpectedEOF))
		}, 400, "invalid_request"},
	}
	before := s.stored()
	for _, r := range []struct{ method, path string }{{http.MethodPost, linksPath}, {http.MethodPatch, linksPath + "/" + id}} {
		for name, b := range bodies {
			send := func(key string) *http.Response {
				req := s.apiRequest(r.method, r.path, key, "")
				req.Body = io.NopCloser(b.body())
				return s.do(req)
			}
			what := r.method + ", " + name
			wantAPIError(t, what+", no key", send(""), 401, "invalid_key")
			wantAPIError(t, what+", an unknown key", send(unknownKey), 401, "invalid_key")
			wantAPIError(t, what+", a key that may only read", send(reading), 403, "read_only_key")
			wantAPIError(t, what, send(writing), b.status, b.code)
		}
	}
	s.wantUnchanged(before)

	// Where a body has no meaning, its problems have none either.
	for name, b := range bodies {
		for _, r := range []struct {
			method string
			status int
		}{{http.MethodGet, 200}, {http.MethodDelete, 204}} {
			req := s.apiRequest(r.method, linksPath+"/"+s.linkID(admin, url.Values{}), writing, "")
			req.Body = io.NopCloser(b.body())
			wantStatus(t, r.method+", "+name, s.do(req), r.status)
		}
	}
}

// The server cancels a request whose body breaks off, but whoever sent it can
// still read the answer. A recorder does not do that, so this uses a connection.
func TestABodyThatBreaksOffOnAConnection(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	id := s.linkID(admin, url.Values{})
	reading, writing := s.newKey(admin, keyValues("Reader", "read", "")), s.newKey(admin, keyValues("Script", "read-write", ""))
	before := s.stored()
	server := httptest.NewServer(s)
	defer server.Close()
	send := func(method, path, key string) *http.Response {
		t.Helper()
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nContent-Length: 500\r\n\r\n{",
			method, path, s.baseURL.Host, key); err != nil {
			t.Fatal(err)
		}
		if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		text := body(t, res)
		res.Body = io.NopCloser(strings.NewReader(text))
		return res
	}
	for _, r := range []struct{ method, path string }{{http.MethodPost, linksPath}, {http.MethodPatch, linksPath + "/" + id}} {
		wantAPIError(t, r.method+", an unknown key", send(r.method, r.path, unknownKey), 401, "invalid_key")
		wantAPIError(t, r.method+", a key that may only read", send(r.method, r.path, reading), 403, "read_only_key")
		wantAPIError(t, r.method, send(r.method, r.path, writing), 400, "invalid_request")
	}
	wantAPIError(t, "an unknown link", send(http.MethodPatch, linksPath+"/999999", writing), 404, "not_found")
	server.Close() // waits for the last lines of the log
	if logs := s.logs.String(); strings.Contains(logs, `"level":"ERROR"`) {
		t.Errorf("log: %s", logs)
	}
	s.wantUnchanged(before)
}
