// Package config reads and checks Penny's settings.
package config

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds every setting, already checked.
type Config struct {
	// BaseURL has a scheme and a lowercase host, without a default port or path.
	BaseURL     *url.URL
	DatabaseURL string
	ListenAddr  string
}

// Load reads the settings through getenv. The error lists every missing or
// invalid setting, and never contains a secret value.
func Load(getenv func(string) string) (Config, error) {
	var problems []string
	problem := func(name, text string) { problems = append(problems, name+" "+text) }

	cfg := Config{ListenAddr: ":8080"}

	if v := getenv("BASE_URL"); v == "" {
		problem("BASE_URL", "is required, for example https://links.example.com")
	} else if u, ok := parseBaseURL(v); ok {
		cfg.BaseURL = u
	} else {
		problem("BASE_URL", "must be http or https with a host and no path, for example https://links.example.com")
	}

	if v := getenv("DATABASE_URL"); v == "" {
		problem("DATABASE_URL", "is required")
	} else if validDatabaseURL(v) {
		cfg.DatabaseURL = v
	} else {
		problem("DATABASE_URL", "must be a valid postgres:// URL")
	}

	if v := getenv("LISTEN_ADDR"); v != "" {
		if _, port, err := net.SplitHostPort(v); err == nil && validPort(port) {
			cfg.ListenAddr = v
		} else {
			problem("LISTEN_ADDR", "must be an address and port, for example :8080")
		}
	}

	if len(problems) > 0 {
		return Config{}, errors.New("invalid settings:\n  - " + strings.Join(problems, "\n  - "))
	}
	return cfg, nil
}

func parseBaseURL(v string) (*url.URL, bool) {
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		(u.Path != "" && u.Path != "/") || u.User != nil || strings.ContainsAny(v, "?#") ||
		(u.Port() != "" && !validPort(u.Port())) {
		return nil, false
	}
	return &url.URL{Scheme: u.Scheme, Host: NormalizeHost(u.Scheme, u.Host)}, true
}

// NormalizeHost lowercases a host and drops the scheme's default port, so that
// two spellings of the same host compare equal.
func NormalizeHost(scheme, host string) string {
	host = strings.ToLower(host)
	if scheme == "https" {
		return strings.TrimSuffix(host, ":443")
	}
	return strings.TrimSuffix(host, ":80")
}

func validDatabaseURL(v string) bool {
	if !strings.HasPrefix(v, "postgres://") && !strings.HasPrefix(v, "postgresql://") {
		return false
	}
	_, err := pgxpool.ParseConfig(v)
	return err == nil
}

func validPort(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= 65535
}
