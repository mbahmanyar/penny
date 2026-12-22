package qrcode

import (
	"net/url"
	"testing"
)

func TestPrintWarning(t *testing.T) {
	for _, base := range []string{
		"http://links.example.com", "https://localhost", "https://localhost:8443", "https://x.localhost", "https://penny",
		"https://penny.local", "https://penny.internal", "https://penny.lan", "https://penny.home.arpa",
		"https://127.0.0.1", "https://10.1.2.3", "https://192.168.1.1", "https://172.16.0.1", "https://169.254.1.1",
		"https://100.64.0.1", "https://0.0.0.0", "https://[::1]", "https://[fd00::1]", "https://[fe80::1]",
	} {
		u, _ := url.Parse(base)
		if PrintWarning(u) == "" {
			t.Errorf("%s: no warning", base)
		}
	}
	for _, base := range []string{"https://links.example.com", "https://links.example.com:8443", "https://203.0.113.7",
		"https://[2001:db8::7]"} {
		u, _ := url.Parse(base)
		if text := PrintWarning(u); text != "" {
			t.Errorf("%s: %s", base, text)
		}
	}
	u, _ := url.Parse("http://links.example.com")
	if text := PrintWarning(u); text == "" || text == PrintWarning(&url.URL{Scheme: "https", Host: "localhost"}) {
		t.Error("the warning does not say why")
	}
}
