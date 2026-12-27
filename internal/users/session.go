package users

import (
	"context"
	"time"

	"penny/internal/db/sqlc"
)

// SessionLength is how long a session lasts after sign-in, whatever the activity.
const SessionLength = 30 * 24 * time.Hour

// startSession creates a session and returns its token. It returns ErrNotFound if
// the account was deactivated, or its password changed, since u was read.
func (s *Service) startSession(ctx context.Context, q *sqlc.Queries, u User) (string, error) {
	now := s.now()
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
	// After the user was locked, as in every change to an account.
	if err := q.DeleteExpiredSessions(ctx, now); err != nil {
		return "", err
	}
	return token, nil
}

// UserBySession returns the user who is signed in with a session token, or
// ErrNotFound if the session is not valid.
func (s *Service) UserBySession(ctx context.Context, token string) (User, error) {
	return found(s.queries.GetSessionUser(ctx, sqlc.GetSessionUserParams{TokenHash: hashToken(token), Now: s.now()}))
}

// EndSession signs out one session.
func (s *Service) EndSession(ctx context.Context, token string) error {
	return s.queries.DeleteSession(ctx, hashToken(token))
}
