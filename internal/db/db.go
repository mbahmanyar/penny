// Package db connects to Postgres and keeps its schema up to date.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var embedded embed.FS

// Connect opens a connection pool, waiting up to the given time for Postgres to
// accept connections.
func Connect(ctx context.Context, url string, wait time.Duration) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		err := pool.Ping(ctx)
		if err == nil {
			return pool, nil
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf("the database did not answer within %s: %w", wait, err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Migrate applies every migration that has not run yet.
func Migrate(pool *pgxpool.Pool) error {
	files, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return err
	}
	return migrateFrom(pool, files)
}

func migrateFrom(pool *pgxpool.Pool, files fs.FS) (err error) {
	source, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	conn := stdlib.OpenDBFromPool(pool)
	driver, err := migratepgx.WithInstance(conn, &migratepgx.Config{})
	if err != nil {
		return errors.Join(fmt.Errorf("prepare migrations: %w", err), conn.Close())
	}
	m, err := migrate.NewWithInstance("embedded", source, "postgres", driver)
	if err != nil {
		return errors.Join(fmt.Errorf("prepare migrations: %w", err), driver.Close())
	}
	defer func() {
		sourceErr, dbErr := m.Close()
		if err == nil {
			err = errors.Join(sourceErr, dbErr)
		}
	}()

	err = m.Up()
	var dirty migrate.ErrDirty
	switch {
	case err == nil, errors.Is(err, migrate.ErrNoChange):
		return nil
	case errors.As(err, &dirty):
		return fmt.Errorf("migration %d did not finish earlier and needs attention before Penny can start", dirty.Version)
	default:
		// The migration's own connection may be stuck in a failed transaction.
		var version int64
		row := pool.QueryRow(context.Background(), "SELECT version FROM schema_migrations WHERE dirty")
		if row.Scan(&version) == nil {
			return fmt.Errorf("migration %d failed: %w", version, err)
		}
		return fmt.Errorf("migrate the database: %w", err)
	}
}
