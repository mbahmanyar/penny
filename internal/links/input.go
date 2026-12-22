package links

import (
	"context"
	"slices"
	"strings"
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

// hashPassword returns the hash of a new password, or nil if none was typed.
// It runs before any transaction, since hashing takes a while.
func (s *Service) hashPassword(ctx context.Context, in Input) (*string, error) {
	if in.Password == "" {
		return nil, nil
	}
	hash, err := s.hasher.Hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	return &hash, nil
}

const pastExpiry = "Choose a time in the future."

// clean checks the input, apart from the slug, and returns it as it is stored.
func (s *Service) clean(in Input) (Link, users.FieldErrors) {
	problems := users.FieldErrors{}
	link := Link{Destination: strings.TrimSpace(in.Destination), Title: strings.TrimSpace(in.Title)}

	if text := destination.Check(link.Destination, s.ownHost); text != "" {
		problems["destination"] = text
	}
	if text := textProblem(link.Title); text != "" {
		problems["title"] = text
	}

	var text string
	if link.Tags, text = cleanTags(in.Tags); text != "" {
		problems["tags"] = text
	}

	link.UTM = destination.UTM{
		Source: strings.TrimSpace(in.UTM.Source), Medium: strings.TrimSpace(in.UTM.Medium),
		Campaign: strings.TrimSpace(in.UTM.Campaign), Term: strings.TrimSpace(in.UTM.Term),
		Content: strings.TrimSpace(in.UTM.Content),
	}
	for _, p := range link.UTM.Params() {
		if text := textProblem(p.Value); text != "" {
			problems[p.Name] = text
		}
	}

	if link.ExpiresAt, text = readExpiry(in.Expires, s.zone); text != "" {
		problems["expires_at"] = text
	}
	// A fallback address follows the rules of a destination. It is kept even
	// without an expiry, so that removing one for a while does not lose it.
	if link.FallbackURL = strings.TrimSpace(in.Fallback); link.FallbackURL != "" {
		if text := destination.Check(link.FallbackURL, s.ownHost); text != "" {
			problems["fallback_url"] = text
		}
	}
	switch {
	case in.Password != "" && in.RemovePassword:
		problems["password"] = "Either enter a new password or remove the current one, not both."
	case in.Password != "":
		if text := passwordProblem(in.Password); text != "" {
			problems["password"] = text
		}
	}
	link.HasPassword = in.Password != ""
	return link, problems
}

// cleanReason checks why an admin holds a link, with the rules of a title, and
// returns it as it is stored.
func cleanReason(typed string) (reason, problem string) {
	reason = strings.TrimSpace(typed)
	return reason, textProblem(reason)
}

func cleanTags(typed string) (tags []string, problem string) {
	tags = []string{}             // stored as an empty list, not as nothing
	if !utf8.ValidString(typed) { // changing to lowercase would hide it
		return tags, badCharacters
	}
	for tag := range strings.SplitSeq(typed, ",") {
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
