package users

import (
	"crypto/rand"
	_ "embed"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	minPasswordLength = 10
	maxPasswordLength = 128

	// hashesAtOnce limits sign-in and password changes. Links have their own
	// hasher, so guesses on links cannot hold up sign-in.
	hashesAtOnce = 4
)

//go:embed common_passwords.txt
var commonPasswordList string

var commonPasswords = func() map[string]struct{} {
	set := make(map[string]struct{})
	for line := range strings.Lines(commonPasswordList) {
		set[strings.TrimSpace(line)] = struct{}{}
	}
	return set
}()

// passwordProblem says what is wrong with a new password, or returns "".
func passwordProblem(password string) string {
	switch n := utf8.RuneCountInString(password); {
	case n < minPasswordLength:
		return fmt.Sprintf("Use at least %d characters.", minPasswordLength)
	case n > maxPasswordLength:
		return fmt.Sprintf("Use at most %d characters.", maxPasswordLength)
	}
	if _, common := commonPasswords[strings.ToLower(password)]; common {
		return "This password is too common. Choose one that is harder to guess."
	}
	return ""
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return b
}
