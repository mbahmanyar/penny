package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed static
var staticFiles embed.FS

// contentTypes is fixed here because the system's own list differs per machine.
var contentTypes = map[string]string{
	".css": "text/css; charset=utf-8",
	".js":  "text/javascript; charset=utf-8",
	".svg": "image/svg+xml",
	".png": "image/png",
}

type asset struct {
	content     []byte
	contentType string
	version     string
	policy      string // a Content-Security-Policy of its own, if not empty
}

type assets struct{ byName map[string]asset }

func loadAssets() (*assets, error) {
	entries, err := staticFiles.ReadDir("static")
	if err != nil {
		return nil, err
	}
	a := &assets{byName: make(map[string]asset)}
	for _, entry := range entries {
		content, err := staticFiles.ReadFile(path.Join("static", entry.Name()))
		if err != nil {
			return nil, err
		}
		a.add(entry.Name(), content)
	}
	return a, nil
}

func (a *assets) add(name string, content []byte) {
	sum := sha256.Sum256(content)
	a.byName[name] = asset{content: content, contentType: contentTypes[path.Ext(name)], version: hex.EncodeToString(sum[:8])}
}

func (a *assets) has(name string) bool {
	_, ok := a.byName[name]
	return ok
}

// url returns an address that changes whenever the file does.
func (a *assets) url(name string) string { return "/static/" + name + "?v=" + a.byName[name].version }

func (s *Server) static(c *gin.Context) {
	file, ok := s.assets.byName[strings.TrimPrefix(c.Param("file"), "/")]
	if !ok {
		s.notFound(c)
		return
	}
	if c.Query("v") == file.version {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "no-cache")
	}
	if file.policy != "" {
		c.Header("Content-Security-Policy", file.policy)
	}
	c.Data(http.StatusOK, file.contentType, file.content)
}
