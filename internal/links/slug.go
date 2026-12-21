package links

import (
	"crypto/rand"
	"regexp"
	"strings"
)

// alphabet has no i, l or o, which are easily misread.
const (
	alphabet     = "abcdefghjkmnpqrstuvwxyz23456789"
	randomLength = 7
)

var slugForm = regexp.MustCompile(`^[a-z0-9_-]{3,50}$`)

// reserved are slugs that nobody may choose: addresses that Penny uses, those
// that later versions will, and words that could pass for an official page.
var reserved = func() map[string]bool {
	words := make(map[string]bool)
	for _, w := range strings.Fields(`
		app healthz login logout set-password setup static
		api auth callback mcp oauth qr
		about account admin assets billing blog contact dashboard docs help home legal link links password penny
		privacy public register security settings signin signup status support terms user users www
	`) {
		words[w] = true
	}
	return words
}()

// Reserved reports whether nobody may use this slug.
func Reserved(slug string) bool { return reserved[strings.ToLower(slug)] }

// randomSlug returns a slug that cannot be guessed from earlier ones.
func randomSlug() string {
	// Bytes from here on would make some characters more likely than others.
	const limit = 256 - 256%len(alphabet)
	slug := make([]byte, 0, randomLength)
	var b [1]byte
	for len(slug) < randomLength {
		_, _ = rand.Read(b[:]) // never fails
		if int(b[0]) < limit {
			slug = append(slug, alphabet[int(b[0])%len(alphabet)])
		}
	}
	return string(slug)
}

const slugTaken = "This short address is already taken. Choose another one."

// slugProblem checks a slug that someone chose, already in lowercase.
func slugProblem(slug string) string {
	switch {
	case len(slug) < 3 || len(slug) > 50:
		return "Use 3 to 50 characters."
	case !slugForm.MatchString(slug):
		return "Use only the letters a to z, digits, - and _."
	case Reserved(slug):
		return "This word is reserved. Choose another one."
	}
	return ""
}
