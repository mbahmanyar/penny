package users

import (
	"net/netip"
	"time"

	"penny/internal/attempts"
)

// Failed sign-ins are limited per email and address together, per address, and
// per wide IPv6 block. Not per email alone, so a stranger cannot lock someone out
// of their account.
const (
	limitWindow  = 15 * time.Minute
	pairLimit    = 5
	addressLimit = 20
	wideLimit    = 60
)

// notAnEmail stands in the limits for every text that cannot be an email. They
// share one count, and what was typed is not kept.
const notAnEmail = "not an email"

// TooManyAttempts means that a limit on failed passwords was reached.
type TooManyAttempts = attempts.TooManyAttempts

// signInRules are the limits that one sign-in counts towards. The first one is
// the pair, which a right password clears.
func signInRules(email string, from netip.Addr) []attempts.Rule {
	block := attempts.AddressBlock(from)
	rules := []attempts.Rule{{Key: block + " " + email, Limit: pairLimit}, {Key: block, Limit: addressLimit}}
	if wide, ok := attempts.WideBlock(from); ok {
		rules = append(rules, attempts.Rule{Key: wide, Limit: wideLimit})
	}
	return rules
}
