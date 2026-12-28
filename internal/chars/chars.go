// Package chars names characters that Penny does not accept.
package chars

// ChangesDirection reports whether r changes the direction in which the text
// around it is shown, so that people could read something else than is there.
// Other invisible characters do not count: some scripts and emoji need them.
func ChangesDirection(r rune) bool {
	return r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}
