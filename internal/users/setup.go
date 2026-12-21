package users

import (
	"context"
	"crypto/subtle"
	"strings"

	"penny/internal/db/sqlc"
)

// NeedsSetup reports whether Penny still has no admin.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	if s.setUp.Load() {
		return false, nil
	}
	exists, err := s.queries.AdminExists(ctx)
	if err != nil {
		return false, err
	}
	if exists {
		s.setUp.Store(true) // there is always an admin from now on
	}
	return !exists, nil
}

// PrepareSetup returns a new setup token, or "" if Penny already has an admin.
// Call it once, before serving requests. Only the token's hash is kept, in memory.
func (s *Service) PrepareSetup(ctx context.Context) (string, error) {
	needed, err := s.NeedsSetup(ctx)
	if err != nil || !needed {
		return "", err
	}
	token, hash := newToken()
	s.setupTokenHash = hash
	return token, nil
}

// SetupInput is what the setup form asks for.
type SetupInput struct {
	Token, Name, Email, Password string
}

// Setup creates the first admin and signs them in, returning a session token. It
// returns ErrNotFound once an admin exists.
func (s *Service) Setup(ctx context.Context, in SetupInput) (string, error) {
	needed, err := s.NeedsSetup(ctx)
	if err != nil {
		return "", err
	}
	if !needed {
		return "", ErrNotFound
	}

	name, email := strings.TrimSpace(in.Name), cleanEmail(in.Email)
	problems := FieldErrors{}
	if s.setupTokenHash == nil || subtle.ConstantTimeCompare(hashToken(strings.TrimSpace(in.Token)), s.setupTokenHash) != 1 {
		problems["token"] = "This setup token is not valid. Copy the newest one from the server log."
	}
	if text := nameProblem(name); text != "" {
		problems["name"] = text
	}
	if text := emailProblem(email); text != "" {
		problems["email"] = text
	}
	if text := passwordProblem(in.Password); text != "" {
		problems["password"] = text
	}
	if len(problems) > 0 {
		return "", problems
	}

	hash, err := s.hasher.hash(ctx, in.Password)
	if err != nil {
		return "", err
	}
	var session string
	err = s.inTx(ctx, func(q *sqlc.Queries) error {
		if err := q.LockAdminChanges(ctx, adminLock); err != nil {
			return err
		}
		if exists, err := q.AdminExists(ctx); err != nil {
			return err
		} else if exists {
			return ErrNotFound
		}
		row, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: email, Name: name, Role: RoleAdmin, PasswordHash: &hash})
		if err != nil {
			return err
		}
		admin := fromRow(row)
		if err := q.WriteAudit(ctx, sqlc.WriteAuditParams{
			UserID: &admin.ID, Event: eventSetupCompleted, Target: target(admin), Source: sourceWeb,
		}); err != nil {
			return err
		}
		session, err = s.startSession(ctx, q, admin)
		return err
	})
	if err != nil {
		return "", err
	}
	s.setUp.Store(true)
	return session, nil
}
