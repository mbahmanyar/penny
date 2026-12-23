package links

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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

// hashPassword returns the hash of a new password, or nil if there is none.
// It runs before any transaction, since hashing takes a while.
func (s *Service) hashPassword(ctx context.Context, password string) (*string, error) {
	if password == "" {
		return nil, nil
	}
	hash, err := s.hasher.Hash(ctx, password)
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

// clean reads what was typed, checks it apart from the slug, and returns it as
// it is stored.
func (s *Service) clean(in Input) (Link, users.FieldErrors) {
	expiresAt, unreadable := readExpiry(in.Expires, s.zone)
	var password *string // an empty field keeps the current one
	if in.Password != "" {
		password = &in.Password
	}
	link, problems := s.check(Link{
		Destination: in.Destination, Title: in.Title, Tags: strings.Split(in.Tags, ","), UTM: in.UTM,
		ExpiresAt: expiresAt, FallbackURL: in.Fallback,
	}, password, in.RemovePassword)
	if unreadable != "" {
		problems["expires_at"] = unreadable
	}
	return link, problems
}

// check holds the rules that forms and programs share. It takes a link as
// someone wants it, with a new password or nil, and returns it as it is stored.
// Whether an expiry may lie in the past depends on the caller.
func (s *Service) check(link Link, password *string, removePassword bool) (Link, users.FieldErrors) {
	problems := users.FieldErrors{}
	link.Destination, link.Title = strings.TrimSpace(link.Destination), strings.TrimSpace(link.Title)

	if text := destination.Check(link.Destination, s.ownHost); text != "" {
		problems["destination"] = text
	}
	if text := textProblem(link.Title); text != "" {
		problems["title"] = text
	}

	var text string
	if link.Tags, text = cleanTags(link.Tags); text != "" {
		problems["tags"] = text
	}

	link.UTM = destination.UTM{
		Source: strings.TrimSpace(link.UTM.Source), Medium: strings.TrimSpace(link.UTM.Medium),
		Campaign: strings.TrimSpace(link.UTM.Campaign), Term: strings.TrimSpace(link.UTM.Term),
		Content: strings.TrimSpace(link.UTM.Content),
	}
	for _, p := range link.UTM.Params() {
		if text := textProblem(p.Value); text != "" {
			problems[p.Name] = text
		}
	}

	if link.ExpiresAt != nil {
		toTheMinute := link.ExpiresAt.Truncate(time.Minute).UTC()
		link.ExpiresAt = &toTheMinute
		if toTheMinute.Year() > 9999 { // the year in UTC
			problems["expires_at"] = farExpiry
		}
	}
	// A fallback address follows the rules of a destination. It is kept even
	// without an expiry, so that removing one for a while does not lose it.
	if link.FallbackURL = strings.TrimSpace(link.FallbackURL); link.FallbackURL != "" {
		if text := destination.Check(link.FallbackURL, s.ownHost); text != "" {
			problems["fallback_url"] = text
		}
	}
	switch {
	case password != nil && removePassword:
		problems["password"] = "Either enter a new password or remove the current one, not both."
	case password != nil:
		if text := passwordProblem(*password); text != "" {
			problems["password"] = text
		}
	}
	return link, problems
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
		if textProblem(tag) != "" {
			return tags, badCharacters
		}
		tags = append(tags, tag)
	}
	if len(tags) > maxTags {
		return tags, "Use at most 10 tags."
	}
	return tags, ""
}

func cleanTag(tag string) string { return strings.ToLower(strings.TrimSpace(tag)) }

const badCharacters = "Use only letters, digits and common symbols."

func textProblem(text string) string {
	switch {
	case utf8.RuneCountInString(text) > maxText:
		return "Use at most 200 characters."
	case !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl):
		return badCharacters
	}
	return ""
}
