package users

import (
	"context"
	"errors"
	"net/netip"

	"penny/internal/db/sqlc"
)

// ErrWrongCredentials is the only answer to a failed sign-in, so that it does not
// reveal whether the account exists.
var ErrWrongCredentials = errors.New("wrong email or password")

// SignIn checks an email and password, and returns a session token.
func (s *Service) SignIn(ctx context.Context, email, password string, from netip.Addr) (string, error) {
	var session string
	err := s.checkPassword(ctx, cleanEmail(email), password, from, func(u User) error {
		return s.inTx(ctx, func(q *sqlc.Queries) error {
			var err error
			if session, err = s.startSession(ctx, q, u); err != nil {
				return err
			}
			return audit(ctx, q, u, eventLogin, target(u))
		})
	})
	if err != nil {
		return "", err
	}
	return session, nil
}

// checkPassword runs then for the active account with this email if the password
// is right. Every failure takes equally long and counts towards the limits.
func (s *Service) checkPassword(ctx context.Context, email, password string, from netip.Addr, then func(User) error) error {
	try, err := s.limiter.reserve(email, from)
	if err != nil {
		return err
	}
	var u User
	if emailProblem(email) == "" { // anything else cannot be an account
		if u, err = found(s.queries.GetUserByEmail(ctx, email)); err != nil && !errors.Is(err, ErrNotFound) {
			try.cancelled()
			return err
		}
	}
	hash := u.passwordHash
	if hash == "" {
		hash = s.hasher.dummy
	}
	ok, err := s.hasher.verify(ctx, hash, password)
	if err != nil {
		try.cancelled()
		return err
	}
	if ok && u.Status() == StatusActive {
		err := then(u)
		if !errors.Is(err, ErrNotFound) {
			try.succeeded()
			return err
		}
		// The account changed while the password was checked.
	}

	// The visitor may have left, but the entry still belongs in the log.
	ctx = context.WithoutCancel(ctx)
	for range try.failed() {
		entry := sqlc.WriteAuditParams{Event: eventLoginLimitReached, Source: sourceWeb}
		if u.ID != 0 {
			text := target(u)
			entry.Target = &text
		}
		if err := s.queries.WriteAudit(ctx, entry); err != nil {
			return err
		}
	}
	return ErrWrongCredentials
}
