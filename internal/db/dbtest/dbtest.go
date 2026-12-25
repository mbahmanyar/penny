// Package dbtest gives each test package its own Postgres database.
package dbtest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db"
)

var shared *pgxpool.Pool

// Main creates a migrated database, runs the package's tests and drops it. Call
// it from TestMain.
func Main(m *testing.M) int {
	pool, drop, err := create()
	if err == nil {
		defer drop()
		err = db.Migrate(pool)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest:", err)
		return 1
	}
	shared = pool
	return m.Run()
}

// Pool returns the package's database with every table emptied.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if shared == nil {
		t.Fatal("call dbtest.Main from TestMain")
	}
	_, err := shared.Exec(t.Context(),
		"TRUNCATE users, sessions, password_tokens, api_keys, audit_log, links, clicks RESTART IDENTITY")
	if err != nil {
		t.Fatal(err)
	}
	return shared
}

// Empty returns a new database without any tables, dropped after the test.
func Empty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, drop, err := create()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	return pool
}

func create() (*pgxpool.Pool, func(), error) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		return nil, nil, fmt.Errorf("TEST_DATABASE_URL is not set; see compose.test.yaml")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	name := "penny_test_" + strings.ToLower(rand.Text())
	if err := onServer(ctx, url, "CREATE DATABASE "+name); err != nil {
		return nil, nil, err
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, nil, err
	}
	config.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, nil, err
	}
	return pool, func() {
		pool.Close()
		if err := onServer(context.Background(), url, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			fmt.Fprintln(os.Stderr, "dbtest:", err)
		}
	}, nil
}

func onServer(ctx context.Context, url, statement string) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, statement)
	return errors.Join(err, conn.Close(ctx))
}
