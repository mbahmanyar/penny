package mcp

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"penny/internal/analytics"
	"penny/internal/db/dbtest"
	"penny/internal/links"
	"penny/internal/users"
	"penny/internal/web"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

// plenty is a limit on requests that no test reaches by accident.
const plenty = 1_000_000

// penny is a real Penny with an admin, listening on an address of its own.
type penny struct {
	*httptest.Server
	pool     *pgxpool.Pool
	users    *users.Service
	admin    users.User
	requests atomic.Int32 // that arrived so far
	logs     sharedBuffer
	handler  http.Handler
	// instead answers in place of Penny, on the same address, while it is set.
	instead atomic.Pointer[http.HandlerFunc]
}

func newPenny(t *testing.T) *penny {
	t.Helper()
	return newPennyWith(t, dbtest.Pool(t), time.UTC, plenty)
}

// newPennyWith starts Penny on a database without users, with an instance time
// zone and with how many requests a key may make in a minute.
func newPennyWith(t *testing.T, pool *pgxpool.Pool, zone *time.Location, apiRateLimit int) *penny {
	t.Helper()
	p := &penny{Server: httptest.NewUnstartedServer(nil), pool: pool, users: users.NewService(pool, zone)}
	t.Cleanup(func() { p.Close() }) // the server that runs then, see restart
	// The API answers only on this address.
	baseURL := &url.URL{Scheme: "http", Host: p.Listener.Addr().String()}

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("Penny's log:\n%s", &p.logs)
		}
	})
	log := slog.New(slog.NewJSONHandler(&p.logs, nil))
	recorder := analytics.NewRecorder(pool, baseURL.Hostname(), zone, log)
	linkService := links.NewService(pool, baseURL.Hostname(), zone)
	handler, err := web.New(web.Options{
		BaseURL: baseURL, Users: p.users, Links: linkService, Recorder: recorder,
		Analytics: analytics.NewService(pool, linkService, zone), TimeZone: zone, Ping: pool.Ping, Log: log,
		APIRateLimit: apiRateLimit,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		p.Close() // no visit comes after this
		stopping, cancel := context.WithTimeout(context.Background(), soon)
		defer cancel()
		recorder.Stop(stopping)
	})
	p.handler = handler
	p.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.requests.Add(1)
		if instead := p.instead.Load(); instead != nil {
			(*instead)(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
	p.Start()

	token, err := p.users.PrepareSetup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	signedIn, err := p.users.Setup(t.Context(), users.SetupInput{
		Token: token, Name: "Bita", Email: "admin@example.com", Password: "correct horse battery"})
	if err != nil {
		t.Fatal(err)
	}
	if p.admin, err = p.users.UserBySession(t.Context(), signedIn); err != nil {
		t.Fatal(err)
	}
	return p
}

// restart lets a Penny that was closed listen again on the address it had.
func (p *penny) restart(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", p.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	p.Server = &httptest.Server{Listener: listener, Config: &http.Server{Handler: p.Config.Handler}}
	p.Start()
}

// addUser adds someone who is not an admin.
func (p *penny) addUser(t *testing.T, email string) users.User {
	t.Helper()
	u, _, err := p.users.AddUser(t.Context(), p.admin, users.UserInput{Name: "Nima", Email: email, Role: users.RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (p *penny) newKey(t *testing.T, owner users.User, scope string) string {
	t.Helper()
	_, whole, err := p.users.CreateKey(t.Context(), owner, users.KeyInput{Name: "Assistant", Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	return whole
}

func (p *penny) exec(t *testing.T, statement string, args ...any) {
	t.Helper()
	if _, err := p.pool.Exec(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
}

// number reads one number from the database.
func (p *penny) number(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := p.pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// api sends a request as a program does that uses the API without the connector.
func (p *penny) api(t *testing.T, method, path, key, body string) (status int, answer string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, p.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+key)
	res, err := p.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(text)
}

// sharedBuffer may be written and read by several goroutines.
type sharedBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *sharedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *sharedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// assistant uses the tools that Penny offers, through a connector of its own.
type assistant struct {
	*sdk.ClientSession
	connector *connection
}

func (p *penny) connect(t *testing.T, key string) *assistant {
	t.Helper()
	return connectWith(t, newClient(Settings{Address: p.URL, Key: key}))
}

func connectWith(t *testing.T, c *client) *assistant {
	t.Helper()
	t.Cleanup(c.transport.CloseIdleConnections)
	s, conn := session(t, c, tools)
	return &assistant{s, conn}
}

// call calls a tool with arguments in JSON, and returns the text of the result.
func (a *assistant) call(t *testing.T, name, arguments string) (text string, result *sdk.CallToolResult) {
	t.Helper()
	result, err := a.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: jsontext.Value(arguments)})
	if err != nil {
		t.Fatalf("%s %.300s: %v", name, arguments, err)
	}
	return resultText(t, result), result
}

// answer is a call that must work. It returns the answer as JSON.
func (a *assistant) answer(t *testing.T, name, arguments string) string {
	t.Helper()
	text, result := a.call(t, name, arguments)
	if result.IsError {
		t.Fatalf("%s %.300s failed: %s", name, arguments, text)
	}
	structured, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(parsed(t, string(structured)), parsed(t, text)) {
		t.Errorf("%s %.300s: the structured content is %s, but the text %s", name, arguments, structured, text)
	}
	return text
}

// refusal is a call that must fail. It returns what the assistant is told.
func (a *assistant) refusal(t *testing.T, name, arguments string) string {
	t.Helper()
	text, result := a.call(t, name, arguments)
	if !result.IsError || result.StructuredContent != nil {
		t.Errorf("%s %.300s did not fail: %s", name, arguments, text)
	}
	return text
}

// end closes the session and returns everything that the connector wrote.
func (a *assistant) end(t *testing.T) string {
	t.Helper()
	if err := a.Close(); err != nil {
		t.Error(err)
	}
	if err := await(t, "serve", a.connector.ended); err != nil {
		t.Errorf("serve: %v", err)
	}
	output := a.connector.written.String()
	wantOnlyMessages(t, output)
	return output
}

// parsed is a JSON object for comparing.
func parsed(t *testing.T, text string) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		t.Fatalf("%v in %s", err, text)
	}
	return object
}
