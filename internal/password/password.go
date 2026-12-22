// Package password hashes and checks passwords with argon2id. It holds no rules
// about which passwords are acceptable; each caller has its own.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	// Memory and Passes are the cost of each hash, in KiB and passes.
	Memory       = 19 * 1024
	Passes       = 2
	argonThreads = 1
	saltSize     = 16
	keySize      = 32
)

// Hasher hashes passwords. It limits how many hashes run at once, since each
// one needs 19 MiB of memory.
type Hasher struct {
	slots chan struct{}
	// Derive computes the key. Tests replace it to count or slow down checks.
	Derive func(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte
	// Dummy is a hash that no password matches. Checking it when an account has
	// no password makes the answer take as long as for one that does.
	Dummy string
}

// NewHasher returns a hasher that runs at most slots hashes at once.
func NewHasher(slots int) *Hasher {
	return &Hasher{
		slots: make(chan struct{}, slots), Derive: argon2.IDKey,
		Dummy: encode(randomBytes(saltSize), randomBytes(keySize)),
	}
}

// Slots is how many hashes may run at once.
func (h *Hasher) Slots() int { return cap(h.slots) }

// Hash returns the encoded hash of a password, with a new random salt.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := randomBytes(saltSize)
	key, err := h.run(ctx, password, salt, Passes, Memory, argonThreads)
	if err != nil {
		return "", err
	}
	return encode(salt, key), nil
}

// Verify reports whether the password matches the encoded hash. An error means
// that the hash is damaged or that ctx ended before a slot was free.
func (h *Hasher) Verify(ctx context.Context, encoded, password string) (bool, error) {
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
	got, err := h.run(ctx, password, salt, passes, memory, threads)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func (h *Hasher) run(ctx context.Context, password string, salt []byte, passes, memory uint32, threads uint8) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
		return h.Derive([]byte(password), salt, passes, memory, threads, keySize), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func encode(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, Memory, Passes, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails
	return b
}
