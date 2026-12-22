package links

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"penny/internal/attempts"
	"penny/internal/db/sqlc"
	"penny/internal/destination"
)

// UnlockLength is how long a right password keeps a link open in a browser.
const UnlockLength = 24 * time.Hour

// Wrong link passwords are limited per link and visitor address.
const (
	unlockWindow = 10 * time.Minute
	unlockLimit  = 5
	// hashesAtOnce limits link password checks. Sign-in has its own hasher, so
	// guesses on links cannot hold up sign-in.
	hashesAtOnce = 2
)

var (
	// ErrLocked means that the link has a password and the visitor has not
	// entered it.
	ErrLocked = errors.New("this link needs a password")
	// ErrWrongPassword means that the password did not match.
	ErrWrongPassword = errors.New("wrong password")
	// ErrEmptyPassword means that no password was entered. It does not count
	// as a try.
	ErrEmptyPassword = errors.New("no password entered")
)

// Proof is what a browser keeps after a right password: an expiry and a
// signature over it and the slug. The key is the link's stored password hash,
// whose random salt visitors never see. A new password has a new salt, so it
// makes every earlier proof worthless, and the server keeps nothing.
type Proof struct {
	Value   string
	Expires time.Time
}

func newProof(hash, slug string, now time.Time) Proof {
	expires := now.Add(UnlockLength).Truncate(time.Second)
	stamp := strconv.FormatInt(expires.Unix(), 10)
	return Proof{Value: stamp + "." + sign(hash, slug, stamp), Expires: expires}
}

func validProof(hash, slug, value string, now time.Time) bool {
	stamp, mark, found := strings.Cut(value, ".")
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if !found || err != nil || !now.Before(time.Unix(seconds, 0)) {
		return false
	}
	return hmac.Equal([]byte(mark), []byte(sign(hash, slug, stamp)))
}

func sign(hash, slug, stamp string) string {
	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte("penny unlock\x00" + slug + "\x00" + stamp))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Arrival is where a visit leads.
type Arrival struct {
	Address string
	// LinkID is the link to count a click for. It is 0 for a fallback address,
	// because only visits to a link's destination are counted.
	LinkID int64
}

// arrive leads to the link's own destination.
func arrive(row sqlc.Link) Arrival {
	return Arrival{Address: destination.Final(row.Destination, row.Utm), LinkID: row.ID}
}

// Visit returns where a visitor of this slug is sent to, in the order of
// checks of lookUp, with one more before the destination: a link with a password
// returns ErrLocked unless proof is valid for it.
func (s *Service) Visit(ctx context.Context, slug, proof string) (Arrival, error) {
	row, fallback, err := s.lookUp(ctx, slug)
	if err != nil || fallback != "" {
		return Arrival{Address: fallback}, err
	}
	if row.PasswordHash != nil && !validProof(*row.PasswordHash, row.Slug, proof, s.now()) {
		return Arrival{}, ErrLocked
	}
	return arrive(row), nil
}

// Unlock checks a link password. It runs the same checks as Visit first, so a
// right password never opens a deleted, disabled or expired link. A right one
// returns the destination and a proof for the visitor's browser; a link without
// a password returns its destination and no proof.
func (s *Service) Unlock(ctx context.Context, slug, password string, from netip.Addr) (Arrival, Proof, error) {
	row, fallback, err := s.lookUp(ctx, slug)
	switch {
	case err != nil || fallback != "":
		return Arrival{Address: fallback}, Proof{}, err
	case row.PasswordHash == nil:
		return arrive(row), Proof{}, nil
	case password == "":
		return Arrival{}, Proof{}, ErrEmptyPassword
	}

	try, err := s.limiter.Reserve(attempts.Rule{
		Key: "link " + strconv.FormatInt(row.ID, 10) + " " + attempts.AddressBlock(from), Limit: unlockLimit,
	})
	if err != nil {
		return Arrival{}, Proof{}, err
	}
	ok, err := s.hasher.Verify(ctx, *row.PasswordHash, password)
	switch {
	case err != nil:
		try.Cancelled()
		return Arrival{}, Proof{}, err
	case !ok:
		try.Failed()
		return Arrival{}, Proof{}, ErrWrongPassword
	}
	// A right password does not clear the count: whoever knows it is not
	// held back by it.
	try.Succeeded()
	return arrive(row), newProof(*row.PasswordHash, row.Slug, s.now()), nil
}

// passwordProblem checks a new link password. Any characters are allowed, and
// letter case and spaces count. There is no list of common passwords, since
// these are meant to be passed on.
func passwordProblem(password string) string {
	switch n := len([]rune(password)); {
	case n < 4:
		return "Use at least 4 characters."
	case n > 128:
		return "Use at most 128 characters."
	}
	if textProblem(password) != "" {
		return badCharacters
	}
	return ""
}
