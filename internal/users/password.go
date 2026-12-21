package users

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	minPasswordLength = 10
	maxPasswordLength = 128

	argonMemory  = 19 * 1024 // KiB
	argonPasses  = 2
	argonThreads = 1
	saltSize     = 16
	keySize      = 32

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

// hasher hashes passwords with argon2id. It limits how many run at once, since
// each one needs 19 MiB of memory.
type hasher struct {
	slots  chan struct{}
	derive func(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte
	// dummy is checked when an account has no password, so that the answer
	// takes as long as for one that does.
	dummy string
}

func newHasher() *hasher {
	h := &hasher{slots: make(chan struct{}, hashesAtOnce), derive: argon2.IDKey}
	h.dummy = encodeHash(randomBytes(saltSize), randomBytes(keySize))
	return h
}

func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	salt := randomBytes(saltSize)
	key, err := h.run(ctx, password, salt, argonPasses, argonMemory, argonThreads, keySize)
	if err != nil {
		return "", err
	}
	return encodeHash(salt, key), nil
}

func (h *hasher) verify(ctx context.Context, encoded, password string) (bool, error) {
	var version int
	var memory, passes uint32
	var threads uint8
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("stored password hash is damaged")
	}
	_, versionErr := fmt.Sscanf(parts[2], "v=%d", &version)
	_, paramErr := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads)
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	want, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	if err := errors.Join(versionErr, paramErr, saltErr, keyErr); err != nil || version != argon2.Version || len(want) != keySize {
		return false, errors.New("stored password hash is damaged")
	}
	got, err := h.run(ctx, password, salt, passes, memory, threads, keySize)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func (h *hasher) run(ctx context.Context, password string, salt []byte, passes, memory uint32, threads uint8, size uint32) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
		return h.derive([]byte(password), salt, passes, memory, threads, size), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func encodeHash(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonPasses, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return b
}
