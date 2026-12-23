package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

// newKeyData is the page that shows a new key.
type newKeyData struct {
	Name string
	Key  string // the whole key, which cannot be shown again
}

func (s *Server) newKeyForm(c *gin.Context) {
	s.renderKeyForm(c, http.StatusOK, form{Values: url.Values{"scope": {users.ScopeRead}}})
}

// createKey answers with the new key itself, without a redirect: the key must
// not be in an address, and Penny keeps no copy to show later.
func (s *Server) createKey(c *gin.Context) {
	actor, _ := currentUser(c)
	in := c.Request.PostForm
	key, whole, err := s.users.CreateKey(c.Request.Context(), actor,
		users.KeyInput{Name: in.Get("name"), Scope: in.Get("scope"), ExpiresOn: in.Get("expires_on")})
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderKeyForm(c, http.StatusUnprocessableEntity, form{Values: in, Problems: problems})
	case err != nil:
		s.refused(c, err)
	default:
		s.render(c, http.StatusOK, "key_created.html",
			view{Title: "New API key", Narrow: true, Data: newKeyData{Name: key.Name, Key: whole}})
	}
}

func (s *Server) revokeKeyForm(c *gin.Context) {
	if key, ok := s.pathKey(c); ok {
		s.render(c, http.StatusOK, "key_revoke.html", view{Title: "Revoke API key", Narrow: true, Data: key})
	}
}

func (s *Server) revokeKey(c *gin.Context) {
	key, ok := s.pathKey(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	if err := s.users.RevokeKey(c.Request.Context(), actor, key.ID); err != nil {
		s.refused(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/app/settings?done=revoked")
}

// pathKey loads the person's own key named in the path, or ends the request.
func (s *Server) pathKey(c *gin.Context) (users.APIKey, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		s.notFound(c)
		return users.APIKey{}, false
	}
	actor, _ := currentUser(c)
	key, err := s.users.GetKey(c.Request.Context(), actor, id)
	if err != nil {
		s.refused(c, err)
		return users.APIKey{}, false
	}
	return key, true
}

func (s *Server) renderKeyForm(c *gin.Context, status int, f form) {
	s.render(c, status, "key_new.html", view{Title: "Create API key", Data: f})
}
