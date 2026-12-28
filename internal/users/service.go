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
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/attempts"
	"penny/internal/chars"
	"penny/internal/db/sqlc"
	"penny/internal/password"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// ErrNotFound means that something does not exist, or that the person asking
// may not know that it does.
var ErrNotFound = errors.New("not found")

// These errors say why a change to an account was refused.
var (
	ErrLastAdmin   = errors.New("the last active admin cannot be removed, deactivated or demoted")
	ErrOwnAccount  = errors.New("you cannot remove your own account")
	ErrDeactivated = errors.New("this account is deactivated")
)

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
	// OwnLinksOnly limits this person to the links they own, even as an admin.
	// It is set on whoever an API key acts for, and never stored.
	OwnLinksOnly bool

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

// SeesAllLinks reports whether the user reaches other people's links. Whatever
// decides which links someone can see must ask this, and not IsAdmin.
func (u User) SeesAllLinks() bool { return u.IsAdmin() && !u.OwnLinksOnly }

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
	zone    *time.Location
	hasher  *password.Hasher
	limiter *attempts.Limiter
	now     func() time.Time

	setupTokenHash []byte
	setUp          atomic.Bool
}

// NewService returns a service that stores its data in the given database. The
// last day of an API key is a day in zone.
func NewService(pool *pgxpool.Pool, zone *time.Location) *Service {
	s := &Service{pool: pool, queries: sqlc.New(pool), zone: zone, hasher: password.NewHasher(hashesAtOnce), now: time.Now}
	s.limiter = attempts.New(limitWindow, func() time.Time { return s.now() })
	return s
}

func (s *Service) inTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.queries.WithTx(tx)) })
}

// adminLock is the key of the Postgres lock that every change to who is an
// admin takes first, so that two of them can never run at the same time.
const adminLock = 0x70656e6e79

// adminTx runs a change that only an admin may make. It checks the admin again
// inside the transaction, in case their own access has just changed.
func (s *Service) adminTx(ctx context.Context, actor User, fn func(q *sqlc.Queries) error) error {
	if !actor.IsAdmin() {
		return ErrNotFound
	}
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := q.LockAdminChanges(ctx, adminLock); err != nil {
			return err
		}
		current, err := found(q.GetUser(ctx, actor.ID))
		if err != nil {
			return err
		}
		if !current.IsAdmin() || current.Status() != StatusActive {
			return ErrNotFound
		}
		return fn(q)
	})
}

// found turns a query result into a User, or ErrNotFound if there was none.
func found(row sqlc.User, err error) (User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return fromRow(row), nil
}

const (
	sourceWeb = "web"
	sourceCLI = "cli"
)

const (
	eventSetupCompleted      = "setup_completed"
	eventLogin               = "login"
	eventLoginLimitReached   = "login_limit_reached"
	eventPasswordChanged     = "password_changed"
	eventPasswordSet         = "password_set"
	eventPasswordLinkCreated = "password_link_created"
	eventUserCreated         = "user_created"
	eventUserRemoved         = "user_removed"
	eventEmailChanged        = "email_changed"
	eventRoleChanged         = "role_changed_to_" // followed by the role
	eventUserDeactivated     = "user_deactivated"
	eventUserReactivated     = "user_reactivated"
	eventAPIKeyCreated       = "api_key_created"
	eventAPIKeyRevoked       = "api_key_revoked"
)

// audit records something done through the web pages.
func audit(ctx context.Context, q *sqlc.Queries, actor User, event, target string) error {
	return q.WriteAudit(ctx, sqlc.WriteAuditParams{UserID: &actor.ID, Event: event, Target: &target, Source: sourceWeb})
}

// target describes an account in the audit log.
func target(u User) string { return fmt.Sprintf("%d %s", u.ID, u.Email) }

// cleanEmail returns the form in which an email is stored and compared.
func cleanEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func emailProblem(email string) string {
	if email == "" {
		return "Enter an email address."
	}
	const invalid = "Enter a valid email address, like name@example.com."
	if len(email) > 254 { // checked first, so that a long text is not parsed
		return invalid
	}
	address, err := mail.ParseAddress(email)
	ascii := strings.IndexFunc(email, func(r rune) bool { return r <= ' ' || r > '~' }) < 0
	if err != nil || address.Address != email || !ascii {
		return invalid
	}
	return ""
}

func nameProblem(name string) string {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "Enter a name."
	case n > 100:
		return "Use at most 100 characters."
	case !utf8.ValidString(name):
		return "Use only letters, digits and common symbols."
	case strings.ContainsFunc(name, unicode.IsControl) || strings.ContainsFunc(name, chars.ChangesDirection):
		return "This name may hold invisible characters. Type it instead of pasting it."
	}
	return ""
}
