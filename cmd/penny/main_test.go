package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/dbtest"
	"penny/internal/users"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func settingsFor(pool *pgxpool.Pool) map[string]string {
	connection := pool.Config().ConnConfig
	return map[string]string{
		"BASE_URL": "https://links.example.com",
		// ConnString still names the database that the tests started from.
		"DATABASE_URL": strings.Replace(connection.ConnString(), "/postgres?", "/"+connection.Database+"?", 1),
	}
}

func TestResetPassword(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO users (email, name, role, password_hash, deactivated_at) VALUES
		('admin@example.com', 'Admin', 'admin', 'x', NULL), ('gone@example.com', 'Gone', 'user', 'x', now())`); err != nil {
		t.Fatal(err)
	}
	settings := settingsFor(pool)

	for _, tc := range []struct {
		name string
		args []string
		code int
		says string
	}{
		{"works", []string{"admin", "reset-password", "Admin@example.com"}, 0, "72 hours"},
		{"unknown email", []string{"admin", "reset-password", "nobody@example.com"}, 1, "no account"},
		{"deactivated", []string{"admin", "reset-password", "gone@example.com"}, 1, "deactivated"},
		{"no email", []string{"admin", "reset-password"}, 2, "usage:"},
		{"too many arguments", []string{"admin", "reset-password", "a", "b"}, 2, "usage:"},
		{"unknown command", []string{"nonsense"}, 2, "usage:"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), tc.args, func(name string) string { return settings[name] }, strings.NewReader(""), &stdout, &stderr)
		if code != tc.code || !strings.Contains(stderr.String(), tc.says) {
			t.Errorf("%s: exit code %d, stderr %q", tc.name, code, stderr.String())
		}
		if tc.code != 0 {
			if stdout.Len() > 0 {
				t.Errorf("%s: stdout %q", tc.name, stdout.String())
			}
			continue
		}
		for _, note := range []string{"API keys keep working", "check their keys in the settings after signing in"} {
			if !strings.Contains(stderr.String(), note) {
				t.Errorf("%s: stderr lacks %q: %q", tc.name, note, stderr.String())
			}
		}
		link := regexp.MustCompile(`^https://links\.example\.com/set-password/([A-Za-z0-9_-]{43})\n$`).FindStringSubmatch(stdout.String())
		if link == nil {
			t.Fatalf("%s: stdout %q", tc.name, stdout.String())
		}
		if _, err := users.NewService(pool, time.UTC).UseLink(t.Context(), link[1], "correct horse battery"); err != nil {
			t.Errorf("the link does not work: %v", err)
		}
	}
	var entries int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM audit_log WHERE source = 'cli'").Scan(&entries); err != nil || entries != 1 {
		t.Errorf("%d audit entries, %v", entries, err)
	}
}

func TestInvalidSettingsStopTheServer(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), nil, func(string) string { return "" }, strings.NewReader(""), &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "BASE_URL") || !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Errorf("exit code %d, stderr %q", code, stderr.String())
	}
}

func TestStoppingWritesClicks(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x');
		INSERT INTO links (user_id, slug, destination) VALUES (1, 'sale', 'https://example.com')`); err != nil {
		t.Fatal(err)
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	if err := free.Close(); err != nil {
		t.Fatal(err)
	}
	settings := settingsFor(pool)
	settings["LISTEN_ADDR"] = address

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var stdout, stderr bytes.Buffer
	code := make(chan int, 1)
	go func() {
		code <- run(ctx, nil, func(name string) string { return settings[name] }, strings.NewReader(""), &stdout, &stderr)
	}()

	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/sale", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("User-Agent", "Acme/1.0") // Go's own name counts as a bot
	visits := 0
	for deadline := time.Now().Add(20 * time.Second); visits < 3; {
		res, err := client.Do(r)
		if err != nil {
			if time.Now().After(deadline) {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusFound {
			t.Fatalf("status %d", res.StatusCode)
		}
		visits++
	}
	client.CloseIdleConnections()
	stop()
	if got := <-code; got != 0 {
		t.Errorf("exit code %d, stderr %q", got, stderr.String())
	}
	var clicks, total int
	if err := pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM clicks), click_count FROM links").Scan(&clicks, &total); err != nil {
		t.Fatal(err)
	}
	if clicks != visits || total != visits {
		t.Errorf("%d clicks and a total of %d, want %d", clicks, total, visits)
	}
}

// madeUpKey has the right form but was never created.
const madeUpKey = "penny_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

// connectorSettings are the only settings of penny mcp. Nothing listens at the
// address. Asking for another setting fails the test.
func connectorSettings(t *testing.T, address, key string) func(string) string {
	return func(name string) string {
		switch name {
		case "PENNY_URL":
			return address
		case "PENNY_API_KEY":
			return key
		}
		t.Errorf("asks for %s", name)
		return ""
	}
}

// keepLog puts the standard log back after a test, because penny mcp turns it off.
func keepLog(t *testing.T) {
	before := log.Writer()
	t.Cleanup(func() { log.SetOutput(before) })
}

func TestTheConnectorNeedsItsSettings(t *testing.T) {
	keepLog(t)
	const wrongKey = "penny_WRONGWRONG"
	for _, tc := range []struct {
		name, address, key string
		lines              []string // how each line of standard error begins
	}{
		{"nothing", "", "", []string{"penny: PENNY_URL is required", "PENNY_API_KEY is required"}},
		{"no key", "https://links.example.com", "", []string{"penny: PENNY_API_KEY is required"}},
		{"no address", "", madeUpKey, []string{"penny: PENNY_URL is required"}},
		{"wrong key", "https://links.example.com", wrongKey, []string{"penny: PENNY_API_KEY is not a complete"}},
		{"wrong address", "http://links.example.com", madeUpKey, []string{"penny: PENNY_URL must start with https://"}},
		{"both wrong", "links.example.com/" + wrongKey, wrongKey, []string{"penny: PENNY_URL must be", "PENNY_API_KEY is not"}},
	} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), []string{"mcp"}, connectorSettings(t, tc.address, tc.key), strings.NewReader(""), &stdout, &stderr)
		if code != 1 || stdout.Len() > 0 {
			t.Errorf("%s: exit code %d, stdout %q", tc.name, code, stdout.String())
		}
		lines := slices.Collect(strings.Lines(stderr.String()))
		if !slices.EqualFunc(lines, tc.lines, strings.HasPrefix) {
			t.Errorf("%s: stderr %q, want the lines %q", tc.name, stderr.String(), tc.lines)
		}
		for _, secret := range []string{"WRONG", "ABCDE", "34567"} {
			if strings.Contains(stderr.String(), secret) {
				t.Errorf("%s: stderr holds a part of the key: %q", tc.name, stderr.String())
			}
		}
	}
}

func TestTheConnectorTakesNoArguments(t *testing.T) {
	for _, args := range [][]string{{"mcp", "https://links.example.com"}, {"mcp", "--help"}, {"mcp", ""}, {"mcp", "mcp"}} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), args, connectorSettings(t, "", ""), strings.NewReader(""), &stdout, &stderr)
		if code != 2 || stdout.Len() > 0 || stderr.String() != usage {
			t.Errorf("%q: exit code %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
	if !regexp.MustCompile(`(?m)^  penny mcp +connect an AI assistant \(started by the assistant\)$`).MatchString(usage) {
		t.Errorf("the usage is %q", usage)
	}
}

func TestTheConnectorAnswersAnAssistant(t *testing.T) {
	const hello = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},` +
		`"clientInfo":{"name":"test","version":"1"}}}` + "\n"
	for name, end := range map[string]func(input *io.PipeWriter, stop context.CancelFunc){
		"the input ends":                func(input *io.PipeWriter, _ context.CancelFunc) { _ = input.Close() },
		"asked to stop with input open": func(_ *io.PipeWriter, stop context.CancelFunc) { stop() },
	} {
		t.Run(name, func(t *testing.T) {
			keepLog(t)
			var logged bytes.Buffer
			log.SetOutput(&logged)
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			stdin, input := io.Pipe()
			defer func() { _ = input.Close() }()
			output, out := io.Pipe()
			defer func() { _ = output.Close() }()
			var stdout, stderr bytes.Buffer
			code := make(chan int, 1)
			go func() {
				code <- run(ctx, []string{"mcp"}, connectorSettings(t, "http://127.0.0.1:1", madeUpKey), stdin, io.MultiWriter(&stdout, out), &stderr)
				// If it ended too early, the test must not wait for it.
				_ = stdin.Close()
				_ = out.Close()
			}()

			if _, err := io.WriteString(input, hello); err != nil {
				t.Fatal(err)
			}
			line, err := bufio.NewReader(output).ReadString('\n')
			var answer struct {
				Version string `json:"jsonrpc"`
				ID      int    `json:"id"`
				Result  struct {
					ServerInfo struct {
						Name string `json:"name"`
					} `json:"serverInfo"`
				} `json:"result"`
			}
			if err != nil || json.Unmarshal([]byte(line), &answer) != nil || answer.Version != "2.0" || answer.ID != 1 ||
				answer.Result.ServerInfo.Name != "penny" {
				t.Errorf("got %q, %v", line, err)
			}
			// Go's HTTP client writes to the standard log, and can quote an answer there.
			log.Print("Unsolicited response")

			end(input, stop)
			select {
			case got := <-code:
				if got != 0 {
					t.Errorf("exit code %d", got)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("it does not end")
			}
			if stdout.String() != line || stderr.Len() > 0 || logged.Len() > 0 {
				t.Errorf("stdout %q, stderr %q, log %q", stdout.String(), stderr.String(), logged.String())
			}
		})
	}
}

func TestTheConnectorRefusesOtherInput(t *testing.T) {
	keepLog(t)
	for _, input := range []string{"zebra crossing\n", `{"zebra": 1}` + "\n", `"zebra"`} {
		var stdout, stderr bytes.Buffer
		code := run(t.Context(), []string{"mcp"}, connectorSettings(t, "http://127.0.0.1:1", madeUpKey), strings.NewReader(input), &stdout, &stderr)
		if code != 1 || stdout.Len() > 0 || !strings.Contains(stderr.String(), "not MCP") || strings.Contains(stderr.String(), "zebra") ||
			strings.Count(stderr.String(), "\n") != 1 {
			t.Errorf("%q: exit code %d, stdout %q, stderr %q", input, code, stdout.String(), stderr.String())
		}
	}
}

// Only the connector turns the standard log off.
func TestOtherCommandsKeepTheStandardLog(t *testing.T) {
	keepLog(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	for _, args := range [][]string{nil, {"nonsense"}, {"admin", "reset-password", "a@example.com"}} {
		run(t.Context(), args, func(string) string { return "" }, strings.NewReader(""), io.Discard, io.Discard)
	}
	log.Print("a line")
	if !strings.Contains(logged.String(), "a line") {
		t.Error("the standard log is off")
	}
}
