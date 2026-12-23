package links

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"penny/internal/db/sqlc"
	"penny/internal/users"
)

const (
	eventEdited   = "link_edited"
	eventDisabled = "link_disabled"
	eventEnabled  = "link_enabled"
	eventDeleted  = "link_deleted"
)

// Edit saves everything about a link except its slug, owner and status, as a
// Patch with every field that the form has.
func (s *Service) Edit(ctx context.Context, actor users.User, id int64, in Input) error {
	_, err := s.Patch(ctx, actor, id, in.patch())
	return err
}

// Disable switches a link off. When an admin switches off someone else's
// link, the link is held: only an admin can switch it on again, and the owner
// sees who held it, when, and the reason, which may be empty. The reason is
// ignored in every other case. A link that is already held keeps its hold.
func (s *Service) Disable(ctx context.Context, actor users.User, id int64, reason string) error {
	return s.change(ctx, actor, id, ownerOrAdmin, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if row.UserID == actor.ID {
			return s.switchOff(ctx, q, row)
		}
		// Only an admin gets this far with someone else's link.
		reason, problem := cleanReason(reason)
		if problem != "" {
			return "", users.FieldErrors{"reason": problem}
		}
		if row.HeldAt != nil {
			return "", nil
		}
		return eventDisabled, q.HoldLink(ctx, sqlc.HoldLinkParams{ID: id, HeldAt: s.now(), HeldBy: &actor.ID, HeldReason: reason})
	})
}

// Enable undoes Disable, whoever switched the link off. A held link only an
// admin may switch on; anyone else gets ErrHeld.
func (s *Service) Enable(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, ownerOrAdmin, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		return s.switchOn(ctx, q, actor, row)
	})
}

// switchOff disables a locked link for its owner, and returns the event, or ""
// if it was off already. A hold stays as it is.
func (s *Service) switchOff(ctx context.Context, q *sqlc.Queries, row sqlc.Link) (string, error) {
	if row.DisabledAt != nil {
		return "", nil
	}
	now := s.now()
	return eventDisabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: row.ID, DisabledAt: &now})
}

// switchOn enables a locked link and ends any hold. It returns the event, or ""
// if the link was on already.
func (s *Service) switchOn(ctx context.Context, q *sqlc.Queries, actor users.User, row sqlc.Link) (string, error) {
	if row.HeldAt != nil && !actor.IsAdmin() {
		return "", ErrHeld
	}
	if row.DisabledAt == nil {
		return "", nil
	}
	return eventEnabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: row.ID})
}

// Delete stops a link for good. Its slug stays taken. Only the owner may.
func (s *Service) Delete(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, ownerOnly, func(q *sqlc.Queries, _ sqlc.Link) (string, error) {
		return eventDeleted, q.DeleteLink(ctx, sqlc.DeleteLinkParams{ID: id, DeletedAt: s.now()})
	})
}

// Who may make a change: ownerOnly for edits and deletion, ownerOrAdmin for
// switching a link off and on.
const (
	ownerOnly    = true
	ownerOrAdmin = false
)

// change runs fn on a link that this person may see, under a row lock. With
// ownerOnly, an admin gets ErrOwnerOnly for someone else's link; the check is
// made again here because the owner may have changed since the link was read.
// fn returns the event, or "" if there was nothing to do. A change to someone
// else's link is written to the audit log, in the same transaction.
func (s *Service) change(ctx context.Context, actor users.User, id int64, onlyOwner bool,
	fn func(*sqlc.Queries, sqlc.Link) (string, error)) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.LockLink(ctx, sqlc.LockLinkParams{ID: id, ActorID: actor.ID, IsAdmin: actor.SeesAllLinks()})
		if errors.Is(err, pgx.ErrNoRows) {
			return users.ErrNotFound
		}
		if err != nil {
			return err
		}
		if onlyOwner && row.UserID != actor.ID {
			return ErrOwnerOnly
		}
		event, err := fn(q, row)
		if err != nil || event == "" || row.UserID == actor.ID {
			return err
		}
		text := target(row)
		return q.WriteAudit(ctx, sqlc.WriteAuditParams{UserID: &actor.ID, Event: event, Target: &text, Source: "web"})
	})
}
