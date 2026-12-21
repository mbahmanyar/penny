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
		WHERE table_name IN ('users', 'sessions', 'password_tokens', 'audit_log')`).Scan(&tables)
	if err != nil || tables != 4 {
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
