package mcp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"
)

// maxAnswer is how many bytes of an answer are read. The largest that Penny
// sends, a list of 100 links with long addresses, stays far below it.
const maxAnswer = 8 << 20

// The fields that show what an answer is. A newer Penny may send more.
var (
	linkFields     = []string{"id", "short_url", "slug", "destination"}
	listFields     = []string{"links", "next_cursor"}
	figureFields   = []string{"range", "from", "to", "time_zone", "clicks"}
	overviewFields = []string{"range", "from", "to", "time_zone", "clicks", "top_links"}
)

// request is one request to the API. A POST creates a link, and a GET only reads.
type request struct {
	method string
	path   string // from /api/ on
	query  url.Values
	body   []byte   // JSON, or nil
	ofLink bool     // the path has the ID of a link, which may not exist
	answer []string // the fields that the answer must have
}

func (r request) creates() bool { return r.method == http.MethodPost }

type client struct {
	settings Settings
	// transport is used without an http.Client, which would follow redirects.
	transport *http.Transport
	// wholeLimit is for a whole call, and connectLimit for the part of it until
	// there is a connection, TLS included.
	wholeLimit, connectLimit time.Duration
}

func newClient(settings Settings) *client {
	// With HTTP/1.1, a request that creates is never sent again once any of it was sent.
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	return &client{
		settings: settings,
		// Without Proxy, HTTPS_PROXY and the like are ignored: the connector connects
		// only to Penny, and reads only its own two settings.
		transport:    &http.Transport{Protocols: &protocols, IdleConnTimeout: 30 * time.Second},
		wholeLimit:   25 * time.Second,
		connectLimit: 10 * time.Second,
	}
}

// do sends a request once and returns Penny's answer as it came, or why there is
// none. The errors of net/http stay here, because they can name the address with
// its query.
func (c *client) do(ctx context.Context, r request) (jsontext.Value, *failure) {
	ctx, cancel := context.WithTimeout(ctx, c.wholeLimit)
	defer cancel()
	connecting := time.AfterFunc(c.connectLimit, cancel)
	defer connecting.Stop()
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		// This comes a second time if a kept connection was closed before anything was sent.
		GetConn: func(string) {
			connected.Store(false)
			connecting.Reset(c.connectLimit)
		},
		GotConn: func(httptrace.GotConnInfo) {
			connected.Store(true)
			connecting.Stop()
		},
	})

	address := c.settings.Address + r.path
	if len(r.query) > 0 {
		address += "?" + r.query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, r.method, address, bytes.NewReader(r.body))
	if err != nil {
		return nil, &failure{kind: notReachable}
	}
	req.Header.Set("Authorization", "Bearer "+c.settings.Key)
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.transport.RoundTrip(req)
	if err != nil {
		return nil, unanswered(r, connected.Load(), err)
	}
	defer func() { _ = res.Body.Close() }()

	expected := http.StatusOK
	if r.creates() {
		expected = http.StatusCreated
	}
	switch {
	case res.StatusCode == http.StatusRequestURITooLong, res.StatusCode == http.StatusRequestHeaderFieldsTooLarge:
		// The server sends these before Penny sees the request, so not in the API's form.
		return nil, &failure{kind: notReadable}
	case res.StatusCode != expected && res.StatusCode < http.StatusBadRequest: // a redirect, for example
		return nil, &failure{kind: notPenny}
	}
	text, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return nil, unanswered(r, true, err)
	}
	if len(text) > maxAnswer {
		text = nil // not from Penny, whatever it is
	}
	if res.StatusCode != expected {
		return nil, refused(r, res, text)
	}
	if !hasFields(text, r.answer) {
		if r.creates() { // the status says that a link was created
			return nil, &failure{kind: resultUnknown}
		}
		return nil, &failure{kind: notPenny}
	}
	return text, nil
}

func hasFields(text []byte, names []string) bool {
	var fields map[string]jsontext.Value
	if json.Unmarshal(text, &fields) != nil {
		return false
	}
	for _, name := range names {
		if _, ok := fields[name]; !ok {
			return false
		}
	}
	return true
}

// unanswered is the failure of a request that got no complete answer. Once there
// was a connection, a link may have been created.
func unanswered(r request, connected bool, err error) *failure {
	if connected && r.creates() {
		return &failure{kind: resultUnknown}
	}
	var certificate *tls.CertificateVerificationError
	return &failure{kind: notReachable, badCertificate: errors.As(err, &certificate)}
}

// refused reads an error of the API. Its message is for programmers, so only its
// code counts, and what it says about single fields.
func refused(r request, res *http.Response, text []byte) *failure {
	var answer struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	readable := json.Unmarshal(text, &answer) == nil && answer.Error.Code != ""
	if r.creates() && res.StatusCode >= http.StatusInternalServerError && (!readable || answer.Error.Code != "internal") {
		// Perhaps a server or CDN in front of Penny gave up waiting. It may use the same form.
		return &failure{kind: resultUnknown}
	}
	if !readable {
		if res.StatusCode >= http.StatusInternalServerError {
			// This is what a proxy or CDN in front of Penny sends when Penny is stopped.
			return &failure{kind: notReachable}
		}
		return &failure{kind: notPenny}
	}
	switch answer.Error.Code {
	case "invalid_key":
		return &failure{kind: keyNotAccepted}
	case "read_only_key":
		return &failure{kind: keyOnlyReads}
	case "not_found":
		if !r.ofLink { // the API answers on Penny's own host only
			return &failure{kind: notPenny}
		}
		return &failure{kind: linkNotFound}
	case "slug_taken":
		return &failure{kind: slugTaken}
	case "invalid_fields":
		if len(answer.Error.Fields) == 0 {
			return &failure{kind: notPenny}
		}
		return &failure{kind: inputsWrong, fields: answer.Error.Fields}
	case "invalid_request", "too_large":
		return &failure{kind: notReadable}
	case "rate_limited":
		seconds, err := strconv.Atoi(res.Header.Get("Retry-After"))
		if err != nil {
			seconds = 0
		}
		return &failure{kind: limitReached, seconds: max(seconds, 0)}
	}
	return &failure{kind: insidePenny}
}
