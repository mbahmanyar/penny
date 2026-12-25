package mcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	aLink       = `{"id": 7, "short_url": "https://links.example.com/sale", "slug": "sale", "destination": "https://www.example.com/", "new_field": [1]}`
	aList       = `{"links": [` + aLink + `], "next_cursor": null, "new_field": {}}`
	someFigures = `{"range": "30d", "from": "2026-11-24T00:00:00Z", "to": "2026-12-24T00:00:00Z", "time_zone": "UTC", "clicks": 3, "new_field": 1}`
	anOverview  = `{"range": "30d", "from": "2026-11-24T00:00:00Z", "to": "2026-12-24T00:00:00Z", "time_zone": "UTC", "clicks": 3, "top_links": []}`
)

// Requests as the tools send them. What was typed must never be in a failure.
var (
	typed      = "zebra crossing"
	create     = request{method: http.MethodPost, path: "/api/v1/links", body: []byte(`{"title": "zebra crossing"}`), answer: linkFields}
	list       = request{method: http.MethodGet, path: "/api/v1/links", query: url.Values{"q": {typed}}, answer: listFields}
	linkStats  = request{method: http.MethodGet, path: "/api/v1/links/7/stats", query: url.Values{"from": {typed}}, ofLink: true, answer: figureFields}
	allStats   = request{method: http.MethodGet, path: "/api/v1/stats", query: url.Values{"tag": {typed}}, answer: overviewFields}
	everything = []request{create, list, linkStats, allStats}
)

func (r request) String() string { return r.method + " " + r.path }

// fake is a server that answers in place of Penny.
type fake struct {
	*httptest.Server
	requests atomic.Int32
}

func newFake(t *testing.T, handler http.HandlerFunc) *fake {
	t.Helper()
	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		handler(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

func answering(status int, text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, text)
	}
}

func clientFor(t *testing.T, address string) *client {
	t.Helper()
	c := newClient(Settings{Address: address, Key: testKey})
	t.Cleanup(c.transport.CloseIdleConnections)
	return c
}

// wantFailure checks the kind of a failure, and that it holds no secret.
func wantFailure(t *testing.T, what string, c *client, r request, kind failureKind) failure {
	t.Helper()
	answer, f := c.do(t.Context(), r)
	if f == nil {
		t.Errorf("%s, %v: got %s, want a failure of kind %d", what, r, answer, kind)
		return failure{}
	}
	if f.kind != kind || answer != nil {
		t.Errorf("%s, %v: got %+v and the answer %q, want kind %d", what, r, *f, answer, kind)
	}
	shown := fmt.Sprintf("%#v %s %s", *f, f.text(true), f.text(false))
	secrets := []string{c.settings.Address, "127.0.0.1", "/api/v1", "zebra", "crossing", "Bearer"}
	for i := len("penny_"); i+4 <= len(testKey); i++ {
		secrets = append(secrets, testKey[i:i+4])
	}
	for _, secret := range secrets {
		if strings.Contains(shown, secret) {
			t.Errorf("%s, %v: the failure holds %q: %s", what, r, secret, shown)
		}
	}
	return *f
}

func TestRequestsAndAnswers(t *testing.T) {
	for _, tc := range []struct {
		request
		status int
		answer string
	}{
		{create, http.StatusCreated, aLink},
		{list, http.StatusOK, aList},
		{linkStats, http.StatusOK, someFigures},
		{allStats, http.StatusOK, anOverview},
	} {
		server := newFake(t, func(w http.ResponseWriter, r *http.Request) {
			sent, _ := io.ReadAll(r.Body)
			if r.Method != tc.method || r.URL.Path != tc.path || r.URL.RawQuery != tc.query.Encode() || !bytes.Equal(sent, tc.body) {
				t.Errorf("%v: got %s %s with the body %q", tc.request, r.Method, r.URL, sent)
			}
			if got := r.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer "+testKey {
				t.Errorf("%v: Authorization is %q", tc.request, got)
			}
			want := ""
			if tc.body != nil {
				want = "application/json"
			}
			if got := r.Header.Get("Content-Type"); got != want {
				t.Errorf("%v: Content-Type is %q, want %q", tc.request, got, want)
			}
			answering(tc.status, tc.answer)(w, r)
		})
		answer, f := clientFor(t, server.URL).do(t.Context(), tc.request)
		if f != nil || string(answer) != tc.answer {
			t.Errorf("%v: got %s, %+v", tc.request, answer, f)
		}
		if n := server.requests.Load(); n != 1 {
			t.Errorf("%v: %d requests", tc.request, n)
		}
	}
}

func TestErrorsOfTheAPI(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		kind   failureKind
	}{
		{http.StatusUnauthorized, "invalid_key", keyNotAccepted},
		{http.StatusForbidden, "read_only_key", keyOnlyReads},
		{http.StatusConflict, "slug_taken", slugTaken},
		{http.StatusUnprocessableEntity, "invalid_fields", inputsWrong},
		{http.StatusBadRequest, "invalid_request", notReadable},
		{http.StatusRequestEntityTooLarge, "too_large", notReadable},
		{http.StatusTooManyRequests, "rate_limited", limitReached},
		{http.StatusInternalServerError, "internal", insidePenny},
		{http.StatusConflict, "link_held", insidePenny}, // cannot happen
		{http.StatusTeapot, "from_a_newer_penny", insidePenny},
	} {
		server := newFake(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "12")
			fields := ""
			if tc.code == "invalid_fields" {
				fields = `, "fields": {"destination": "Enter a destination.", "utm.source": "Use at most 200 characters."}`
			}
			answering(tc.status, `{"error": {"code": "`+tc.code+`", "message": "For programmers.", "new_field": 1`+fields+`}}`)(w, r)
		})
		c := clientFor(t, server.URL)
		for _, r := range everything {
			f := wantFailure(t, tc.code, c, r, tc.kind)
			if want := map[bool]int{true: 12}[tc.kind == limitReached]; f.seconds != want {
				t.Errorf("%s: %d seconds, want %d", tc.code, f.seconds, want)
			}
			if tc.kind != inputsWrong && f.fields != nil {
				t.Errorf("%s: has the fields %v", tc.code, f.fields)
			}
			if tc.kind == inputsWrong && (len(f.fields) != 2 || f.fields["destination"] != "Enter a destination." ||
				f.fields["utm.source"] != "Use at most 200 characters.") {
				t.Errorf("%s: got the fields %v", tc.code, f.fields)
			}
			if strings.Contains(f.text(true), "programmers") {
				t.Errorf("%s: passes the API's message on", tc.code)
			}
		}
		if n := int(server.requests.Load()); n != len(everything) {
			t.Errorf("%s: %d requests for %d calls", tc.code, n, len(everything))
		}
	}
}

func TestNotFoundDependsOnTheTool(t *testing.T) {
	c := clientFor(t, newFake(t, answering(http.StatusNotFound, `{"error": {"code": "not_found", "message": "Nothing here."}}`)).URL)
	wantFailure(t, "not_found", c, linkStats, linkNotFound)
	for _, r := range []request{create, list, allStats} {
		wantFailure(t, "not_found", c, r, notPenny) // a wrong host
	}
}

func TestRetryAfterThatIsNoNumber(t *testing.T) {
	for _, sent := range []string{"", "soon", "-5", "Wed, 23 Dec 2026 10:00:00 GMT"} {
		c := clientFor(t, newFake(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", sent)
			answering(http.StatusTooManyRequests, `{"error": {"code": "rate_limited"}}`)(w, r)
		}).URL)
		if f := wantFailure(t, sent, c, list, limitReached); f.seconds != 0 {
			t.Errorf("%q: %d seconds", sent, f.seconds)
		}
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	other := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the other server got %s %s with the key: %v", r.Method, r.URL, r.Header.Get("Authorization") != "")
		answering(http.StatusOK, aList)(w, r)
	})
	for _, status := range []int{301, 302, 303, 307, 308} {
		for _, to := range []string{other.URL + "/api/v1/links", "/elsewhere", "http://[no-address", ""} {
			server := newFake(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", to)
				w.WriteHeader(status)
			})
			c := clientFor(t, server.URL)
			for _, r := range everything {
				wantFailure(t, fmt.Sprintf("%d to %s", status, to), c, r, notPenny)
			}
			if n := int(server.requests.Load()); n != len(everything) {
				t.Errorf("%d to %s: %d requests for %d calls", status, to, n, len(everything))
			}
		}
	}
}

func TestAnswersThatAreNotFromPenny(t *testing.T) {
	const page = "<!doctype html><title>zebra crossing</title>"
	expected := map[string]int{http.MethodPost: http.StatusCreated, http.MethodGet: http.StatusOK}
	for _, r := range everything {
		status := expected[r.method]
		for _, tc := range []struct {
			status int
			text   string
		}{
			{status, ""}, {status, page}, {status, "null"}, {status, "[]"}, {status, `"zebra crossing"`}, {status, `{}`},
			{status, `{"zebra": "crossing"}`}, {status, `{"error": {"code": "internal"}}`},
			{status, `{"id": 7, "short_url": "", "slug": "zebra"}`}, // no destination
			{status, `{"links": []}`}, {status, `{"range": "30d", "from": "", "to": "", "time_zone": "UTC"}`},
			{status, aLink + aLink}, {status, aList + "zebra"}, {status, someFigures + "}"},
			{http.StatusAccepted, aLink}, {http.StatusNoContent, ""},
			{http.StatusBadRequest, page}, {http.StatusUnauthorized, page}, {http.StatusForbidden, page}, {http.StatusNotFound, page},
			{http.StatusTooManyRequests, page}, {http.StatusForbidden, ""}, {499, page},
			{http.StatusForbidden, `{"error": "zebra crossing"}`}, {http.StatusForbidden, `{"error": {"code": 403, "message": "zebra"}}`},
			{http.StatusForbidden, `{"error": {"message": "zebra"}}`}, {http.StatusForbidden, `{"code": "read_only_key"}`},
			{http.StatusUnprocessableEntity, `{"error": {"code": "invalid_fields"}}`}, // names no field
			{http.StatusUnprocessableEntity, `{"error": {"code": "invalid_fields", "fields": ["zebra"]}}`},
		} {
			c := clientFor(t, newFake(t, answering(tc.status, tc.text)).URL)
			kind := notPenny
			if tc.status == http.StatusCreated {
				kind = resultUnknown // something was created, or the answer was damaged on the way
			}
			wantFailure(t, fmt.Sprintf("%d %s", tc.status, tc.text), c, r, kind)
		}
	}
	wantFailure(t, "200 for a new link", clientFor(t, newFake(t, answering(http.StatusOK, aLink)).URL), create, notPenny)
	// The answer to one request is not one to another.
	for _, tc := range []struct {
		request
		text string
	}{{list, aLink}, {list, someFigures}, {linkStats, aList}, {allStats, someFigures}} {
		c := clientFor(t, newFake(t, answering(http.StatusOK, tc.text)).URL)
		wantFailure(t, tc.text, c, tc.request, notPenny)
	}
}

func TestAnswersHaveALimit(t *testing.T) {
	var sent atomic.Int64
	server := newFake(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"links": [], "next_cursor": null, "more": "`)
		part := bytes.Repeat([]byte("zebra "), 100_000)
		for sent.Load() < 4*maxAnswer {
			n, err := w.Write(part)
			if sent.Add(int64(n)); err != nil {
				return
			}
		}
	})
	wantFailure(t, "an endless answer", clientFor(t, server.URL), list, notPenny)
	server.Close() // waits for the handler
	if n := sent.Load(); n >= 4*maxAnswer {
		t.Errorf("all %d bytes were taken", n)
	}

	// As large as an answer may be, and one byte more.
	start, end := `{"links": [], "next_cursor": null, "more": "`, `"}`
	for extra, want := range map[int]bool{0: true, 1: false} {
		text := start + strings.Repeat("z", maxAnswer-len(start)-len(end)+extra) + end
		_, f := clientFor(t, newFake(t, answering(http.StatusOK, text)).URL).do(t.Context(), list)
		if (f == nil) != want {
			t.Errorf("%d bytes over the limit: got %+v", extra, f)
		}
	}
	long := strings.Replace(aLink, `[1]`, `"`+strings.Repeat("z", maxAnswer)+`"`, 1)
	wantFailure(t, "a new link that is too long", clientFor(t, newFake(t, answering(http.StatusCreated, long)).URL), create, resultUnknown)
}

func TestRequestsThatAreTooLongForAServer(t *testing.T) {
	forms := map[string]string{
		"empty": "", "plain text": "431 Request Header Fields Too Large", "a page": "<title>zebra</title>",
		"the API's form": `{"error": {"code": "internal"}}`,
	}
	for _, status := range []int{http.StatusRequestURITooLong, http.StatusRequestHeaderFieldsTooLarge} {
		for what, text := range forms {
			c := clientFor(t, newFake(t, answering(status, text)).URL)
			for _, r := range everything {
				wantFailure(t, fmt.Sprintf("%d, %s", status, what), c, r, notReadable)
			}
		}
	}

	// Go's own server, which Penny uses, answers with 431 before any handler.
	server := httptest.NewUnstartedServer(answering(http.StatusOK, aList))
	server.Config.MaxHeaderBytes = 1024
	server.Start()
	defer server.Close()
	long := list
	long.query = url.Values{"q": {strings.Repeat(typed, 2000)}}
	wantFailure(t, "a long search text", clientFor(t, server.URL), long, notReadable)
}

// A gateway in front of Penny may write errors in the same form as the API.
func TestServerErrorsWithAnotherCode(t *testing.T) {
	for _, status := range []int{500, 502, 503, 504} {
		for code, kind := range map[string]failureKind{
			"bad_gateway": insidePenny, "invalid_key": keyNotAccepted, "rate_limited": limitReached, "slug_taken": slugTaken,
		} {
			c := clientFor(t, newFake(t, answering(status, `{"error": {"code": "`+code+`"}}`)).URL)
			what := fmt.Sprintf("%d %s", status, code)
			wantFailure(t, what, c, create, resultUnknown)
			wantFailure(t, what, c, list, kind)
		}
	}
}

// A proxy or CDN sends these when Penny is stopped.
func TestServerErrorsWithoutTheAPIsForm(t *testing.T) {
	for _, status := range []int{500, 502, 503, 504, 520, 599} {
		for _, text := range []string{"", "<title>zebra crossing</title>", `{"message": "zebra crossing"}`} {
			server := newFake(t, answering(status, text))
			c := clientFor(t, server.URL)
			for _, r := range everything {
				// After a POST, the server behind it may have done the work.
				if f := wantFailure(t, fmt.Sprintf("%d %s", status, text), c, r, unfinished(r)); f.badCertificate {
					t.Errorf("%d, %v: a certificate is named", status, r)
				}
			}
			if n := int(server.requests.Load()); n != len(everything) {
				t.Errorf("%d: %d requests for %d calls", status, n, len(everything))
			}
		}
	}
}

func TestNoConnection(t *testing.T) {
	closed := httptest.NewServer(nil)
	closed.Close()
	for _, r := range everything {
		if f := wantFailure(t, "a closed port", clientFor(t, closed.URL), r, notReachable); f.badCertificate {
			t.Errorf("%v: a closed port is not a bad certificate", r)
		}
	}
}

// Go never uses a proxy for this computer, so no request to a fake server can show this.
func TestNoProxyIsUsed(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://192.0.2.7:3128")
	t.Setenv("HTTP_PROXY", "http://192.0.2.7:3128")
	if clientFor(t, "https://links.example.com").transport.Proxy != nil {
		t.Error("the connector may use a proxy")
	}
}

func TestCertificatesAreChecked(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("got %s %s", r.Method, r.URL)
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	defer server.Close()
	for _, r := range everything {
		if f := wantFailure(t, "a self-signed certificate", clientFor(t, server.URL), r, notReachable); !f.badCertificate {
			t.Errorf("%v: the certificate is not named", r)
		}
	}
	// A server that does not speak TLS has no certificate at all.
	plain := newFake(t, answering(http.StatusOK, aList))
	address := strings.Replace(plain.URL, "http://", "https://", 1)
	if f := wantFailure(t, "no TLS", clientFor(t, address), create, notReachable); f.badCertificate {
		t.Error("no TLS: a certificate is named")
	}
}

// unfinished is the failure of a request that was sent but got no whole answer.
func unfinished(r request) failureKind {
	if r.method == http.MethodPost {
		return resultUnknown
	}
	return notReachable
}

func TestConnectionsThatBreakOff(t *testing.T) {
	for what, handler := range map[string]http.HandlerFunc{
		"before the answer": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"within the answer": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "5000")
			status := http.StatusOK
			if r.Method == http.MethodPost {
				status = http.StatusCreated
			}
			answering(status, `{"zebra": "crossing`)(w, r)
			_ = http.NewResponseController(w).Flush()
			panic(http.ErrAbortHandler)
		},
		"within an error": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "5000")
			answering(http.StatusUnprocessableEntity, `{"error": {"code": "invalid_fields"`)(w, r)
			_ = http.NewResponseController(w).Flush()
			panic(http.ErrAbortHandler)
		},
	} {
		for _, r := range everything {
			server := newFake(t, handler)
			wantFailure(t, what, clientFor(t, server.URL), r, unfinished(r))
			if n := server.requests.Load(); n != 1 {
				t.Errorf("%s, %v: %d requests", what, r, n)
			}
		}
	}
}

// Go's client may send a request again when a connection that it kept breaks
// off. It must not do this for one that creates.
func TestCreatingIsNeverRepeated(t *testing.T) {
	var creates atomic.Int32
	server := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			creates.Add(1)
			panic(http.ErrAbortHandler)
		}
		answering(http.StatusOK, aList)(w, r)
	})
	c := clientFor(t, server.URL)
	if _, f := c.do(t.Context(), list); f != nil {
		t.Fatalf("%+v", *f)
	}
	wantFailure(t, "a kept connection", c, create, resultUnknown)
	if n := creates.Load(); n != 1 {
		t.Errorf("sent %d times", n)
	}
	if _, f := c.do(t.Context(), list); f != nil {
		t.Errorf("the next call failed: %+v", *f)
	}
}

func TestTimeLimits(t *testing.T) {
	stop := make(chan struct{})
	silent := newFake(t, func(http.ResponseWriter, *http.Request) { <-stop })
	halfway := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = io.WriteString(w, `{"zebra": `)
		_ = http.NewResponseController(w).Flush()
		<-stop
	})
	t.Cleanup(func() { close(stop) }) // before the servers close, which wait for their handlers

	// It takes connections and never says anything, so no TLS comes about.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	for _, r := range []request{create, list} {
		for _, tc := range []struct {
			what, address  string
			whole, connect time.Duration
			least          time.Duration
			kind           failureKind
		}{
			{"no answer", silent.URL, 300 * time.Millisecond, time.Minute, 0, unfinished(r)},
			// The limit for connecting no longer counts once there is a connection.
			{"no answer, connected", silent.URL, 600 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond, unfinished(r)},
			{"half an answer", halfway.URL, 300 * time.Millisecond, time.Minute, 0, unfinished(r)},
			{"no TLS, whole limit", "https://" + listener.Addr().String(), 100 * time.Millisecond, time.Minute, 0, notReachable},
			{"no TLS, limit for connecting", "https://" + listener.Addr().String(), time.Minute, 100 * time.Millisecond, 0, notReachable},
		} {
			c := clientFor(t, tc.address)
			c.wholeLimit, c.connectLimit = tc.whole, tc.connect
			started := time.Now()
			wantFailure(t, tc.what, c, r, tc.kind)
			if took := time.Since(started); took < tc.least || took > 5*time.Second {
				t.Errorf("%s, %v: took %v", tc.what, r, took)
			}
		}
	}
}

func TestTheLimitsOfARealCall(t *testing.T) {
	c := newClient(Settings{})
	if c.wholeLimit != 25*time.Second || c.connectLimit != 10*time.Second {
		t.Errorf("got %v and %v", c.wholeLimit, c.connectLimit)
	}
}

func TestCancelledCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, f := clientFor(t, "http://127.0.0.1:1").do(ctx, create); f == nil || f.kind != notReachable {
		t.Errorf("got %+v", f)
	}
}
