package config

import (
	"net/netip"
	"regexp"
	"strings"
)

// Proxy says how to find a visitor's address and country behind a CDN or reverse
// proxy.
type Proxy struct {
	// Header holds the visitor's address. Empty means that nothing is in front
	// of Penny, and the connection's own address counts.
	Header string
	// CountryHeader holds the code of the visitor's country. It may be empty, and
	// is always empty without Header.
	CountryHeader string
	// Trusted are the addresses that may set the headers.
	Trusted []netip.Prefix
}

var headerName = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func loadProxy(getenv func(string) string, problem func(name, text string)) Proxy {
	var p Proxy
	switch getenv("PROXY_PROVIDER") {
	case "", "none":
	case "cloudflare":
		p.Header, p.CountryHeader = "CF-Connecting-IP", "CF-IPCountry"
	default:
		problem("PROXY_PROVIDER", "must be none or cloudflare")
	}

	if v := getenv("CLIENT_IP_HEADER"); v != "" {
		if !headerName.MatchString(v) {
			problem("CLIENT_IP_HEADER", "must be the name of a header, for example X-Forwarded-For")
		}
		p.Header = v
	}

	list := getenv("TRUSTED_PROXIES")
	for item := range strings.SplitSeq(list, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			problem("TRUSTED_PROXIES", "must be IP ranges separated by commas, for example 192.0.2.0/24")
			break
		}
		if prefix.Bits() == 0 {
			problem("TRUSTED_PROXIES", "must not cover every address, because anyone could then fake theirs")
			break
		}
		p.Trusted = append(p.Trusted, prefix.Masked())
	}

	switch {
	case p.Header != "" && strings.Trim(list, ", ") == "":
		problem("TRUSTED_PROXIES", "is required with a proxy, or anyone could fake their address")
	case p.Header == "" && len(p.Trusted) > 0:
		problem("TRUSTED_PROXIES", "has no effect without PROXY_PROVIDER or CLIENT_IP_HEADER; set one of them or remove it")
	}

	if v := getenv("COUNTRY_HEADER"); v != "" {
		if !headerName.MatchString(v) {
			problem("COUNTRY_HEADER", "must be the name of a header, for example X-Country-Code")
		}
		if p.Header == "" {
			problem("COUNTRY_HEADER", "has no effect without PROXY_PROVIDER or CLIENT_IP_HEADER; set one of them or remove it")
		}
		p.CountryHeader = v
	}
	return p
}
