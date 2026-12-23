package web

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

func (s *Server) deactivateUser(c *gin.Context) {
	if u, ok := s.pathUser(c); ok {
		actor, _ := currentUser(c)
		s.finish(c, s.users.Deactivate(c.Request.Context(), actor, u.ID), "deactivated")
	}
}

func (s *Server) reactivateUser(c *gin.Context) {
	if u, ok := s.pathUser(c); ok {
		actor, _ := currentUser(c)
		s.finish(c, s.users.Reactivate(c.Request.Context(), actor, u.ID), "reactivated")
	}
}

func (s *Server) removeUserForm(c *gin.Context) {
	u, ok := s.pathUser(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	owned, err := s.links.CountOwned(c.Request.Context(), actor, u.ID)
	if err != nil {
		s.refused(c, err)
		return
	}
	keys, err := s.users.CountActiveKeys(c.Request.Context(), actor, u.ID)
	if err != nil {
		s.refused(c, err)
		return
	}
	s.render(c, http.StatusOK, "user_remove.html", view{Title: "Remove user", Narrow: true, Data: struct {
		Account     users.User
		Links, Keys int
	}{u, owned, keys}})
}

func (s *Server) removeUser(c *gin.Context) {
	if u, ok := s.pathUser(c); ok {
		actor, _ := currentUser(c)
		s.finish(c, s.users.RemoveUser(c.Request.Context(), actor, u.ID), "removed")
	}
}
