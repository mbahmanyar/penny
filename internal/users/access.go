package users

import (
	"context"

	"penny/internal/db/sqlc"
)

// keepAnAdmin refuses a change that would leave nobody able to manage users.
// Call it inside adminTx, whose lock keeps the answer true until the end.
func keepAnAdmin(ctx context.Context, q *sqlc.Queries, u User) error {
	if !u.IsAdmin() || u.Status() != StatusActive {
		return nil
	}
	admins, err := q.CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	if admins <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// Deactivate stops a user from signing in, at once.
func (s *Service) Deactivate(ctx context.Context, actor User, id int64) error {
	return s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		u, err := found(q.GetUserForUpdate(ctx, id))
		if err != nil || u.Status() == StatusDeactivated {
			return err
		}
		if err := keepAnAdmin(ctx, q, u); err != nil {
			return err
		}
		now := s.now()
		if err := q.SetDeactivated(ctx, sqlc.SetDeactivatedParams{ID: id, DeactivatedAt: &now}); err != nil {
			return err
		}
		if err := cancelLinks(ctx, q, u); err != nil {
			return err
		}
		if err := q.DeleteUserSessions(ctx, id); err != nil {
			return err
		}
		return audit(ctx, q, actor, eventUserDeactivated, target(u))
	})
}

// Reactivate undoes Deactivate. The user's password still works.
func (s *Service) Reactivate(ctx context.Context, actor User, id int64) error {
	return s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		u, err := found(q.GetUserForUpdate(ctx, id))
		if err != nil || u.Status() != StatusDeactivated {
			return err
		}
		if err := q.SetDeactivated(ctx, sqlc.SetDeactivatedParams{ID: id}); err != nil {
			return err
		}
		return audit(ctx, q, actor, eventUserReactivated, target(u))
	})
}

// RemoveUser deletes a user, with their sessions, set-password links and API
// keys. Their short links move to the admin who removes them, and keep working.
func (s *Service) RemoveUser(ctx context.Context, actor User, id int64) error {
	return s.adminTx(ctx, actor, func(q *sqlc.Queries) error {
		u, err := found(q.GetUserForUpdate(ctx, id))
		if err != nil {
			return err
		}
		if err := keepAnAdmin(ctx, q, u); err != nil {
			return err
		}
		if u.ID == actor.ID {
			return ErrOwnAccount
		}
		// The lock on the user's row makes a link that is being created right now
		// either finish first, and move too, or fail.
		//
		// Locking the links first, in the order that batches of clicks use, keeps
		// the removal and a batch from blocking each other for good.
		if err := q.LockLinksOfUser(ctx, id); err != nil {
			return err
		}
		if err := q.MoveLinks(ctx, sqlc.MoveLinksParams{FromID: id, ToID: actor.ID}); err != nil {
			return err
		}
		if err := cancelLinks(ctx, q, u); err != nil {
			return err
		}
		if err := q.DeleteUser(ctx, id); err != nil {
			return err
		}
		return audit(ctx, q, actor, eventUserRemoved, target(u))
	})
}
