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

// Edit saves everything about a link except its slug and owner.
func (s *Service) Edit(ctx context.Context, actor users.User, id int64, in Input) error {
	link, problems := s.clean(in)
	if len(problems) > 0 {
		// Someone who may not see the link must not learn that it exists.
		if _, err := s.Get(ctx, actor, id); err != nil {
			return err
		}
		return problems
	}
	return s.change(ctx, actor, id, func(q *sqlc.Queries, _ sqlc.Link) (string, error) {
		return eventEdited, q.UpdateLink(ctx, sqlc.UpdateLinkParams{
			ID: id, Destination: link.Destination, Title: link.Title, Tags: link.Tags, Utm: link.UTM,
		})
	})
}

// Disable switches a link off until someone enables it again.
func (s *Service) Disable(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if row.DisabledAt != nil {
			return "", nil
		}
		now := s.now()
		return eventDisabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: id, DisabledAt: &now})
	})
}

// Enable undoes Disable, whoever switched the link off.
func (s *Service) Enable(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		if row.DisabledAt == nil {
			return "", nil
		}
		return eventEnabled, q.SetLinkDisabled(ctx, sqlc.SetLinkDisabledParams{ID: id})
	})
}

// Delete stops a link for good. Its slug stays taken.
func (s *Service) Delete(ctx context.Context, actor users.User, id int64) error {
	return s.change(ctx, actor, id, func(q *sqlc.Queries, _ sqlc.Link) (string, error) {
		return eventDeleted, q.DeleteLink(ctx, sqlc.DeleteLinkParams{ID: id, DeletedAt: s.now()})
	})
}

// change runs fn on a link that this person may change. fn returns the event,
// or "" if there was nothing to do. A change to someone else's link is written
// to the audit log, in the same transaction.
func (s *Service) change(ctx context.Context, actor users.User, id int64, fn func(*sqlc.Queries, sqlc.Link) (string, error)) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.LockLink(ctx, sqlc.LockLinkParams{ID: id, ActorID: actor.ID, IsAdmin: actor.IsAdmin()})
		if errors.Is(err, pgx.ErrNoRows) {
			return users.ErrNotFound
		}
		if err != nil {
			return err
		}
		event, err := fn(q, row)
		if err != nil || event == "" || row.UserID == actor.ID {
			return err
		}
		text := target(row)
		return q.WriteAudit(ctx, sqlc.WriteAuditParams{UserID: &actor.ID, Event: event, Target: &text, Source: "web"})
	})
}
