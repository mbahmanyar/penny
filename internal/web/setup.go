package web

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

// redirectToSetup sends every page to setup while Penny has no admin. The API has
// no pages, and nobody has a key yet.
func (s *Server) redirectToSetup(c *gin.Context) {
	if isPublic(c) || isAPI(c) || route(c) == "/setup" || route(c) == healthPath {
		return
	}
	needed, err := s.users.NeedsSetup(c.Request.Context())
	if err != nil {
		s.fail(c, err)
	} else if needed {
		c.Redirect(http.StatusSeeOther, "/setup")
		c.Abort()
	}
}

func (s *Server) setupForm(c *gin.Context) {
	needed, err := s.users.NeedsSetup(c.Request.Context())
	switch {
	case err != nil:
		s.fail(c, err)
	case !needed:
		s.notFound(c)
	default:
		s.renderSetup(c, http.StatusOK, form{})
	}
}

func (s *Server) setup(c *gin.Context) {
	in := c.Request.PostForm
	session, err := s.users.Setup(c.Request.Context(), users.SetupInput{
		Token: in.Get("token"), Name: in.Get("name"), Email: in.Get("email"), Password: in.Get("password"),
	})
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderSetup(c, http.StatusUnprocessableEntity, form{Values: in, Problems: problems})
	case errors.Is(err, users.ErrNotFound):
		s.notFound(c)
	case err != nil:
		s.fail(c, err)
	default:
		s.signIn(c, session)
		c.Redirect(http.StatusSeeOther, "/app")
	}
}

func (s *Server) renderSetup(c *gin.Context, status int, f form) {
	s.render(c, status, "setup.html", view{Title: "Set up", Narrow: true, Data: f})
}
