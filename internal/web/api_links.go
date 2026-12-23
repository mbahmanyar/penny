package web

import (
	"net/http"
	"strconv"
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

// pageAnswer is one page of the list. NextCursor is nil on the last one.
type pageAnswer struct {
	Links      []linkAnswer `json:"links"`
	NextCursor *string      `json:"next_cursor"`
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
		s.refuseFields(c, problems, s.links.Check(links.Link{}, slug, patch))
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

func (s *Server) apiListLinks(c *gin.Context) {
	query, problems, ok := s.readQuery(c, "q", "tag", "status", "limit", "cursor")
	if !ok {
		return
	}
	filter := links.Filter{Search: query.Get("q"), Tag: query.Get("tag"), Status: query.Get("status")}
	limit := links.PageSize
	if query.Has("limit") {
		var err error
		if limit, err = strconv.Atoi(query.Get("limit")); err != nil {
			limit = 0 // the service says which numbers are allowed
		}
	}
	var after *links.Mark
	if query.Has("cursor") {
		at, ok := readCursor(query.Get("cursor"))
		if after = &at; !ok && problems["cursor"] == "" {
			problems["cursor"] = badCursor
		}
	}
	if len(problems) > 0 {
		s.refuseFields(c, problems, links.CheckList(filter.Status, limit))
		return
	}
	actor, _ := currentUser(c)
	list, next, err := s.links.ListAfter(c.Request.Context(), actor, filter, after, limit)
	if err != nil {
		s.apiRefused(c, err)
		return
	}
	answer := pageAnswer{Links: make([]linkAnswer, len(list))}
	for i, link := range list {
		answer.Links[i] = s.linkAnswer(link)
	}
	if next != nil {
		text := cursorText(*next)
		answer.NextCursor = &text
	}
	s.sendJSON(c, http.StatusOK, answer)
}

func (s *Server) apiGetLink(c *gin.Context) {
	if link, ok := s.pathLink(c); ok && s.noParams(c) {
		s.sendJSON(c, http.StatusOK, s.linkAnswer(link))
	}
}

// apiChangeLink looks the link up before it reads the request, so that a link that
// may not be seen is "not found" whatever was sent.
func (s *Server) apiChangeLink(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	_, problems, ok := s.readQuery(c)
	if !ok {
		return
	}
	fields, ok := s.readBody(c, problems)
	if !ok {
		return
	}
	patch := fields.patch()
	fields.refuseRest()
	if len(problems) > 0 {
		s.refuseFields(c, problems, s.links.Check(link, "", patch))
		return
	}
	actor, _ := currentUser(c)
	link, err := s.links.Patch(c.Request.Context(), actor, link.ID, patch)
	if err != nil {
		s.apiRefused(c, err)
		return
	}
	s.sendJSON(c, http.StatusOK, s.linkAnswer(link))
}

func (s *Server) apiDeleteLink(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok || !s.noParams(c) {
		return
	}
	actor, _ := currentUser(c)
	if err := s.links.Delete(c.Request.Context(), actor, link.ID); err != nil {
		s.apiRefused(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
