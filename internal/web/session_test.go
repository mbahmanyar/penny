package web

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSessionCookie(t *testing.T) {
	for base, want := range map[string]struct {
		name   string
		secure bool
	}{
		testBase:                {"__Host-penny_session", true},
		"http://localhost:8080": {"penny_session", false},
	} {
		_, c := newReadySite(t, base)
		if c.Name != want.name || c.Secure != want.secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" ||
			c.SameSite != http.SameSiteLaxMode || c.MaxAge != 30*24*60*60 {
			t.Errorf("%s: cookie = %+v", base, c)
		}
	}
}

func TestPagesNeedASession(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	wantStatus(t, "signed in", s.get("/app", cookie), 200)
	wantRedirect(t, "signed out", s.get("/app?a=1&b=2"), "/login?next=%2Fapp%3Fa%3D1%26b%3D2")
	wantRedirect(t, "invalid cookie", s.get("/app", &http.Cookie{Name: cookie.Name, Value: "nonsense"}), "/login?next=%2Fapp")
}

func TestDeactivationAppliesToTheNextRequest(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	if _, err := s.pool.Exec(t.Context(), "UPDATE users SET deactivated_at = now()"); err != nil {
		t.Fatal(err)
	}
	wantRedirect(t, "deactivated", s.get("/app", cookie), "/login?next=%2Fapp")
}

func TestFormAfterTheSessionEnded(t *testing.T) {
	s, cookie := newReadySite(t, testBase)
	reached := false
	s.engine.Group("/app", s.requireUser).POST("/change", func(*gin.Context) { reached = true })
	if _, err := s.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = now() - interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	wantRedirect(t, "form", s.post("/app/change", url.Values{}, cookie), "/login")
	if reached {
		t.Error("the change was made")
	}
}
