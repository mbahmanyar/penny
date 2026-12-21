package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"penny/internal/db/dbtest"
	"penny/internal/users"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestResetPassword(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO users (email, name, role, password_hash, deactivated_at) VALUES
		('admin@example.com', 'Admin', 'admin', 'x', NULL), ('gone@example.com', 'Gone', 'user', 'x', now())`); err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{
		"BASE_URL":     "https://links.example.com",
		"DATABASE_URL": pool.Config().ConnConfig.ConnString(),
	}
	// ConnString still names the database that the tests started from.
	settings["DATABASE_URL"] = strings.Replace(settings["DATABASE_URL"], "/postgres?", "/"+pool.Config().ConnConfig.Database+"?", 1)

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
