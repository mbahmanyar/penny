package web

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"

	"penny/internal/qrcode"
)

// defaultPNGSize is the PNG size when none is asked for.
const defaultPNGSize = 512

// linkQR sends a link's QR code as SVG, or as PNG in one of qrcode.Sizes.
func (s *Server) linkQR(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	format, size := c.DefaultQuery("format", "svg"), 0
	if raw, given := c.GetQuery("size"); given {
		n, err := strconv.Atoi(raw)
		if err != nil || format != "png" || !slices.Contains(qrcode.Sizes, n) {
			s.notFound(c)
			return
		}
		size = n
	}
	if format != "svg" && format != "png" {
		s.notFound(c)
		return
	}
	code, err := qrcode.New(qrcode.Content(s.baseURL, link.Slug))
	if err != nil {
		s.fail(c, err)
		return
	}

	name, kind, data := link.Slug+"-qr.svg", "image/svg+xml", code.SVG()
	if format == "png" {
		if size == 0 {
			size = defaultPNGSize
		}
		if data, err = code.PNG(size); err != nil {
			s.fail(c, err)
			return
		}
		name, kind = link.Slug+"-qr-"+strconv.Itoa(size)+".png", "image/png"
	}
	if c.Query("download") == "1" {
		// Slugs contain only a-z, 0-9, - and _, so the name needs no quoting.
		c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	c.Data(http.StatusOK, kind, data)
}
