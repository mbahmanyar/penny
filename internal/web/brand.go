package web

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxLogo = 1 << 20

// logoPolicy keeps an SVG logo from running scripts when it is opened directly.
const logoPolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// loadBrand adds the accent colour and logo to the static files. The colour gets
// a stylesheet of its own, because the content policy blocks inline styles.
func (s *Server) loadBrand(accent, logoPath string) error {
	if accent != "" {
		on, err := textOn(accent)
		if err != nil {
			return err
		}
		s.assets.add("brand.css", fmt.Appendf(nil, ":root { --accent: %s; --on-accent: %s; }\n", accent, on))
	}
	if logoPath != "" {
		if err := s.assets.addLogo(logoPath); err != nil {
			s.log.Warn("The logo in BRAND_LOGO_PATH cannot be used, so Penny shows its name instead.", "reason", err)
		}
	}
	return nil
}

func (a *assets) addLogo(file string) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if info.Size() > maxLogo {
		return fmt.Errorf("the file is larger than 1 MB")
	}
	content, err := os.ReadFile(file) //nolint:gosec // the operator chooses the file
	if err != nil {
		return err
	}
	kind := strings.ToLower(filepath.Ext(file))
	switch {
	case kind == ".png" && bytes.HasPrefix(content, []byte("\x89PNG\r\n\x1a\n")):
	case kind == ".svg" && bytes.Contains(content, []byte("<svg")):
	default:
		return fmt.Errorf("the file is not a PNG or SVG image")
	}
	name := "logo" + kind
	a.add(name, content)
	logo := a.byName[name]
	logo.policy = logoPolicy
	a.byName[name] = logo
	return nil
}

// logo returns the name of the logo file, or "" if there is none.
func (a *assets) logo() string {
	for _, name := range []string{"logo.svg", "logo.png"} {
		if a.has(name) {
			return name
		}
	}
	return ""
}

// textOn returns black or white, whichever is easier to read on a #rrggbb colour.
func textOn(color string) (string, error) {
	l, err := luminance(color)
	if err != nil {
		return "", err
	}
	if contrast(l, 1) >= contrast(l, 0) {
		return "#ffffff", nil
	}
	return "#000000", nil
}

// luminance and contrast follow the definitions in WCAG 2.
func luminance(color string) (float64, error) {
	rgb, err := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 24)
	if err != nil {
		return 0, fmt.Errorf("invalid colour %q", color)
	}
	channel := func(shift uint) float64 {
		v := float64(rgb>>shift&0xff) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0), nil
}

func contrast(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }
