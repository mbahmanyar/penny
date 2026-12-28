// Package destination checks the addresses that links lead to, and works out
// the exact address a visitor is sent to.
package destination

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"

	"penny/internal/chars"
)

// MaxLength is the most characters a destination may have.
const MaxLength = 2048

// UTM holds the campaign labels that analytics tools read from an address.
type UTM struct {
	Source   string `json:"source,omitempty"`
	Medium   string `json:"medium,omitempty"`
	Campaign string `json:"campaign,omitempty"`
	Term     string `json:"term,omitempty"`
	Content  string `json:"content,omitempty"`
}

// Param is one UTM parameter of an address.
type Param struct{ Name, Value string }

// Params returns all five fields under their names in an address.
func (u UTM) Params() []Param {
	return []Param{
		{"utm_source", u.Source}, {"utm_medium", u.Medium}, {"utm_campaign", u.Campaign},
		{"utm_term", u.Term}, {"utm_content", u.Content},
	}
}

// Check says what is wrong with an address, or returns "". Addresses on ownHost
// are refused, because a link to Penny could lead in circles.
func Check(address, ownHost string) string {
	switch {
	case address == "":
		return "Enter the address that the link should lead to."
	case utf8.RuneCountInString(address) > MaxLength:
		return "Use at most 2,048 characters."
	case !utf8.ValidString(address):
		return "This address contains characters that cannot be used."
	case strings.ContainsFunc(address, unicode.IsControl) || strings.ContainsFunc(address, chars.ChangesDirection):
		return "This address may hold invisible characters. Type it instead of pasting it."
	}
	u, err := url.Parse(address)
	switch {
	case err != nil:
		return "This address is not valid. Check it for typing mistakes."
	case (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "":
		return "Enter a complete address that starts with https:// or http://."
	}
	host, ok := asciiHost(u.Hostname())
	if !ok {
		return "The domain in this address is not valid."
	}
	if own, _ := asciiHost(ownHost); sameHost(host, own) {
		return "A link cannot lead back to Penny itself."
	}
	return ""
}

func sameHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

// asciiHost turns a domain with other letters into the form that the internet
// uses. Plain names stay as they are: the rules for domains would refuse "_",
// which some real host names contain.
func asciiHost(host string) (string, bool) {
	if isASCII(host) {
		return host, true
	}
	ascii, err := idna.Lookup.ToASCII(host)
	return ascii, err == nil && ascii != ""
}

func isASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r > unicode.MaxASCII })
}

// Final returns the address that visitors are sent to: the destination with its
// UTM fields. It works on the text, because taking the address apart and
// building it again would reorder and rewrite parameters it should not touch.
// The address must have passed Check.
func Final(address string, utm UTM) string {
	rest, fragment, hasFragment := strings.Cut(address, "#")
	base, query, hasQuery := strings.Cut(rest, "?")

	var parts []string
	if hasQuery {
		parts = strings.Split(query, "&")
	}
	for _, p := range utm.Params() {
		if p.Value != "" {
			parts = setParam(parts, p)
			hasQuery = true
		}
	}

	final := escape(withASCIIHost(base))
	if hasQuery {
		final += "?" + escape(strings.Join(parts, "&"))
	}
	if hasFragment {
		final += "#" + escape(fragment)
	}
	return final
}

// setParam puts the value in the place of the first parameter with that name,
// and drops any others. Without one, it goes to the end.
func setParam(parts []string, p Param) []string {
	param := p.Name + "=" + url.QueryEscape(p.Value)
	if len(parts) == 1 && parts[0] == "" { // an address that ends in "?"
		return []string{param}
	}
	kept := make([]string, 0, len(parts)+1)
	placed := false
	for _, part := range parts {
		key, _, _ := strings.Cut(part, "=")
		if name, err := url.QueryUnescape(key); err != nil || name != p.Name {
			kept = append(kept, part)
		} else if !placed {
			kept = append(kept, param)
			placed = true
		}
	}
	if !placed {
		kept = append(kept, param)
	}
	return kept
}

func withASCIIHost(base string) string {
	u, err := url.Parse(base)
	if err != nil || isASCII(u.Hostname()) {
		return base
	}
	host, ok := asciiHost(u.Hostname())
	if !ok {
		return base
	}
	scheme, rest, _ := strings.Cut(base, "://")
	authority, path := rest, ""
	if i := strings.Index(rest, "/"); i >= 0 {
		authority, path = rest[:i], rest[i:]
	}
	login := authority[:strings.LastIndex(authority, "@")+1]
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	return scheme + "://" + login + host + path
}

// escape encodes what may not appear in a Location header, as browsers do when
// someone opens the address directly. Existing % codes stay as they are.
func escape(s string) string {
	const hex = "0123456789ABCDEF"
	var out strings.Builder
	for i := range len(s) {
		if c := s[i]; c <= ' ' || c > '~' || c == '"' || c == '<' || c == '>' {
			out.WriteString(string([]byte{'%', hex[c>>4], hex[c&15]}))
		} else {
			out.WriteByte(c)
		}
	}
	return out.String()
}
