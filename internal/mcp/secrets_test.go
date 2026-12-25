package mcp

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"penny/internal/db"
	"penny/internal/db/dbtest"
	"penny/internal/users"
)

func TestTheSearchFindsSecrets(t *testing.T) {
	const password = "Zebra4711Crossing"
	for _, secret := range []string{testKey, password} {
		random := strings.TrimPrefix(secret, "penny_")
		for _, found := range []string{secret, random, random[:8], random[len(random)-8:], random[5:13]} {
			if !holdsPart(`{"text": "Bearer `+found+`"}`, secret) {
				t.Errorf("%s is not found", found)
			}
		}
		if holdsPart(`{"text": "penny_", "error": "PENNY_API_KEY is not a complete Penny key"}`, secret) {
			t.Error("something is found where nothing is")
		}
	}
}

// One session goes through every tool and every kind of failure. Neither the key
// nor a link password may be in anything that comes out.
func TestNoSecretComesOut(t *testing.T) {
	const (
		password = "Zebra4711Crossing"
		slug     = "locked-link"
		title    = "Planted9638Title"
		search   = "Searched5274Text"
		// limit is more than what the session needs before it tries to reach it.
		limit = 60
	)
	pool := dbtest.Empty(t) // of its own, because a table is missing for a while
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	p := newPennyWith(t, pool, time.UTC, limit)
	other := p.newKey(t, p.admin, users.ScopeReadWrite) // for what the session has to find
	id := p.newLink(t, other, fmt.Sprintf(`{"destination": "https://www.example.com/", "slug": %q, "title": %q, "password": %q}`, slug, title, password))
	p.newLink(t, other, `{"destination": "https://www.example.com/", "password": "`+password+`2"}`)
	var hash string
	if err := pool.QueryRow(t.Context(), "SELECT password_hash FROM links WHERE id = $1", id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	key := p.newKey(t, p.admin, users.ScopeReadWrite)
	keyHash := func() (text string) {
		if err := pool.QueryRow(t.Context(), "SELECT encode(key_hash, 'hex') FROM api_keys ORDER BY id DESC LIMIT 1").Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}()
	a := p.connect(t, key)

	var results strings.Builder
	seenKinds := map[failureKind]bool{}
	ask := func(a *assistant, name, arguments string) (text string, failed bool) {
		t.Helper()
		text, result := a.call(t, name, arguments)
		whole, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		results.Write(whole)
		results.WriteString(text + "\n")
		return text, result.IsError
	}
	works := func(name, arguments string) {
		t.Helper()
		if text, failed := ask(a, name, arguments); failed {
			t.Errorf("%s %.300s failed: %s", name, arguments, text)
		}
	}
	// fails checks the kind of a failure by how its text begins.
	fails := func(kind failureKind, name, arguments string) {
		t.Helper()
		start, _, _ := strings.Cut((failure{kind: kind}).text(name == creating), ".")
		if kind == limitReached {
			start = "Too many requests with this API key"
		}
		if text, failed := ask(a, name, arguments); !failed || !strings.HasPrefix(text, start) {
			t.Errorf("%s %.300s: got %s, want %s", name, arguments, text, start)
		}
		seenKinds[kind] = true
	}
	allFail := func(kind failureKind) {
		t.Helper()
		for name, arguments := range validCalls {
			fails(kind, name, arguments)
		}
	}
	stats := func(more string) string { return fmt.Sprintf(`{"link_id": %d%s}`, id, more) }

	// The link with the password in all answers that can have it.
	works(creating, everyInput[creating])
	works(listing, `{}`)
	works(listing, `{"query": "`+slug+`"}`)
	works(linkFigures, stats(""))
	p.addClicks(t, id, someClicks()...)
	works(overview, `{}`)

	// An assistant may have been told the secrets, and send them in the wrong place.
	for _, secret := range []string{password, key} {
		for name, arguments := range validCalls {
			fails(inputRefused, name, with(arguments, "password", `"`+secret+`"`))
			fails(inputRefused, name, with(arguments, "colour", `{"`+secret+`": "`+secret+`"}`))
			fails(inputRefused, name, `"`+secret+`"`)
		}
		works(listing, `{"query": "`+secret+`", "tag": "`+secret+`"}`)
		works(overview, `{"tag": "`+secret+`"}`)
		fails(inputsWrong, listing, `{"status": "`+secret+`", "cursor": "`+secret+`"}`)
		fails(inputsWrong, overview, `{"range": "`+secret+`", "from": "`+secret+`", "to": "`+secret+`"}`)
		fails(inputsWrong, linkFigures, stats(`, "range": "custom", "from": "`+secret+`", "to": "`+secret+`"`))
		fails(inputRefused, linkFigures, `{"link_id": "`+secret+`"}`)
		fails(inputsWrong, creating, `{"url": "`+secret+`", `+someUTM+`, "slug": "`+secret+`!", "tags": "`+secret+`", "expires_at": "`+secret+`"}`)
		fails(notReadable, creating, `{`+someURL+`, `+someUTM+`, "title": "`+strings.Repeat(secret, 64<<10/len(secret)+1)+`"}`)
	}
	fails(slugTaken, creating, with(validCalls[creating], "slug", `"`+slug+`"`))
	fails(linkNotFound, linkFigures, `{"link_id": 999999}`)
	works(listing, `{"query": "`+search+`"}`)

	p.exec(t, "UPDATE api_keys SET scope = 'read'")
	fails(keyOnlyReads, creating, validCalls[creating])
	p.exec(t, "UPDATE api_keys SET scope = 'read-write', revoked_at = now()")
	allFail(keyNotAccepted)
	p.exec(t, "UPDATE api_keys SET revoked_at = NULL")
	p.exec(t, "ALTER TABLE links RENAME TO hidden")
	allFail(insidePenny)
	p.exec(t, "ALTER TABLE hidden RENAME TO links")

	// Something else answers, and shows what it was sent.
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusBadGateway} {
		echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			answering(status, fmt.Sprintf("<title>%s %s</title>", r.Header.Get("Authorization"), password))(w, r)
		})
		p.instead.Store(&echo)
		if status == http.StatusBadGateway {
			fails(resultUnknown, creating, validCalls[creating])
			fails(notReachable, listing, `{}`)
			continue
		}
		allFail(notPenny)
	}
	p.instead.Store(nil)

	p.Close()
	ask(a, listing, `{}`) // the connection of the last call may still seem to be open
	allFail(notReachable)
	p.restart(t)
	for range limit {
		if text, failed := ask(a, overview, `{}`); failed {
			if !strings.HasPrefix(text, "Too many") {
				t.Fatal(text)
			}
			break
		}
	}
	allFail(limitReached)
	for kind := range resultUnknown + 1 {
		if !seenKinds[kind] {
			t.Errorf("no call failed with kind %d", kind)
		}
	}
	output := a.end(t)

	// A certificate that is not valid needs another address.
	secure := httptest.NewUnstartedServer(http.NotFoundHandler())
	secure.Config.ErrorLog = log.New(io.Discard, "", 0)
	secure.StartTLS()
	defer secure.Close()
	c := newClient(Settings{Address: secure.URL, Key: key})
	b := connectWith(t, c)
	if text, failed := ask(b, listing, `{}`); !failed || !strings.Contains(text, "certificate") {
		t.Errorf("a certificate that is not valid gives %s", text)
	}
	output += b.end(t)

	// Serve says why it ended, and the input can have been anything.
	broken := start(t, c, tools)
	broken.greet(t)
	broken.send(t, "Authorization: Bearer "+key+" "+password)
	ended := await(t, "serve", broken.ended)
	if ended == nil {
		t.Fatal("serve took an input that is not MCP")
	}
	wantOnlyMessages(t, broken.written.String())
	output += broken.written.String()

	for _, searched := range []struct{ what, text, has string }{
		{"the results", results.String(), title},
		{"the output", output, title},
		{"Penny's log", p.logs.String(), `"route":"/api/v1/links/:id/stats","status":200`},
		{"the error of serve", ended.Error(), "not MCP"},
	} {
		if !strings.Contains(searched.text, searched.has) {
			t.Errorf("%s: this is not what came out in the session: %s", searched.what, searched.text)
		}
		for name, secret := range map[string]string{"the key": key, "the link password": password, "the hash of the password": hash,
			"the hash of the key": keyHash} {
			if holdsPart(searched.text, secret) {
				t.Errorf("%s: a part of %s is there: %s", searched.what, name, searched.text)
			}
			middle := len(searched.text) / 2
			if !holdsPart(searched.text[:middle]+secret+searched.text[middle:], secret) {
				t.Errorf("%s: the search does not find %s", searched.what, name)
			}
		}
	}
	// What a link is about is not in the log either, nor what was searched for.
	for _, private := range []string{slug, title, search, "www.example.com"} {
		if strings.Contains(p.logs.String(), private) {
			t.Errorf("Penny's log has %q: %s", private, &p.logs)
		}
	}
}
