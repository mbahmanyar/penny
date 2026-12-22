package config

import (
	"strings"
	"testing"
)

func TestAddressRules(t *testing.T) {
	const ranges = "192.0.2.0/24, 2001:db8::/32"
	for _, tc := range []struct {
		provider, header, trusted string
		want                      string // the header in use
		problem                   string // the setting that is named, if any
	}{
		{"", "", "", "", ""},
		{"none", "", "", "", ""},
		{"none", "X-Forwarded-For", ranges, "X-Forwarded-For", ""},
		{"cloudflare", "", ranges, "CF-Connecting-IP", ""},
		{"cloudflare", "X-Other", ranges, "X-Other", ""},
		{"arvancloud", "X-Other", ranges, "X-Other", ""},
		{"arvancloud", "", ranges, "", "CLIENT_IP_HEADER"},
		{"arvancloud", "", "", "", "CLIENT_IP_HEADER"},
		{"cloudflare", "", "", "", "TRUSTED_PROXIES"},
		{"none", "X-Forwarded-For", "", "", "TRUSTED_PROXIES"},
		{"none", "X-Forwarded-For", " , ", "", "TRUSTED_PROXIES"},
		{"none", "", ranges, "", "TRUSTED_PROXIES"},
		{"other", "", "", "", "PROXY_PROVIDER"},
		{"none", "Not a header", ranges, "", "CLIENT_IP_HEADER"},
		{"cloudflare", "", "192.0.2.1", "", "TRUSTED_PROXIES"},
		{"cloudflare", "", "0.0.0.0/0", "", "TRUSTED_PROXIES"},
		{"cloudflare", "", "::/0", "", "TRUSTED_PROXIES"},
	} {
		v := valid()
		v["PROXY_PROVIDER"], v["CLIENT_IP_HEADER"], v["TRUSTED_PROXIES"] = tc.provider, tc.header, tc.trusted
		cfg, err := Load(env(v))
		switch {
		case tc.problem == "" && err != nil:
			t.Errorf("%+v: %v", tc, err)
		case tc.problem != "" && (err == nil || !strings.Contains(err.Error(), "- "+tc.problem+" ")):
			t.Errorf("%+v: got %v", tc, err)
		case err == nil && cfg.Proxy.Header != tc.want:
			t.Errorf("%+v: header %q", tc, cfg.Proxy.Header)
		case err == nil && tc.want != "" && len(cfg.Proxy.Trusted) != 2:
			t.Errorf("%+v: trusted %v", tc, cfg.Proxy.Trusted)
		}
	}
}

func TestCountryHeader(t *testing.T) {
	const ranges = "192.0.2.0/24"
	for _, tc := range []struct {
		provider, address, country, trusted string
		want                                string // the header in use
		problems                            string // the settings that are named, in order
	}{
		{"", "", "", "", "", ""},
		{"none", "X-Forwarded-For", "", ranges, "", ""},
		{"none", "X-Forwarded-For", "X-Country", ranges, "X-Country", ""},
		{"cloudflare", "", "", ranges, "CF-IPCountry", ""},
		{"cloudflare", "", "X-Country", ranges, "X-Country", ""},
		{"cloudflare", "X-Forwarded-For", "", ranges, "CF-IPCountry", ""},
		{"arvancloud", "X-Other", "", ranges, "", ""},
		{"arvancloud", "X-Other", "X-Country", ranges, "X-Country", ""},

		{"cloudflare", "", "Not a header", ranges, "", "COUNTRY_HEADER"},
		{"cloudflare", "", "X-Country:", ranges, "", "COUNTRY_HEADER"},
		{"none", "", "X-Country", "", "", "COUNTRY_HEADER"},
		{"", "", "X-Country", "", "", "COUNTRY_HEADER"},
		{"none", "", "X-Country", ranges, "", "TRUSTED_PROXIES COUNTRY_HEADER"},
		{"none", "Not a header", "Not a header", "", "", "CLIENT_IP_HEADER TRUSTED_PROXIES COUNTRY_HEADER"},
		{"cloudflare", "", "X-Country", "", "", "TRUSTED_PROXIES"},
		// Only the first setting is missing here.
		{"arvancloud", "", "X-Country", ranges, "", "CLIENT_IP_HEADER"},
	} {
		v := valid()
		v["PROXY_PROVIDER"], v["CLIENT_IP_HEADER"], v["COUNTRY_HEADER"], v["TRUSTED_PROXIES"] = tc.provider, tc.address, tc.country, tc.trusted
		cfg, err := Load(env(v))
		var named []string
		if err != nil {
			for line := range strings.Lines(err.Error()) {
				if text, ok := strings.CutPrefix(line, "  - "); ok {
					name, _, _ := strings.Cut(text, " ")
					named = append(named, name)
				}
			}
		}
		if got := strings.Join(named, " "); got != tc.problems || cfg.Proxy.CountryHeader != tc.want {
			t.Errorf("%+v: header %q, %v", tc, cfg.Proxy.CountryHeader, err)
		}
	}
}
