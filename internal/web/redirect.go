package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/links"
	"penny/internal/users"
)

// lookupWait keeps visitors from waiting for a database that does not answer.
const lookupWait = 3 * time.Second

// followLink sends a visitor to the destination of a short link.
func (s *Server) followLink(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), lookupWait)
	defer cancel()
	address, err := s.links.Follow(ctx, c.Param("slug"))
	switch {
	case err == nil:
		s.sendAway(c, address)
	case errors.Is(err, users.ErrNotFound):
		s.unknownPage(c)
	case errors.Is(err, links.ErrDisabled):
		s.visitorPage(c, http.StatusGone, "Link no longer available", "This link has been switched off.")
	case errors.Is(err, links.ErrExpired):
		s.visitorPage(c, http.StatusGone, "Link no longer available", "This link has expired.")
	default:
		s.log.Error("short link failed", "request_id", c.GetString(requestIDKey), "error", err)
		s.visitorPage(c, http.StatusServiceUnavailable, "Temporarily unavailable",
			"This link cannot be opened right now. Please try again in a moment.")
	}
}

// bareDomain answers when someone opens the domain without a slug.
func (s *Server) bareDomain(c *gin.Context) {
	if s.root != "" {
		s.sendAway(c, s.root)
		return
	}
	c.Redirect(http.StatusFound, s.baseURL.String()+"/app")
}

// sendAway redirects to another site. The browser would apply Penny's own
// referrer policy to the next request as well, and the site could no longer see
// where its visitors come from.
func (s *Server) sendAway(c *gin.Context, address string) {
	c.Writer.Header().Del("Referrer-Policy")
	c.Redirect(http.StatusFound, address)
}

// shortAddress is the full address of a short link.
func (s *Server) shortAddress(slug string) string { return s.baseURL.String() + "/" + slug }
