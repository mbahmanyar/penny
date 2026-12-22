package links

import (
	"context"
	"errors"
	"strings"
	"time"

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

// Edit saves everything about a link except its slug and owner. Only the owner
// may. Who is asking is checked before the input, so that someone who may not
// see the link does not learn that it exists, and an admin is refused rather
// than told what to correct.
func (s *Service) Edit(ctx context.Context, actor users.User, id int64, in Input) error {
	current, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if !current.MayChange(actor) {
		return ErrOwnerOnly
	}
	link, problems := s.clean(in)
	if len(problems) > 0 {
		if s.pastExpiry(in.Expires, link.ExpiresAt, current.ExpiresAt) {
			problems["expires_at"] = pastExpiry
		}
		return problems
	}
	hash, err := s.hashPassword(ctx, in)
	if err != nil {
		return err
	}
	return s.change(ctx, actor, id, ownerOnly, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if s.pastExpiry(in.Expires, link.ExpiresAt, row.ExpiresAt) {
			return "", users.FieldErrors{"expires_at": pastExpiry}
		}
		if strings.TrimSpace(in.Expires) == ExpiryText(row.ExpiresAt, s.zone) {
			link.ExpiresAt = row.ExpiresAt
		}
		if hash != nil || in.RemovePassword {
			if err := q.SetLinkPassword(ctx, sqlc.SetLinkPasswordParams{ID: id, PasswordHash: hash}); err != nil {
				return "", err
			}
		}
		return eventEdited, q.UpdateLink(ctx, sqlc.UpdateLinkParams{
			ID: id, Destination: link.Destination, Title: link.Title, Tags: link.Tags, Utm: link.UTM,
			ExpiresAt: link.ExpiresAt, FallbackUrl: link.FallbackURL,
		})
	})
}

// pastExpiry reports whether a typed expiry was changed to a time that is not
// in the future. An expiry that was not changed is kept as it is, even if it
// has passed or the time zone changed since, so that expired links stay
// editable.
func (s *Service) pastExpiry(typed string, read, stored *time.Time) bool {
	if strings.TrimSpace(typed) == ExpiryText(stored, s.zone) {
		return false
	}
	return read != nil && !read.After(s.now())
}

// Disable switches a link off until someone enables it again.
func (s *Service) Disable(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, ownerOrAdmin, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if row.DisabledAt != nil {
			return "", nil
		}
		now := s.now()
		return eventDisabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: id, DisabledAt: &now})
	})
}

// Enable undoes Disable, whoever switched the link off.
func (s *Service) Enable(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, ownerOrAdmin, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if row.DisabledAt == nil {
			return "", nil
		}
		return eventEnabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: id})
	})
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
		row, err := q.LockLink(ctx, sqlc.LockLinkParams{ID: id, ActorID: actor.ID, IsAdmin: actor.IsAdmin()})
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
