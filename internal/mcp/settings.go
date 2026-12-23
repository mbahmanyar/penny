// Package mcp lets an AI assistant create links and read their analytics. It
// passes the calls of an assistant on the same computer on to the API of a Penny
// that runs elsewhere. It never prints or logs.
package mcp

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Settings say which Penny to talk to, and as whom. The key is a secret.
type Settings struct {
	Address string // a scheme and a host, without a slash at the end
	Key     string
}

var keyForm = regexp.MustCompile(`^penny_[A-Z2-7]{32}$`)

// LoadSettings reads the settings through getenv. The error has a line for each
// missing or invalid one, and never quotes a value.
func LoadSettings(getenv func(string) string) (Settings, error) {
	address, addressErr := readAddress(strings.TrimSpace(getenv("PENNY_URL")))
	key := strings.TrimSpace(getenv("PENNY_API_KEY"))
	var keyErr error
	if key == "" {
		keyErr = errors.New(`PENNY_API_KEY is required. Create a key in Penny under "Settings"`)
	} else if !keyForm.MatchString(key) {
		keyErr = errors.New(`PENNY_API_KEY is not a complete Penny key. It is "penny_" and 32 more characters`)
	}
	if err := errors.Join(addressErr, keyErr); err != nil {
		return Settings{}, err
	}
	return Settings{Address: address, Key: key}, nil
}

// readAddress takes the same addresses as the server's BASE_URL, except that http
// has to stay on this computer.
func readAddress(v string) (string, error) {
	if v == "" {
		return "", errors.New("PENNY_URL is required, for example https://links.example.com")
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		strings.Contains(u.Hostname(), "%") || // a zone, which names a network card of this computer
		(u.Path != "" && u.Path != "/") || u.User != nil || strings.ContainsAny(v, "?#") ||
		(u.Port() != "" && !validPort(u.Port())) {
		return "", errors.New("PENNY_URL must be the https address of your Penny without a path, for example https://links.example.com")
	}
	if u.Scheme == "http" && !isThisComputer(u.Hostname()) {
		return "", errors.New("PENNY_URL must start with https://, because the API key could be read on the way. " +
			"Only a Penny on this computer may use http://")
	}
	return u.Scheme + "://" + u.Host, nil
}

func isThisComputer(host string) bool {
	ip, err := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || (err == nil && ip.IsLoopback())
}

func validPort(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= 65535
}
