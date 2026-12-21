package db_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"penny/internal/db"
	"penny/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestMigrateTwice(t *testing.T) {
	pool := dbtest.Empty(t)
	for range 2 {
		if err := db.Migrate(pool); err != nil {
			t.Fatal(err)
		}
	}
	var tables int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM information_schema.tables
		WHERE table_name IN ('users', 'sessions', 'password_tokens', 'audit_log', 'links')`).Scan(&tables)
	if err != nil || tables != 5 {
		t.Fatalf("tables = %d, err = %v", tables, err)
	}
}

func TestFailedMigrationNamesItsVersionAndBlocksTheNextStart(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{
		"0001_ok.up.sql":     {Data: []byte("BEGIN; CREATE TABLE one (id int); COMMIT;")},
		"0002_broken.up.sql": {Data: []byte("BEGIN; CREATE TABLE two (id int); SELECT nonsense; COMMIT;")},
	}
	for range 2 {
		err := db.MigrateFrom(pool, files)
		if err == nil || !strings.Contains(err.Error(), "migration 2") {
			t.Fatalf("got %v", err)
		}
	}
	var exists bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('two') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("the failed migration left a table behind")
	}
}

func TestConnectGivesUp(t *testing.T) {
	start := time.Now()
	_, err := db.Connect(t.Context(), "postgres://penny:hunter2secret@127.0.0.1:1/penny", time.Second)
	if err == nil || strings.Contains(err.Error(), "hunter2secret") {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("waited too long")
	}
}

func TestConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	insertUser := "INSERT INTO users (email, name, role) VALUES ($1, $2, $3)"
	if _, err := pool.Exec(t.Context(), insertUser, "a@example.com", "A", "admin"); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]any{
		"duplicate email": {"a@example.com", "B", "user"},
		"uppercase email": {"B@example.com", "B", "user"},
		"untrimmed email": {" b@example.com", "B", "user"},
		"long email":      {strings.Repeat("b", 243) + "@example.com", "B", "user"},
		"empty name":      {"b@example.com", "", "user"},
		"untrimmed name":  {"b@example.com", " B", "user"},
		"long name":       {"b@example.com", strings.Repeat("b", 101), "user"},
		"unknown role":    {"b@example.com", "B", "owner"},
	} {
		if _, err := pool.Exec(t.Context(), insertUser, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := pool.Exec(t.Context(),
		"INSERT INTO audit_log (event, source) VALUES ('login', 'elsewhere')"); err == nil {
		t.Error("unknown audit source was accepted")
	}
}

func TestLinksArriveInAnExistingDatabase(t *testing.T) {
	pool := dbtest.Empty(t)
	first, err := os.ReadFile("migrations/0001_foundation.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateFrom(pool, fstest.MapFS{"0001_foundation.up.sql": {Data: first}}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(),
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	var same bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 1 AND bool_and(email = 'a@example.com' AND role = 'admin'
		AND password_hash = 'x') FROM users`).Scan(&same); err != nil || !same {
		t.Errorf("the existing user changed, %v", err)
	}
}

func TestLinkConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(query string, args ...any) error {
		_, err := pool.Exec(t.Context(), query, args...)
		return err
	}
	insert := "INSERT INTO links (user_id, slug, destination, title, tags) VALUES ($1, $2, $3, $4, $5)"
	const to = "https://example.com"
	for _, err := range []error{
		exec("INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')"),
		exec(insert, 1, "taken", to, "", []string{}),
		exec("UPDATE links SET deleted_at = now()"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, args := range map[string][]any{
		"slug of a deleted link": {1, "taken", to, "", []string{}},
		"uppercase slug":         {1, "Free", to, "", []string{}},
		"short slug":             {1, "ab", to, "", []string{}},
		"long slug":              {1, strings.Repeat("a", 51), to, "", []string{}},
		"slug with a slash":      {1, "a/bc", to, "", []string{}},
		"empty destination":      {1, "free", "", "", []string{}},
		"long destination":       {1, "free", strings.Repeat("a", 2049), "", []string{}},
		"long title":             {1, "free", to, strings.Repeat("a", 201), []string{}},
		"11 tags":                {1, "free", to, "", strings.Split("a b c d e f g h i j k", " ")},
		"unknown owner":          {99, "free", to, "", []string{}},
	} {
		if err := exec(insert, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := exec("DELETE FROM users"); err == nil {
		t.Error("a user with links was deleted")
	}
}

func TestExpiryAndPasswordArriveWithExistingLinks(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_foundation.up.sql", "0002_links.up.sql"} {
		data, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	if err := db.MigrateFrom(pool, files); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')",
		"INSERT INTO links (user_id, slug, destination, tags) VALUES (1, 'old', 'https://example.com', '{spring}')",
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	var unchanged bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 1 AND bool_and(slug = 'old' AND destination = 'https://example.com'
		AND tags = '{spring}' AND expires_at IS NULL AND fallback_url = '' AND password_hash IS NULL) FROM links`).Scan(&unchanged); err != nil || !unchanged {
		t.Errorf("the existing link changed or got values, %v", err)
	}
}

func TestExpiryAndPasswordConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), "INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')"); err != nil {
		t.Fatal(err)
	}
	insert := "INSERT INTO links (user_id, slug, destination, expires_at, fallback_url) VALUES (1, $1, 'https://example.com', $2, $3)"
	whole := time.Date(2027, 1, 3, 17, 0, 0, 0, time.UTC)
	for name, args := range map[string][]any{
		"whole minute":              {"a1a", whole, ""},
		"fallback of 2,048":         {"a2a", nil, strings.Repeat("a", 2048)},
		"no expiry and no fallback": {"a3a", nil, ""},
	} {
		if _, err := pool.Exec(t.Context(), insert, args...); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	for name, args := range map[string][]any{
		"expiry with seconds":    {"b1b", whole.Add(time.Second), ""},
		"expiry with a fraction": {"b2b", whole.Add(time.Millisecond), ""},
		"fallback of 2,049":      {"b3b", nil, strings.Repeat("a", 2049)},
		"no fallback at all":     {"b4b", nil, nil},
	} {
		if _, err := pool.Exec(t.Context(), insert, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
