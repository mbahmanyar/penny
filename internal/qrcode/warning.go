package qrcode

import (
	"net/netip"
	"net/url"
	"strings"
)

// sharedAddresses is the range that carriers and some VPNs use inside their own
// networks. netip does not count it as private.
var sharedAddresses = netip.MustParsePrefix("100.64.0.0/10")

// PrintWarning says why a code for this address should not be printed, or
// returns "". A printed code can never be changed, so it must lead to an
// address that works from any phone, for good.
func PrintWarning(base *url.URL) string {
	host := strings.TrimSuffix(strings.ToLower(base.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || sharedAddresses.Contains(ip) {
			return "Penny's address is only reachable inside a private network, so phones elsewhere cannot open this code. " +
				"Do not print it until BASE_URL is the public address."
		}
	} else if local(host) {
		return "Penny's address only works on this computer or inside a local network, so phones elsewhere cannot open this " +
			"code. Do not print it until BASE_URL is the public address."
	}
	if base.Scheme != "https" {
		return "Penny's address does not use HTTPS. Do not print this code until BASE_URL starts with https://, " +
			"because the code can never be changed afterwards."
	}
	return ""
}

func local(host string) bool {
	if host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".lan", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
