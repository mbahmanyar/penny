package links

import (
	"context"
	"time"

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
	link, slug, problems := s.patched(Link{}, slug, p)
	if len(problems) > 0 {
		return Link{}, problems
	}
	var password string
	if p.Password != nil {
		password = *p.Password
	}
	return s.add(ctx, actor, slug, link, password)
}

// Check says what is wrong with a new link, or with a change to current,
// without writing anything. A zero current means a new link, and only a new one
// takes a slug. Whether that slug is free is not checked.
func (s *Service) Check(current Link, slug string, p Patch) users.FieldErrors {
	_, _, problems := s.patched(current, slug, p)
	return problems
}

// patched returns the link and the slug as they would be stored, and what is
// wrong with them.
func (s *Service) patched(current Link, slug string, p Patch) (Link, string, users.FieldErrors) {
	link, problems := s.check(p.into(current), p.Password, p.RemovePassword)
	if current.ID == 0 {
		slug = s.checkNew(link, slug, problems)
		if p.Status != nil {
			problems["status"] = "A new link is always active. Leave out the status."
		}
		return link, slug, problems
	}
	// An expiry that stays the same may have passed.
	unchanged := link.ExpiresAt != nil && current.ExpiresAt != nil &&
		link.ExpiresAt.Equal(current.ExpiresAt.Truncate(time.Minute))
	if link.ExpiresAt != nil && !unchanged && !link.ExpiresAt.After(s.now()) {
		problems["expires_at"] = pastExpiry
	}
	if p.Status != nil && *p.Status != StatusActive && *p.Status != StatusDisabled {
		problems["status"] = "Choose active or disabled."
	}
	return link, "", problems
}
