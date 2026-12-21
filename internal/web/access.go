package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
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
	if u, ok := s.pathUser(c); ok {
		s.render(c, http.StatusOK, "user_remove.html", view{Title: "Remove user", Narrow: true, Data: u})
	}
}

func (s *Server) removeUser(c *gin.Context) {
	if u, ok := s.pathUser(c); ok {
		actor, _ := currentUser(c)
		s.finish(c, s.users.RemoveUser(c.Request.Context(), actor, u.ID), "removed")
	}
}
