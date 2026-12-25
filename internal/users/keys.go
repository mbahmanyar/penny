package users

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"penny/internal/db/sqlc"
)

// What a key may be used for.
const (
	ScopeRead      = "read"
	ScopeReadWrite = "read-write"
)

// keyUseAccuracy is how old the stored last use of a key gets before it is
// replaced, so that a busy key does not cause a write for every request.
const keyUseAccuracy = time.Minute

// APIKey lets a program act for a person. The key itself is shown once, when it
// is created, and cannot be read again.
type APIKey struct {
	ID    int64
	Name  string
	Last4 string // the last 4 characters, to tell keys apart
	Scope string // ScopeRead or ScopeReadWrite
	// ExpiresOn is the last day the key works, or nil. It is a day and not a
	// moment: midnight UTC of that day, never to be moved to another zone.
	ExpiresOn  *time.Time
	LastUsedAt *time.Time // accurate to about a minute, nil if never used
	CreatedAt  time.Time
	// Expired says whether the last day is over in the instance time zone.
	Expired bool
}

// CanWrite reports whether the key may change something.
func (k APIKey) CanWrite() bool { return k.Scope == ScopeReadWrite }

func (s *Service) fromKeyRow(row sqlc.ApiKey) APIKey {
	return APIKey{
		ID: row.ID, Name: row.Name, Last4: row.Last4, Scope: row.Scope, ExpiresOn: row.ExpiresOn,
		LastUsedAt: row.LastUsedAt, CreatedAt: row.CreatedAt,
		Expired: row.ExpiresOn != nil && row.ExpiresOn.Before(s.today()),
	}
}

// today is the current day in the instance time zone, written like
// APIKey.ExpiresOn.
func (s *Service) today() time.Time {
	year, month, day := s.now().In(s.zone).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// KeyInput is what a person chooses for a new key.
type KeyInput struct {
	Name      string
	Scope     string
	ExpiresOn string // the last day, like 2026-12-31, or empty for none
}

// clean checks the input and returns it as it is stored.
func (in KeyInput) clean(today time.Time) (name string, expiresOn *time.Time, problems FieldErrors) {
	problems = FieldErrors{}
	name = strings.TrimSpace(in.Name)
	if text := nameProblem(name); text != "" {
		problems["name"] = text
	} else if strings.ContainsFunc(name, unicode.IsControl) {
		problems["name"] = "Use only letters, digits and common symbols."
	}
	if in.Scope != ScopeRead && in.Scope != ScopeReadWrite {
		problems["scope"] = "Choose what the key may do."
	}
	if typed := strings.TrimSpace(in.ExpiresOn); typed != "" {
		day, err := time.Parse(time.DateOnly, typed)
		switch {
		case err != nil:
			problems["expires_on"] = "Enter a day that exists, like 2030-12-31."
		case day.Before(today):
			problems["expires_on"] = "Choose today or a later day."
		}
		expiresOn = &day
	}
	return name, expiresOn, problems
}

const keyPrefix = "penny_"

var keyForm = regexp.MustCompile(`^` + keyPrefix + `[A-Z2-7]{32}$`)

// CreateKey makes a key that acts for this person. It also returns the whole
// key, which is not stored and cannot be shown again.
func (s *Service) CreateKey(ctx context.Context, actor User, in KeyInput) (key APIKey, whole string, err error) {
	name, expiresOn, problems := in.clean(s.today())
	if len(problems) > 0 {
		return APIKey{}, "", problems
	}
	// One Text has only 26 characters.
	whole = keyPrefix + (rand.Text() + rand.Text())[:32]
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateAPIKey(ctx, sqlc.CreateAPIKeyParams{
			UserID: actor.ID, Name: name, KeyHash: hashToken(whole), Last4: whole[len(whole)-4:], Scope: in.Scope,
			ExpiresOn: expiresOn,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign key violation: the person was just removed
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		key = s.fromKeyRow(row)
		return audit(ctx, q, actor, eventAPIKeyCreated, keyTarget(row.Name, row.Last4))
	})
	if err != nil {
		return APIKey{}, "", err
	}
	return key, whole, nil
}

// keyTarget describes a key in the audit log.
func keyTarget(name, last4 string) string { return name + " " + last4 }

// ListKeys returns the person's own keys that are not revoked, newest first.
func (s *Service) ListKeys(ctx context.Context, actor User) ([]APIKey, error) {
	rows, err := s.queries.ListAPIKeys(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	list := make([]APIKey, len(rows))
	for i, row := range rows {
		list[i] = s.fromKeyRow(row)
	}
	return list, nil
}

// GetKey returns one of the person's own keys. Someone else's looks the same as
// a revoked or unknown one, for admins too.
func (s *Service) GetKey(ctx context.Context, actor User, id int64) (APIKey, error) {
	row, err := s.queries.GetAPIKey(ctx, sqlc.GetAPIKeyParams{ID: id, UserID: actor.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return APIKey{}, ErrNotFound
	}
	if err != nil {
		return APIKey{}, err
	}
	return s.fromKeyRow(row), nil
}

// RevokeKey stops one of the person's own keys at once and for good.
func (s *Service) RevokeKey(ctx context.Context, actor User, id int64) error {
	return s.inTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.RevokeAPIKey(ctx, sqlc.RevokeAPIKeyParams{ID: id, UserID: actor.ID, RevokedAt: s.now()})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audit(ctx, q, actor, eventAPIKeyRevoked, keyTarget(row.Name, row.Last4))
	})
}

// CountActiveKeys returns how many keys of a user work, for an admin.
func (s *Service) CountActiveKeys(ctx context.Context, actor User, userID int64) (int, error) {
	if !actor.IsAdmin() {
		return 0, ErrNotFound
	}
	n, err := s.queries.CountActiveAPIKeys(ctx, sqlc.CountActiveAPIKeysParams{UserID: userID, Today: s.today()})
	return int(n), err
}

// UserByKey returns the person a key acts for, limited to their own links, and
// the key. It returns ErrNotFound if the key does not work, whatever the reason.
func (s *Service) UserByKey(ctx context.Context, whole string) (User, APIKey, error) {
	if !keyForm.MatchString(whole) {
		return User{}, APIKey{}, ErrNotFound
	}
	row, err := s.queries.GetAPIKeyUser(ctx, sqlc.GetAPIKeyUserParams{KeyHash: hashToken(whole), Today: s.today()})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, APIKey{}, ErrNotFound
	}
	if err != nil {
		return User{}, APIKey{}, err
	}
	u := fromRow(row.User)
	u.OwnLinksOnly = true
	return u, s.fromKeyRow(row.ApiKey), nil
}

// NoteKeyUse stores that a key was used now, unless the stored time is at most
// a minute old.
func (s *Service) NoteKeyUse(ctx context.Context, id int64) error {
	now := s.now()
	return s.queries.SetAPIKeyUsed(ctx, sqlc.SetAPIKeyUsedParams{ID: id, UsedAt: now, IfBefore: now.Add(-keyUseAccuracy)})
}
