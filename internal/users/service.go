// Package users holds every rule about accounts: who exists, how they sign in,
// and who may change what.
package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/sqlc"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// ErrNotFound means that something does not exist, or that the person asking
// may not know that it does.
var ErrNotFound = errors.New("not found")

// FieldErrors explains what is wrong with a form, by field name.
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	names := make([]string, 0, len(e))
	for name := range e {
		names = append(names, name)
	}
	return "invalid fields: " + strings.Join(names, ", ")
}

// Status says whether an account can be used.
type Status string

const (
	StatusNotSetUp    Status = "not set up"
	StatusActive      Status = "active"
	StatusDeactivated Status = "deactivated"
)

// User is a person with an account.
type User struct {
	ID            int64
	Email         string
	Name          string
	Role          string
	DeactivatedAt *time.Time
	CreatedAt     time.Time

	passwordHash string
}

// Status works out the account's status.
func (u User) Status() Status {
	switch {
	case u.DeactivatedAt != nil:
		return StatusDeactivated
	case u.passwordHash == "":
		return StatusNotSetUp
	default:
		return StatusActive
	}
}

// IsAdmin reports whether the user has the admin role.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

func fromRow(row sqlc.User) User {
	u := User{
		ID: row.ID, Email: row.Email, Name: row.Name, Role: row.Role,
		DeactivatedAt: row.DeactivatedAt, CreatedAt: row.CreatedAt,
	}
	if row.PasswordHash != nil {
		u.passwordHash = *row.PasswordHash
	}
	return u
}

// Service is the only way to read or change accounts.
type Service struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
	hasher  *hasher
	now     func() time.Time

	setupTokenHash []byte
	setUp          atomic.Bool
}

// NewService returns a service that stores its data in the given database.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), hasher: newHasher(), now: time.Now}
}

func (s *Service) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.queries.WithTx(tx)) })
}

// adminLock is the key of the Postgres lock that every change to who is an
// admin takes first, so that two of them can never run at the same time.
const adminLock = 0x70656e6e79

const (
	sourceWeb = "web"

	eventSetupCompleted = "setup_completed"
)

// target describes an account in the audit log.
func target(u User) *string {
	text := fmt.Sprintf("%d %s", u.ID, u.Email)
	return &text
}

// cleanEmail returns the form in which an email is stored and compared.
func cleanEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func emailProblem(email string) string {
	if email == "" {
		return "Enter an email address."
	}
	address, err := mail.ParseAddress(email)
	ascii := strings.IndexFunc(email, func(r rune) bool { return r <= ' ' || r > '~' }) < 0
	if err != nil || address.Address != email || !ascii || len(email) > 254 {
		return "Enter a valid email address, like name@example.com."
	}
	return ""
}

func nameProblem(name string) string {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "Enter a name."
	case n > 100:
		return "Use at most 100 characters."
	case !utf8.ValidString(name) || strings.ContainsRune(name, 0):
		return "Use only letters, digits and common symbols."
	}
	return ""
}
