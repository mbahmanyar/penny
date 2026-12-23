package web

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/links"
)

// linkAnswer is a link as the API shows it. An empty list of tags stays a list.
type linkAnswer struct {
	ID          int64       `json:"id"`
	ShortURL    string      `json:"short_url"`
	Slug        string      `json:"slug"`
	Destination string      `json:"destination"`
	Title       string      `json:"title"`
	Tags        []string    `json:"tags"`
	UTM         utmAnswer   `json:"utm"`
	Status      string      `json:"status"`
	ExpiresAt   *time.Time  `json:"expires_at"`
	FallbackURL string      `json:"fallback_url"`
	HasPassword bool        `json:"has_password"`
	Clicks      int64       `json:"clicks"`
	CreatedAt   time.Time   `json:"created_at"`
	Held        *heldAnswer `json:"disabled_by_admin"`
}

type utmAnswer struct {
	Source   string `json:"source"`
	Medium   string `json:"medium"`
	Campaign string `json:"campaign"`
	Term     string `json:"term"`
	Content  string `json:"content"`
}

type heldAnswer struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

func (s *Server) linkAnswer(link links.Link) linkAnswer {
	answer := linkAnswer{
		ID: link.ID, ShortURL: s.shortAddress(link.Slug), Slug: link.Slug, Destination: link.Destination, Title: link.Title,
		Tags: link.Tags, UTM: utmAnswer(link.UTM), Status: link.Status(time.Now()), FallbackURL: link.FallbackURL,
		HasPassword: link.HasPassword, Clicks: link.Clicks, CreatedAt: link.CreatedAt.UTC(),
	}
	if link.ExpiresAt != nil {
		at := link.ExpiresAt.UTC()
		answer.ExpiresAt = &at
	}
	if link.HeldAt != nil {
		answer.Held = &heldAnswer{At: link.HeldAt.UTC(), Reason: link.HeldReason}
	}
	return answer
}

func (s *Server) apiCreateLink(c *gin.Context) {
	_, problems, ok := s.readQuery(c)
	if !ok {
		return
	}
	fields, ok := s.readBody(c, problems)
	if !ok {
		return
	}
	var slug string
	if sent := fields.text("slug"); sent != nil {
		slug = *sent
	}
	patch := fields.patch()
	fields.refuseRest()
	if len(problems) > 0 {
		// Name everything at once. What reading found says more about a field.
		for name, problem := range apiNames(s.links.Check(links.Link{}, slug, patch)) {
			fields.add(name, problem)
		}
		s.apiError(c, codeInvalidFields, problems)
		return
	}
	actor, _ := currentUser(c)
	link, err := s.links.CreateFrom(c.Request.Context(), actor, slug, patch)
	if err != nil {
		s.apiRefused(c, err)
		return
	}
	s.sendJSON(c, http.StatusCreated, s.linkAnswer(link))
}
