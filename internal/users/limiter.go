package users

import (
	"net/netip"
	"time"

	"penny/internal/attempts"
)

// Failed sign-ins are limited per email and address together, and per address.
// Not per email alone, so a stranger cannot lock someone out of their account.
const (
	limitWindow  = 15 * time.Minute
	pairLimit    = 5
	addressLimit = 20
)

// TooManyAttempts means that a limit on failed passwords was reached.
type TooManyAttempts = attempts.TooManyAttempts

// signInRules are the limits that one sign-in counts towards. The first one is
// the pair, which a right password clears.
func signInRules(email string, from netip.Addr) []attempts.Rule {
	block := attempts.AddressBlock(from)
	return []attempts.Rule{{Key: block + " " + email, Limit: pairLimit}, {Key: block, Limit: addressLimit}}
}
