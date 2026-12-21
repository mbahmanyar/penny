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
