package users

import (
	"context"
	"errors"
	"net/netip"

	"penny/internal/db/sqlc"
)

// ChangePassword replaces the user's own password, cancels their set-password
// links and ends their sessions, except the one in use. Wrong attempts count like
// failed sign-ins, so that a stolen session cannot be used to guess the password.
func (s *Service) ChangePassword(ctx context.Context, actor User, session, current, password string, from netip.Addr) error {
	if problem := passwordProblem(password); problem != "" {
		return FieldErrors{"password": problem}
	}
	err := s.checkPassword(ctx, actor.Email, current, from, func(checked User) error {
		hash, err := s.hasher.Hash(ctx, password)
		if err != nil {
			return err
		}
		return s.inTx(ctx, func(q *sqlc.Queries) error {
			u, err := found(q.GetUserForUpdate(ctx, actor.ID))
			if err != nil {
				return err
			}
			if u.passwordHash != checked.passwordHash || u.Status() != StatusActive {
				return ErrNotFound
			}
			if _, err := q.SetPassword(ctx, sqlc.SetPasswordParams{ID: u.ID, PasswordHash: hash}); err != nil {
				return err
			}
			if err := q.DeletePasswordTokens(ctx, u.ID); err != nil {
				return err
			}
			if err := q.DeleteOtherSessions(ctx, sqlc.DeleteOtherSessionsParams{UserID: u.ID, Keep: hashToken(session)}); err != nil {
				return err
			}
			return audit(ctx, q, u, eventPasswordChanged, target(u))
		})
	})
	if errors.Is(err, ErrWrongCredentials) {
		return FieldErrors{"current_password": "This is not your current password."}
	}
	return err
}

// LogOutEverywhere ends all of the user's sessions.
func (s *Service) LogOutEverywhere(ctx context.Context, actor User) error {
	return s.queries.DeleteUserSessions(ctx, actor.ID)
}
