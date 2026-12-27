package links

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"penny/internal/chars"
	"penny/internal/destination"
	"penny/internal/users"
)

const (
	maxText = 200 // characters in a title or UTM field
	maxTags = 10
	maxTag  = 50 // characters in a tag
)

// Input is what a person can set about a link.
type Input struct {
	Destination string
	Slug        string // only when creating; a slug never changes
	Title       string
	Tags        string // separated by commas
	UTM         destination.UTM
	// Expires is typed as ExpiryLayout in the instance time zone; empty means
	// none. Fallback is where visitors go once the link has expired.
	Expires  string
	Fallback string
	// Password is a new link password, used exactly as typed. Empty keeps the
	// current one. RemovePassword removes it, when editing.
	Password       string
	RemovePassword bool
}

// patch is the same as fields that were sent: all of them except the slug and an
// empty password.
func (in Input) patch() Patch {
	tags := strings.Split(in.Tags, ",")
	p := Patch{
		Destination: &in.Destination, Title: &in.Title, Tags: &tags, Fallback: &in.Fallback,
		UTMSource: &in.UTM.Source, UTMMedium: &in.UTM.Medium, UTMCampaign: &in.UTM.Campaign,
		UTMTerm: &in.UTM.Term, UTMContent: &in.UTM.Content,
		SetExpiry: true, typedExpiry: &in.Expires, RemovePassword: in.RemovePassword,
	}
	if in.Password != "" {
		p.Password = &in.Password
	}
	return p
}

// hashPassword returns the hash of a new password, or nil if there is none.
// It runs before any transaction, since hashing takes a while.
func (s *Service) hashPassword(ctx context.Context, password *string) (*string, error) {
	if password == nil {
		return nil, nil
	}
	hash, err := s.hasher.Hash(ctx, *password)
	if err != nil {
		return nil, err
	}
	return &hash, nil
}

const (
	pastExpiry = "Choose a time in the future."
	// A year above 9999 cannot be written as JSON.
	farExpiry = "Choose a time before the year 10000."
)

// check holds the rules that forms and programs share. It looks only at the
// fields that were sent, and returns them as they are stored. Whether an expiry
// may lie in the past depends on the stored one.
func (s *Service) check(p Patch) (Patch, users.FieldErrors) {
	problems := users.FieldErrors{}
	address := func(text string) string { return destination.Check(text, s.ownHost) }
	for _, f := range []struct {
		name    string
		sent    **string
		problem func(string) string
	}{
		{"destination", &p.Destination, address}, {"title", &p.Title, textProblem},
		{"utm_source", &p.UTMSource, textProblem}, {"utm_medium", &p.UTMMedium, textProblem},
		{"utm_campaign", &p.UTMCampaign, textProblem}, {"utm_term", &p.UTMTerm, textProblem},
		{"utm_content", &p.UTMContent, textProblem},
		// A fallback address follows the rules of a destination. It is kept even
		// without an expiry, so that removing one for a while does not lose it.
		{"fallback_url", &p.Fallback, func(text string) string {
			if text == "" {
				return ""
			}
			return address(text)
		}},
	} {
		if *f.sent == nil {
			continue
		}
		text := strings.TrimSpace(**f.sent)
		*f.sent = &text
		if problem := f.problem(text); problem != "" {
			problems[f.name] = problem
		}
	}

	if p.Tags != nil {
		tags, problem := cleanTags(*p.Tags)
		p.Tags = &tags
		if problem != "" {
			problems["tags"] = problem
		}
	}

	if p.typedExpiry != nil {
		var problem string
		if p.ExpiresAt, problem = readExpiry(*p.typedExpiry, s.zone); problem != "" {
			problems["expires_at"] = problem
		}
	}
	if p.SetExpiry && p.ExpiresAt != nil {
		toTheMinute := p.ExpiresAt.Truncate(time.Minute).UTC()
		p.ExpiresAt = &toTheMinute
		if toTheMinute.Year() > 9999 { // the year in UTC
			problems["expires_at"] = farExpiry
		}
	}

	switch {
	case p.Password != nil && p.RemovePassword:
		problems["password"] = "Either enter a new password or remove the current one, not both."
	case p.Password != nil:
		if text := passwordProblem(*p.Password); text != "" {
			problems["password"] = text
		}
	}
	return p, problems
}

// cleanReason checks why an admin holds a link, with the rules of a title, and
// returns it as it is stored.
func cleanReason(typed string) (reason, problem string) {
	reason = strings.TrimSpace(typed)
	return reason, textProblem(reason)
}

func cleanTags(list []string) (tags []string, problem string) {
	tags = []string{} // stored as an empty list, not as nothing
	// Changing to lowercase would hide invalid text.
	if slices.ContainsFunc(list, func(tag string) bool { return !utf8.ValidString(tag) }) {
		return tags, badCharacters
	}
	for _, tag := range list {
		if strings.Contains(tag, ",") { // the forms separate tags by commas
			return tags, "Do not use a comma within a tag."
		}
		tag = cleanTag(tag)
		if tag == "" || slices.Contains(tags, tag) {
			continue
		}
		if utf8.RuneCountInString(tag) > maxTag {
			return tags, "Use at most 50 characters for each tag."
		}
		if problem := textProblem(tag); problem != "" {
			return tags, problem
		}
		tags = append(tags, tag)
	}
	if len(tags) > maxTags {
		return tags, "Use at most 10 tags."
	}
	return tags, ""
}

func cleanTag(tag string) string { return strings.ToLower(strings.TrimSpace(tag)) }

const (
	badCharacters    = "Use only letters, digits and common symbols."
	hiddenCharacters = "This text may hold invisible characters. Type it instead of pasting it."
)

func textProblem(text string) string {
	switch {
	case utf8.RuneCountInString(text) > maxText:
		return "Use at most 200 characters."
	case !utf8.ValidString(text):
		return badCharacters
	case strings.ContainsFunc(text, unicode.IsControl) || strings.ContainsFunc(text, chars.ChangesDirection):
		return hiddenCharacters
	}
	return ""
}
