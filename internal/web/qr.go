package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"

	"penny/internal/qrcode"
	"penny/internal/users"
)

// defaultPNGSize is the PNG size when none is asked for.
const defaultPNGSize = 512

// What is wrong with a choice of picture.
const (
	badFormat = "Choose svg or png."
	badSize   = "Choose 256, 512 or 1024, and only with format=png."
)

// qrChoice reads which picture of a QR code a query asks for: SVG, or PNG in one
// of qrcode.Sizes. The size of an SVG is 0.
func qrChoice(query url.Values) (format string, size int, problems users.FieldErrors) {
	problems = users.FieldErrors{}
	format = "svg"
	if query.Has("format") {
		format = query.Get("format")
	}
	if format != "svg" && format != "png" {
		problems["format"] = badFormat
	}
	if format == "png" {
		size = defaultPNGSize
	}
	if query.Has("size") {
		n, err := strconv.Atoi(query.Get("size"))
		if err != nil || format == "svg" || !slices.Contains(qrcode.Sizes, n) {
			problems["size"] = badSize
		}
		size = n
	}
	return format, size, problems
}

// qrPicture draws a link's QR code as qrChoice read it, and returns the picture
// with its content type.
func (s *Server) qrPicture(slug, format string, size int) (kind string, data []byte, err error) {
	code, err := qrcode.New(qrcode.Content(s.baseURL, slug))
	if err != nil {
		return "", nil, err
	}
	if format == "svg" {
		return "image/svg+xml", code.SVG(), nil
	}
	data, err = code.PNG(size)
	return "image/png", data, err
}

// linkQR sends a link's QR code as SVG, or as PNG in one of qrcode.Sizes.
func (s *Server) linkQR(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	format, size, problems := qrChoice(c.Request.URL.Query())
	if len(problems) > 0 {
		s.notFound(c)
		return
	}
	kind, data, err := s.qrPicture(link.Slug, format, size)
	if err != nil {
		s.fail(c, err)
		return
	}
	if c.Query("download") == "1" {
		name := link.Slug + "-qr.svg"
		if format == "png" {
			name = link.Slug + "-qr-" + strconv.Itoa(size) + ".png"
		}
		// Slugs contain only a-z, 0-9, - and _, so the name needs no quoting.
		c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	c.Data(http.StatusOK, kind, data)
}
