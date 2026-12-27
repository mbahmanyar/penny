// Package config reads and checks Penny's settings.
package config

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/destination"
)

// Config holds every setting, already checked.
type Config struct {
	// BaseURL has a scheme and a lowercase host, without a default port or path.
	BaseURL     *url.URL
	DatabaseURL string
	ListenAddr  string
	Proxy       Proxy
	// AccentColor is #rrggbb, or empty for the neutral style.
	AccentColor string
	LogoPath    string
	// RootRedirect is where the bare domain leads, or empty for the dashboard.
	RootRedirect string
	// TimeZone is the instance time zone, in which people enter and read times.
	TimeZone *time.Location
	// APIRateLimit is how many requests each API key may make in a minute.
	APIRateLimit int
}

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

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

	cfg.Proxy = loadProxy(getenv, problem)

	if v := getenv("BRAND_ACCENT_COLOR"); v == "" || hexColor.MatchString(v) {
		cfg.AccentColor = v
	} else {
		problem("BRAND_ACCENT_COLOR", "must be a colour like #0a7f5a")
	}
	cfg.LogoPath = getenv("BRAND_LOGO_PATH")

	if v := strings.TrimSpace(getenv("ROOT_REDIRECT_URL")); v != "" {
		var ownHost string
		if cfg.BaseURL != nil {
			ownHost = cfg.BaseURL.Hostname()
		}
		if destination.Check(v, ownHost) == "" {
			cfg.RootRedirect = destination.Final(v, destination.UTM{})
		} else {
			problem("ROOT_REDIRECT_URL", "must be a complete http or https address that is not on the host in BASE_URL")
		}
	}

	cfg.TimeZone = time.UTC
	if v := strings.TrimSpace(getenv("TIMEZONE")); v != "" {
		// Go accepts "Local", which would depend on the container.
		if zone, err := time.LoadLocation(v); err == nil && v != "Local" {
			cfg.TimeZone = zone
		} else {
			problem("TIMEZONE", "must be a time zone name such as Europe/Berlin or UTC")
		}
	}

	cfg.APIRateLimit = 120
	if v := getenv("API_RATE_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.APIRateLimit = n
		} else {
			problem("API_RATE_LIMIT", "must be a whole number from 1 up, for example 120")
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

// validDatabaseURL also refuses an address that names no user or host, that has
// an "@" after the one that ends the user and password, or whose database name
// holds an "@". The driver reads an address with a "/" or "@" in its password
// like that, and then takes a part of the password for something that connection
// errors quote, such as the host or the database's name. Elsewhere in an address,
// an "@" is written as %40.
func validDatabaseURL(v string) bool {
	rest, ok := strings.CutPrefix(v, "postgres://")
	if !ok {
		rest, ok = strings.CutPrefix(v, "postgresql://")
	}
	if !ok {
		return false
	}
	parsed, err := pgxpool.ParseConfig(v)
	if err != nil || strings.Contains(parsed.ConnConfig.Database, "@") {
		return false
	}
	// The driver fills in a missing user and host, so its result cannot tell. Like
	// the driver, take what comes before an "@" for the user only if no "/" does.
	var user string
	if i := strings.IndexAny(rest, "@/"); i >= 0 && rest[i] == '@' {
		user, _, _ = strings.Cut(rest[:i], ":")
		rest = rest[i+1:]
	}
	if strings.Contains(rest, "@") {
		return false
	}
	server, query, _ := strings.Cut(rest, "?")
	server, _, _ = strings.Cut(server, "/") // host and port
	params, _ := url.ParseQuery(query)
	hasHost := server != "" && !strings.HasPrefix(server, ":")
	return (user != "" || params.Get("user") != "") && (hasHost || params.Get("host") != "")
}

func validPort(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= 65535
}
