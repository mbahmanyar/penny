package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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
		code := run(t.Context(), tc.args, func(name string) string { return settings[name] }, &stdout, &stderr)
		if code != tc.code || !strings.Contains(stderr.String(), tc.says) {
			t.Errorf("%s: exit code %d, stderr %q", tc.name, code, stderr.String())
		}
		if tc.code != 0 {
			if stdout.Len() > 0 {
				t.Errorf("%s: stdout %q", tc.name, stdout.String())
			}
			continue
		}
		link := regexp.MustCompile(`^https://links\.example\.com/set-password/([A-Za-z0-9_-]{43})\n$`).FindStringSubmatch(stdout.String())
		if link == nil {
			t.Fatalf("%s: stdout %q", tc.name, stdout.String())
		}
		if _, err := users.NewService(pool).UseLink(t.Context(), link[1], "correct horse battery"); err != nil {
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
	code := run(t.Context(), nil, func(string) string { return "" }, &stdout, &stderr)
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
	// Penny warns about this and works without it.
	settings["GEOIP_DB_PATH"] = filepath.Join(t.TempDir(), "missing.mmdb")

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var stdout, stderr bytes.Buffer
	code := make(chan int, 1)
	go func() { code <- run(ctx, nil, func(name string) string { return settings[name] }, &stdout, &stderr) }()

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
	if n := strings.Count(stdout.String(), "GEOIP_DB_PATH"); n != 1 {
		t.Errorf("the log names the setting %d times, want 1:\n%s", n, stdout.String())
	}
}
