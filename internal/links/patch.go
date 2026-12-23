package links

import (
	"context"
	"strings"
	"time"

	"penny/internal/db/sqlc"
	"penny/internal/users"
)

// Patch is what a program sends about a link: only the fields that it sent are
// set, and nil means "not sent". A slug is given apart, since it never changes.
type Patch struct {
	Destination, Title, Fallback *string
	Status                       *string // StatusActive or StatusDisabled, not for a new link
	Tags                         *[]string

	UTMSource, UTMMedium, UTMCampaign, UTMTerm, UTMContent *string

	// SetExpiry says that an expiry was sent. ExpiresAt is then the moment, or
	// nil for none.
	SetExpiry bool
	ExpiresAt *time.Time
	// typedExpiry is the text that a form has instead of the moment.
	typedExpiry *string

	// Password is a new link password, used exactly as sent. RemovePassword
	// removes it.
	Password       *string
	RemovePassword bool
}

// into returns the link with the sent fields in place of its own.
func (p Patch) into(link Link) Link {
	for _, f := range []struct{ to, sent *string }{
		{&link.Destination, p.Destination}, {&link.Title, p.Title}, {&link.FallbackURL, p.Fallback},
		{&link.UTM.Source, p.UTMSource}, {&link.UTM.Medium, p.UTMMedium}, {&link.UTM.Campaign, p.UTMCampaign},
		{&link.UTM.Term, p.UTMTerm}, {&link.UTM.Content, p.UTMContent},
	} {
		if f.sent != nil {
			*f.to = *f.sent
		}
	}
	if p.Tags != nil {
		link.Tags = *p.Tags
	}
	if p.SetExpiry {
		link.ExpiresAt = p.ExpiresAt
	}
	return link
}

// CreateFrom adds a link from what a program sent, under the rules of Create.
func (s *Service) CreateFrom(ctx context.Context, actor users.User, slug string, p Patch) (Link, error) {
	link, slug, problems := s.checkNew(slug, p)
	if len(problems) > 0 {
		return Link{}, problems
	}
	return s.add(ctx, actor, slug, link, p.Password)
}

// Patch changes the fields that were sent, and no others, and returns the link
// as it is then. Only the owner may. Who is asking is checked before the input,
// so that someone who may not see the link does not learn that it exists, and
// an admin is refused rather than told what to correct. Switching on a held
// link gives ErrHeld to anyone but an admin, and nothing is saved.
func (s *Service) Patch(ctx context.Context, actor users.User, id int64, p Patch) (Link, error) {
	current, err := s.Get(ctx, actor, id)
	if err != nil {
		return Link{}, err
	}
	if !current.MayChange(actor) {
		return Link{}, ErrOwnerOnly
	}
	p, problems := s.checkChange(current, p)
	if len(problems) > 0 {
		return Link{}, problems
	}
	hash, err := s.hashPassword(ctx, p.Password)
	if err != nil {
		return Link{}, err
	}
	var changed Link
	err = s.change(ctx, actor, id, ownerOnly, func(q *sqlc.Queries, row sqlc.Link) (string, error) {
		// The link may have changed since it was read, so the fields go into the
		// locked row.
		if problem := s.expiryProblem(p, row.ExpiresAt); problem != "" {
			return "", users.FieldErrors{"expires_at": problem}
		}
		if s.sameExpiry(p, row.ExpiresAt) {
			p.SetExpiry = false
		}
		link := p.into(fromRow(row, ""))
		err := q.UpdateLink(ctx, sqlc.UpdateLinkParams{
			ID: id, Destination: link.Destination, Title: link.Title, Tags: link.Tags, Utm: link.UTM,
			ExpiresAt: link.ExpiresAt, FallbackUrl: link.FallbackURL,
		})
		if err != nil {
			return "", err
		}
		if hash != nil || p.RemovePassword {
			if err := q.SetLinkPassword(ctx, sqlc.SetLinkPasswordParams{ID: id, PasswordHash: hash}); err != nil {
				return "", err
			}
		}
		switch {
		case p.Status == nil:
		case *p.Status == StatusActive:
			_, err = s.switchOn(ctx, q, actor, row)
		default:
			_, err = s.switchOff(ctx, q, row)
		}
		if err != nil {
			return "", err
		}
		changed, err = getLink(ctx, q, actor, id)
		return eventEdited, err
	})
	if err != nil {
		return Link{}, err
	}
	return changed, nil
}

// Check says what is wrong with a new link, or with a change to current,
// without writing anything. A zero current means a new link, and only a new one
// takes a slug. Whether that slug is free is not checked.
func (s *Service) Check(current Link, slug string, p Patch) users.FieldErrors {
	if current.ID == 0 {
		_, _, problems := s.checkNew(slug, p)
		return problems
	}
	_, problems := s.checkChange(current, p)
	return problems
}

// checkNew returns a new link and its slug as they are stored, and what is wrong
// with them.
func (s *Service) checkNew(slug string, p Patch) (Link, string, users.FieldErrors) {
	if p.Destination == nil { // the one field that a link cannot do without
		p.Destination = new(string)
	}
	p, problems := s.check(p)
	if problem := s.expiryProblem(p, nil); problem != "" {
		problems["expires_at"] = problem
	}
	if p.Status != nil {
		problems["status"] = "A new link is always active. Leave out the status."
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug != "" {
		if text := slugProblem(slug); text != "" {
			problems["slug"] = text
		}
	}
	return p.into(Link{Tags: []string{}}), slug, problems // tags are stored as an empty list, not as nothing
}

// checkChange returns the fields of a change as they are stored, and what is
// wrong with them.
func (s *Service) checkChange(current Link, p Patch) (Patch, users.FieldErrors) {
	p, problems := s.check(p)
	if problem := s.expiryProblem(p, current.ExpiresAt); problem != "" {
		problems["expires_at"] = problem
	}
	if p.Status != nil && *p.Status != StatusActive && *p.Status != StatusDisabled {
		problems["status"] = "Choose active or disabled."
	}
	return p, problems
}

// expiryProblem refuses an expiry that was changed to a time that is not in the
// future. One that stays the same may have passed, so that expired links can
// still be changed.
func (s *Service) expiryProblem(p Patch, stored *time.Time) string {
	if p.SetExpiry && p.ExpiresAt != nil && !p.ExpiresAt.After(s.now()) && !s.sameExpiry(p, stored) {
		return pastExpiry
	}
	return ""
}

// sameExpiry reports whether the expiry that was sent is the stored one. A typed
// one is compared as the form showed it: the time zone may have changed since,
// or the clocks show the same time twice that night.
func (s *Service) sameExpiry(p Patch, stored *time.Time) bool {
	switch {
	case p.typedExpiry != nil:
		return strings.TrimSpace(*p.typedExpiry) == ExpiryText(stored, s.zone)
	case p.ExpiresAt == nil || stored == nil:
		return p.ExpiresAt == stored
	}
	return p.ExpiresAt.Equal(*stored)
}
