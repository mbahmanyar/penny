package users

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"penny/internal/db/sqlc"
)

// UserInput is what an admin can set about a user.
type UserInput struct {
	Name, Email, Role string
}

func (in UserInput) clean() (UserInput, error) {
	in.Name, in.Email = strings.TrimSpace(in.Name), cleanEmail(in.Email)
	problems := FieldErrors{}
	if text := nameProblem(in.Name); text != "" {
		problems["name"] = text
	}
	if text := emailProblem(in.Email); text != "" {
		problems["email"] = text
	}
	if in.Role != RoleAdmin && in.Role != RoleUser {
		problems["role"] = "Choose a role."
	}
	if len(problems) > 0 {
		return in, problems
	}
	return in, nil
}

// ListUsers returns everyone, for an admin.
func (s *Service) ListUsers(ctx context.Context, actor User) ([]User, error) {
	if !actor.IsAdmin() {
		return nil, ErrNotFound
	}
	rows, err := s.queries.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]User, len(rows))
	for i, row := range rows {
		list[i] = fromRow(row)
	}
	return list, nil
}

// GetUser returns one user, for an admin.
func (s *Service) GetUser(ctx context.Context, actor User, id int64) (User, error) {
	if !actor.IsAdmin() {
		return User{}, ErrNotFound
	}
	return found(s.queries.GetUser(ctx, id))
}

// AddUser creates an account and returns the token of its set-password link.
func (s *Service) AddUser(ctx context.Context, actor User, in UserInput) (u User, token string, err error) {
	if !actor.IsAdmin() {
		return User{}, "", ErrNotFound
	}
	if in, err = in.clean(); err != nil {
		return User{}, "", err
	}
	err = s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		row, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: in.Email, Name: in.Name, Role: in.Role})
		if err != nil {
			return emailTaken(err)
		}
		u = fromRow(row)
		if err := audit(ctx, q, actor, eventUserCreated, target(u)); err != nil {
			return err
		}
		if token, err = s.newLink(ctx, q, u); err != nil {
			return err
		}
		return audit(ctx, q, actor, eventPasswordLinkCreated, target(u))
	})
	return u, token, err
}

// EditUser changes a user's name, email and role: all of them, or nothing.
func (s *Service) EditUser(ctx context.Context, actor User, id int64, in UserInput) error {
	if !actor.IsAdmin() {
		return ErrNotFound
	}
	in, err := in.clean()
	if err != nil {
		return err
	}
	return s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		before, err := found(q.GetUserForUpdate(ctx, id))
		if err != nil {
			return err
		}
		if in.Role != RoleAdmin {
			if err := keepAnAdmin(ctx, q, before); err != nil {
				return err
			}
		}
		after, err := found(q.UpdateUser(ctx, sqlc.UpdateUserParams{ID: id, Name: in.Name, Email: in.Email, Role: in.Role}))
		if err != nil {
			return emailTaken(err)
		}
		if before.IsAdmin() && !after.IsAdmin() {
			if err := cancelLinks(ctx, q, before); err != nil {
				return err
			}
		}
		if after.Email != before.Email {
			// Whoever got the link at the old address may be someone else.
			if err := q.DeletePasswordTokens(ctx, id); err != nil {
				return err
			}
			if err := audit(ctx, q, actor, eventEmailChanged, target(before)+" to "+after.Email); err != nil {
				return err
			}
		}
		if after.Role != before.Role {
			return audit(ctx, q, actor, eventRoleChanged+after.Role, target(after))
		}
		return nil
	})
}

func emailTaken(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique violation
		return FieldErrors{"email": "Another account already uses this email address."}
	}
	return err
}
