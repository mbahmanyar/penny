package web

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"penny/internal/db/dbtest"
	"penny/internal/users"
)

func brandedSite(t *testing.T, accent, logo string) *site {
	t.Helper()
	pool := dbtest.Pool(t)
	baseURL, err := url.Parse(testBase)
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	server, err := New(Options{BaseURL: baseURL, Users: users.NewService(pool, time.UTC), Ping: pool.Ping,
		Log: slog.New(slog.NewJSONHandler(logs, nil)), AccentColor: accent, LogoPath: logo})
	if err != nil {
		t.Fatal(err)
	}
	return &site{Server: server, t: t, pool: pool, logs: logs}
}

func TestTextOnAnyAccentColorIsReadable(t *testing.T) {
	for r := 0; r <= 255; r += 15 {
		for g := 0; g <= 255; g += 15 {
			for b := 0; b <= 255; b += 15 {
				color := fmt.Sprintf("#%02x%02x%02x", r, g, b)
				on, err := textOn(color)
				if err != nil {
					t.Fatal(err)
				}
				back, _ := luminance(color)
				front, _ := luminance(on)
				if c := contrast(back, front); c < 4.5 {
					t.Errorf("%s on %s: contrast %.2f", on, color, c)
				}
			}
		}
	}
}

func TestAccentStylesheet(t *testing.T) {
	s := brandedSite(t, "#ffcc00", "")
	if got := body(t, s.get("/static/brand.css")); got != ":root { --accent: #ffcc00; --on-accent: #000000; }\n" {
		t.Errorf("brand.css = %q", got)
	}
	if !strings.Contains(body(t, s.get("/setup")), s.assets.url("brand.css")) {
		t.Error("pages do not use it")
	}
	plain := brandedSite(t, "", "")
	if strings.Contains(body(t, plain.get("/setup")), "brand.css") {
		t.Error("pages without a brand link to its stylesheet")
	}
}

func TestLogo(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	svg := write("a.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	png := write("b.PNG", "\x89PNG\r\n\x1a\nrest")
	for file, served := range map[string]string{svg: "logo.svg", png: "logo.png"} {
		s := brandedSite(t, "", file)
		if !strings.Contains(body(t, s.get("/setup")), `<img src="`+s.assets.url(served)+`" alt="Penny">`) {
			t.Errorf("%s: pages do not show it", served)
		}
		if got := s.get("/static/" + served).Header.Get("Content-Security-Policy"); got != logoPolicy {
			t.Errorf("%s: policy %q", served, got)
		}
	}
	for name, file := range map[string]string{
		"missing": filepath.Join(dir, "none.svg"), "a folder": dir,
		"other type": write("c.gif", "GIF89a"), "wrong content": write("d.png", "<svg"),
		"too large": write("e.svg", "<svg"+strings.Repeat(" ", maxLogo)),
	} {
		s := brandedSite(t, "", file)
		if !strings.Contains(s.logs.String(), "BRAND_LOGO_PATH") {
			t.Errorf("%s: no warning", name)
		}
		if page := body(t, s.get("/setup")); !strings.Contains(page, `href="/app">Penny</a>`) {
			t.Errorf("%s: Penny's name is not shown", name)
		}
	}
}
