package web

import (
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

// forwardingHeaders are the ones that proxies commonly add.
var forwardingHeaders = []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded", "Cf-Connecting-Ip"}

// visitorAddress returns the visitor's address, and whether it came from the
// configured header. The header counts only when a trusted proxy sent it.
func (s *Server) visitorAddress(c *gin.Context) (address netip.Addr, forwarded bool) {
	connection, _ := netip.ParseAddrPort(c.Request.RemoteAddr)
	address = connection.Addr().Unmap()
	if s.proxy.Header == "" || !s.trusted(address) {
		return address, false
	}
	// Each proxy adds the address it saw at the end, so the last one that is
	// not a proxy of ours is the visitor. Anything before it may be made up.
	list := strings.Split(strings.Join(c.Request.Header.Values(s.proxy.Header), ","), ",")
	for i := len(list) - 1; i >= 0; i-- {
		candidate, err := netip.ParseAddr(strings.TrimSpace(list[i]))
		if err != nil {
			return address, false
		}
		if candidate = candidate.Unmap(); !s.trusted(candidate) {
			return candidate, true
		}
	}
	return address, false
}

func (s *Server) trusted(address netip.Addr) bool {
	for _, prefix := range s.proxy.Trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

// warnAboutProxy says once if a proxy seems to be in front of Penny that the
// settings do not cover. All visitors would then share one sign-in limit.
func (s *Server) warnAboutProxy(c *gin.Context) {
	if _, forwarded := s.visitorAddress(c); forwarded {
		return
	}
	for _, name := range append([]string{s.proxy.Header}, forwardingHeaders...) {
		if name != "" && c.Request.Header.Get(name) != "" {
			s.warnOnce.Do(func() {
				s.log.Warn("A request had a forwarding header that Penny did not use. If a proxy or CDN is in front of Penny, "+
					"all visitors may be counted as one address. Check PROXY_PROVIDER, CLIENT_IP_HEADER and TRUSTED_PROXIES.",
					"header", name)
			})
			return
		}
	}
}
