package users

import (
	"os"
	"testing"

	"penny/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

const goodPassword = "correct horse battery"

// addUser creates an account that can sign in, and returns it.
func addUser(t *testing.T, s *Service, email, role string) User {
	t.Helper()
	hash, err := s.hasher.Hash(t.Context(), goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = s.pool.QueryRow(t.Context(),
		"INSERT INTO users (email, name, role, password_hash) VALUES ($1, 'Test', $2, $3) RETURNING id",
		email, role, hash).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return User{ID: id, Email: email, Name: "Test", Role: role, passwordHash: hash}
}

func count(t *testing.T, s *Service, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
