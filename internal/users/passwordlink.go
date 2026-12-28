package users

import (
	"context"
	"time"

	"penny/internal/db/sqlc"
)

// LinkLength is how long a set-password link works.
const LinkLength = 72 * time.Hour

// newLink replaces the user's set-password links with a new one and returns its
// token. Call it with the user's row locked.
func (s *Service) newLink(ctx context.Context, q *sqlc.Queries, u User) (string, error) {
	if u.Status() == StatusDeactivated {
		return "", ErrDeactivated
	}
	if err := q.DeletePasswordTokens(ctx, u.ID); err != nil {
		return "", err
	}
	token, hash := newToken()
	return token, q.CreatePasswordToken(ctx, sqlc.CreatePasswordTokenParams{
		TokenHash: hash, UserID: u.ID, ExpiresAt: s.now().Add(LinkLength),
	})
}

// cancelLinks cancels the set-password links of someone who loses access. If this
// person was an admin, it cancels everybody's: Penny does not store who made a
// link, and one of theirs would still open an account.
//
// Call it inside adminTx, so that no link is created at the same time. UseLink
// locks a user and then a link. So call it after everything that locks another
// user, or the two could block each other for good.
func cancelLinks(ctx context.Context, q *sqlc.Queries, u User) error {
	if u.IsAdmin() {
		return q.DeleteAllPasswordTokens(ctx)
	}
	return q.DeletePasswordTokens(ctx, u.ID)
}

// CreateLink lets an admin make a new set-password link for a user.
func (s *Service) CreateLink(ctx context.Context, actor User, id int64) (u User, token string, err error) {
	err = s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		if u, err = found(q.GetUserForUpdate(ctx, id)); err != nil {
			return err
		}
		if token, err = s.newLink(ctx, q, u); err != nil {
			return err
		}
		return audit(ctx, q, actor, eventPasswordLinkCreated, target(u))
	})
	return u, token, err
}

// RecoverAccount makes a set-password link for the server command.
func (s *Service) RecoverAccount(ctx context.Context, email string) (token string, err error) {
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		// Like adminTx, so that cancelLinks misses no link.
		if err := q.LockAdminChanges(ctx, adminLock); err != nil {
			return err
		}
		u, err := found(q.GetUserByEmail(ctx, cleanEmail(email)))
		if err != nil {
			return err
		}
		if u, err = found(q.GetUserForUpdate(ctx, u.ID)); err != nil {
			return err
		}
		if token, err = s.newLink(ctx, q, u); err != nil {
			return err
		}
		text := target(u)
		return q.WriteAudit(ctx, sqlc.WriteAuditParams{Event: eventPasswordLinkCreated, Target: &text, Source: sourceCLI})
	})
	return token, err
}

// LinkUser returns the user a set-password link belongs to, without using the
// link up. It returns ErrNotFound if the link does not work.
func (s *Service) LinkUser(ctx context.Context, token string) (User, error) {
	return found(s.queries.GetPasswordTokenUser(ctx, sqlc.GetPasswordTokenUserParams{TokenHash: hashToken(token), Now: s.now()}))
}

// UseLink saves a password through a set-password link, ends the user's other
// sessions and signs them in.
func (s *Service) UseLink(ctx context.Context, token, password string) (session string, err error) {
	u, err := s.LinkUser(ctx, token)
	if err != nil {
		return "", err
	}
	if problem := passwordProblem(password); problem != "" {
		return "", FieldErrors{"password": problem}
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		// The user is locked first, in the same order as everywhere else.
		if u, err = found(q.GetUserForUpdate(ctx, u.ID)); err != nil {
			return err
		}
		if u.Status() == StatusDeactivated {
			return ErrNotFound
		}
		used, err := q.UsePasswordToken(ctx, sqlc.UsePasswordTokenParams{TokenHash: hashToken(token), Now: s.now()})
		if err != nil {
			return err
		}
		if used == 0 {
			return ErrNotFound
		}
		if u, err = found(q.SetPassword(ctx, sqlc.SetPasswordParams{ID: u.ID, PasswordHash: hash})); err != nil {
			return err
		}
		if err := q.DeleteUserSessions(ctx, u.ID); err != nil {
			return err
		}
		if session, err = s.startSession(ctx, q, u); err != nil {
			return err
		}
		return audit(ctx, q, u, eventPasswordSet, target(u))
	})
	if err != nil {
		return "", err
	}
	return session, nil
}
