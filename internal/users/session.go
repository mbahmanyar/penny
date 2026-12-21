package users

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"penny/internal/db/sqlc"
)

// SessionLength is how long a session lasts after sign-in, whatever the activity.
const SessionLength = 30 * 24 * time.Hour

// startSession creates a session and returns its token. It returns ErrNotFound if
// the account was deactivated, or its password changed, since u was read.
func (s *Service) startSession(ctx context.Context, q *sqlc.Queries, u User) (string, error) {
	now := s.now()
	if err := q.DeleteExpiredSessions(ctx, now); err != nil {
		return "", err
	}
	token, hash := newToken()
	created, err := q.CreateSession(ctx, sqlc.CreateSessionParams{
		TokenHash: hash, UserID: u.ID, PasswordHash: u.passwordHash, ExpiresAt: now.Add(SessionLength),
	})
	if err != nil {
		return "", err
	}
	if created == 0 {
		return "", ErrNotFound
	}
	return token, nil
}

// UserBySession returns the user who is signed in with a session token, or
// ErrNotFound if the session is not valid.
func (s *Service) UserBySession(ctx context.Context, token string) (User, error) {
	row, err := s.queries.GetSessionUser(ctx, sqlc.GetSessionUserParams{TokenHash: hashToken(token), Now: s.now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return fromRow(row), nil
}

// EndSession signs out one session.
func (s *Service) EndSession(ctx context.Context, token string) error {
	return s.queries.DeleteSession(ctx, hashToken(token))
}
