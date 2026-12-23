package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"penny/internal/db"
	"penny/internal/db/dbtest"
	"penny/internal/users"
)

// validCalls has the arguments of a call that works for each tool. The link with
// the ID 1 is the first one of a test, and the key's owner has to own it.
var validCalls = map[string]string{
	creating:    `{` + someURL + `, ` + someUTM + `}`,
	listing:     `{}`,
	linkFigures: `{"link_id": 1}`,
	overview:    `{}`,
}

type validCall struct {
	name, arguments string
	creates         bool
}

// calls gives a call that works for every tool that the connector offers.
func (a *assistant) calls(t *testing.T) []validCall {
	t.Helper()
	offered, err := a.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(offered.Tools) != len(validCalls) {
		t.Errorf("there are %d tools and %d calls", len(offered.Tools), len(validCalls))
	}
	var calls []validCall
	for _, about := range offered.Tools {
		arguments, ok := validCalls[about.Name]
		if !ok {
			t.Fatalf("validCalls has no call for %s", about.Name)
		}
		calls = append(calls, validCall{about.Name, arguments, !about.Annotations.ReadOnlyHint})
	}
	return calls
}

// wantAllToWork calls every tool, and checks that only creating adds a link.
func (p *penny) wantAllToWork(t *testing.T, when string, a *assistant) {
	t.Helper()
	for _, call := range a.calls(t) {
		before := p.links(t)
		if text, result := a.call(t, call.name, call.arguments); result.IsError {
			t.Errorf("%s, %s failed: %s", when, call.name, text)
			continue
		}
		want := before
		if call.creates {
			want++
		}
		if n := p.links(t); n != want {
			t.Errorf("%s, %s: there were %d links and now %d", when, call.name, before, n)
		}
	}
}

// wantAllToFail calls every tool, and checks what the assistant is told.
func (a *assistant) wantAllToFail(t *testing.T, when string, kind func(creates bool) failureKind) {
	t.Helper()
	for _, call := range a.calls(t) {
		text := a.refusal(t, call.name, call.arguments)
		if want := (failure{kind: kind(call.creates)}).text(call.creates); text != want {
			t.Errorf("%s, %s:\n got %s\nwant %s", when, call.name, text, want)
		}
	}
}

// always is for a failure that is the same for every tool.
func always(kind failureKind) func(bool) failureKind {
	return func(bool) failureKind { return kind }
}

func (p *penny) links(t *testing.T) int64 {
	t.Helper()
	return p.number(t, "SELECT count(*) FROM links")
}

// addLink creates a link without the connector.
func (p *penny) addLink(t *testing.T, key string) {
	t.Helper()
	if status, answer := p.api(t, http.MethodPost, "/api/v1/links", key, `{"destination": "https://www.example.com/"}`); status != http.StatusCreated {
		t.Fatalf("status %d: %s", status, answer)
	}
}

// wantNoKey ends the session and searches all that it wrote, and Penny's log.
func (p *penny) wantNoKey(t *testing.T, a *assistant, key string) {
	t.Helper()
	for what, text := range map[string]string{"the output": a.end(t), "Penny's log": p.logs.String()} {
		if text == "" {
			t.Errorf("%s is empty", what)
		}
		if holdsPart(text, key) {
			t.Errorf("%s holds a part of the key: %s", what, text)
		}
	}
}

// holdsPart reports whether a text has any 8 characters in a row of a secret. The
// beginning that all keys share does not count.
func holdsPart(text, secret string) bool {
	const part = 8
	secret = strings.TrimPrefix(secret, "penny_")
	for i := 0; i+part <= len(secret); i++ {
		if strings.Contains(text, secret[i:i+part]) {
			return true
		}
	}
	return false
}

func TestKeysThatPennyDoesNotAccept(t *testing.T) {
	p := newPenny(t)
	member := p.addUser(t, "member@example.com")
	p.addLink(t, p.newKey(t, member, users.ScopeReadWrite))
	for _, tc := range []struct {
		name       string
		stop, mend func()
	}{
		{"revoked", func() {
			keys, err := p.users.ListKeys(t.Context(), member)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.users.RevokeKey(t.Context(), member, keys[0].ID); err != nil { // the newest
				t.Fatal(err)
			}
		}, func() { p.exec(t, "UPDATE api_keys SET revoked_at = NULL") }},
		{"expired", func() { p.exec(t, "UPDATE api_keys SET expires_on = (now() AT TIME ZONE 'UTC')::date - 1") },
			func() { p.exec(t, "UPDATE api_keys SET expires_on = NULL") }},
		{"of a deactivated user", func() {
			if err := p.users.Deactivate(t.Context(), p.admin, member.ID); err != nil {
				t.Fatal(err)
			}
		}, func() {
			if err := p.users.Reactivate(t.Context(), p.admin, member.ID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		key := p.newKey(t, member, users.ScopeReadWrite)
		a := p.connect(t, key)
		p.wantAllToWork(t, tc.name+", before", a)
		tc.stop()
		before := p.links(t)
		a.wantAllToFail(t, tc.name, always(keyNotAccepted))
		if n := p.links(t); n != before {
			t.Errorf("%s: there were %d links and now %d", tc.name, before, n)
		}
		tc.mend()
		p.wantAllToWork(t, tc.name+", mended", a)
		p.wantNoKey(t, a, key)
	}

	unknown := p.connect(t, testKey)
	for range 2 { // the first failure does not end the session
		unknown.wantAllToFail(t, "unknown", always(keyNotAccepted))
	}
	p.wantNoKey(t, unknown, testKey)
}

func TestAKeyThatMayOnlyRead(t *testing.T) {
	p := newPenny(t)
	p.addLink(t, p.newKey(t, p.admin, users.ScopeReadWrite))
	key := p.newKey(t, p.admin, users.ScopeRead)
	a := p.connect(t, key)
	for _, call := range a.calls(t) {
		if !call.creates {
			a.answer(t, call.name, call.arguments)
			continue
		}
		if got, want := a.refusal(t, call.name, call.arguments), (failure{kind: keyOnlyReads}).text(true); got != want {
			t.Errorf("%s:\n got %s\nwant %s", call.name, got, want)
		}
	}
	if n := p.links(t); n != 1 {
		t.Errorf("there are %d links, want only the first", n)
	}
	p.exec(t, "UPDATE api_keys SET scope = 'read-write'")
	p.wantAllToWork(t, "once the key may write", a)
	p.wantNoKey(t, a, key)
}

func TestPennyIsStoppedAndComesBack(t *testing.T) {
	p := newPenny(t)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	p.Close()
	a := p.connect(t, key) // this must work without Penny
	a.wantAllToFail(t, "before Penny ran", always(notReachable))
	p.restart(t)
	p.wantAllToWork(t, "once Penny runs", a)

	p.Close()
	// The connection of the last call may still seem to be open. Then it is not known
	// what became of a link, so the first answer can be another one.
	first := a.calls(t)[0]
	a.refusal(t, first.name, first.arguments)
	a.wantAllToFail(t, "after Penny stopped", always(notReachable))
	p.restart(t)
	p.wantAllToWork(t, "once Penny is back", a)
	p.wantNoKey(t, a, key)
}

func TestTheLimitOnRequests(t *testing.T) {
	p := newPennyWith(t, dbtest.Pool(t), time.UTC, 1)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	p.addLink(t, key) // this is the one request
	a := p.connect(t, key)
	told := regexp.MustCompile(`^Too many requests with this API key\. Try again in ([0-9]+) seconds?\.$`)
	for _, call := range a.calls(t) {
		text := a.refusal(t, call.name, call.arguments)
		var seconds int
		if m := told.FindStringSubmatch(text); m != nil {
			seconds, _ = strconv.Atoi(m[1])
		}
		if seconds < 1 || seconds > 60 {
			t.Errorf("%s: got %s", call.name, text)
		}
	}
	if n := p.links(t); n != 1 {
		t.Errorf("there are %d links, want only the first", n)
	}
	// Waiting would take a minute. The connector must not have given up on Penny.
	noLimit := answering(http.StatusCreated, aLink)
	p.instead.Store(&noLimit)
	a.answer(t, creating, validCalls[creating])
	p.wantNoKey(t, a, key)
}

func TestAnErrorInsidePenny(t *testing.T) {
	pool := dbtest.Empty(t) // of its own, because a table is missing for a while
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	p := newPennyWith(t, pool, time.UTC, plenty)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	a := p.connect(t, key)
	p.wantAllToWork(t, "before", a)
	p.exec(t, "ALTER TABLE links RENAME TO hidden")
	a.wantAllToFail(t, "without the table", always(insidePenny))
	p.exec(t, "ALTER TABLE hidden RENAME TO links")
	if !strings.Contains(p.logs.String(), `"ERROR"`) {
		t.Error("Penny did not log the error, so this was another one")
	}
	p.wantAllToWork(t, "with the table again", a)
	p.wantNoKey(t, a, key)
}

func TestSomethingElseAnswers(t *testing.T) {
	p := newPenny(t)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	a := p.connect(t, key)
	p.wantAllToWork(t, "before", a)
	elsewhere := newFake(t, answering(http.StatusOK, aList))
	const page = "<!doctype html><title>zebra crossing</title>"
	for what, handler := range map[string]http.HandlerFunc{
		"a redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusPermanentRedirect)
		},
		"a web page":          answering(http.StatusOK, page),
		"a page not found":    answering(http.StatusNotFound, page),
		"a browser challenge": answering(http.StatusForbidden, page),
	} {
		p.instead.Store(&handler)
		a.wantAllToFail(t, what, always(notPenny)) // this also shows that the page is not quoted
		p.instead.Store(nil)
		p.wantAllToWork(t, "after "+what, a)
	}
	if n := elsewhere.requests.Load(); n != 0 {
		t.Errorf("%d requests followed the redirect", n)
	}
	p.wantNoKey(t, a, key)
}

func TestPennyIsStoppedBehindAProxy(t *testing.T) {
	p := newPenny(t)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	a := p.connect(t, key)
	p.wantAllToWork(t, "before", a)
	links := p.links(t)
	proxy := answering(http.StatusBadGateway, "<!doctype html><title>zebra crossing</title>")
	p.instead.Store(&proxy)
	a.wantAllToFail(t, "behind a proxy", func(creates bool) failureKind { // this also shows that the page is not quoted
		if creates {
			return resultUnknown
		}
		return notReachable
	})
	if n := p.links(t); n != links {
		t.Errorf("there were %d links and now %d", links, n)
	}
	p.instead.Store(nil)
	p.wantAllToWork(t, "once Penny is back", a)
	p.wantNoKey(t, a, key)
}

func TestCallsThatAreNotAnswered(t *testing.T) {
	p := newPenny(t)
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	c := newClient(Settings{Address: p.URL, Key: key})
	normal := c.wholeLimit
	a := connectWith(t, c)
	p.wantAllToWork(t, "before", a)

	// Penny does the work, but its answer never arrives.
	worked := make(chan struct{}, 1)
	silent := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		p.handler.ServeHTTP(httptest.NewRecorder(), r.WithContext(context.WithoutCancel(r.Context())))
		worked <- struct{}{}
		_, _ = io.Copy(io.Discard, r.Body) // only then does the server notice that the connection is closed
		<-r.Context().Done()
	})
	p.instead.Store(&silent)
	for _, call := range a.calls(t) {
		links, requests := p.links(t), p.requests.Load()
		kind := notReachable
		if call.creates {
			kind = resultUnknown
			links++
		}
		c.wholeLimit = 500 * time.Millisecond
		started := time.Now()
		text := a.refusal(t, call.name, call.arguments)
		took := time.Since(started)
		c.wholeLimit = normal
		await(t, "Penny's work", worked)
		if want := (failure{kind: kind}).text(call.creates); text != want {
			t.Errorf("%s:\n got %s\nwant %s", call.name, text, want)
		}
		if took > 5*time.Second {
			t.Errorf("%s took %v", call.name, took)
		}
		if n := p.requests.Load() - requests; n != 1 {
			t.Errorf("%s was sent %d times", call.name, n)
		}
		if n := p.links(t); n != links {
			t.Errorf("%s: there are %d links, want %d", call.name, n, links)
		}
	}
	p.instead.Store(nil)
	p.wantAllToWork(t, "after", a)
	p.wantNoKey(t, a, key)
}
