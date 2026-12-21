package config

import (
	"strings"
	"testing"
)

func TestAccentColor(t *testing.T) {
	for color, ok := range map[string]bool{
		"": true, "#0a7f5a": true, "#FFCC00": true,
		"0a7f5a": false, "#abc": false, "#0a7f5g": false, "green": false, "#0a7f5a;}": false,
	} {
		v := valid()
		v["BRAND_ACCENT_COLOR"] = color
		cfg, err := Load(env(v))
		if ok && (err != nil || cfg.AccentColor != color) {
			t.Errorf("%q: %q, %v", color, cfg.AccentColor, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "BRAND_ACCENT_COLOR")) {
			t.Errorf("%q: %v", color, err)
		}
	}
}
