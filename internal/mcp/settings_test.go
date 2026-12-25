package mcp

import (
	"slices"
	"strings"
	"testing"
)

// testKey has the right form but was never created.
const testKey = "penny_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

// The messages of contracts/command.md.
const (
	wantNoAddress  = "PENNY_URL is required, for example https://links.example.com"
	wantBadAddress = "PENNY_URL must be the https address of your Penny without a path, for example https://links.example.com"
	wantPlainHTTP  = "PENNY_URL must start with https://, because the API key could be read on the way. Only a Penny on this computer may use http://"
	wantNoKey      = `PENNY_API_KEY is required. Create a key in Penny under "Settings"`
	wantBadKey     = `PENNY_API_KEY is not a complete Penny key. It is "penny_" and 32 more characters`
)

func env(address, key string) func(string) string {
	return func(name string) string {
		return map[string]string{"PENNY_URL": address, "PENNY_API_KEY": key}[name]
	}
}

func TestLoadSettings(t *testing.T) {
	for in, want := range map[string]string{
		"https://links.example.com":        "https://links.example.com",
		"https://links.example.com/":       "https://links.example.com",
		" \thttps://links.example.com/ \n": "https://links.example.com",
		"HTTPS://links.example.com:8443/":  "https://links.example.com:8443",
		"https://192.0.2.7":                "https://192.0.2.7",
		"http://localhost":                 "http://localhost",
		"http://LocalHost:8080/":           "http://LocalHost:8080",
		"http://127.0.0.1:8080":            "http://127.0.0.1:8080",
		"http://127.8.9.10":                "http://127.8.9.10",
		"http://[::1]:8080":                "http://[::1]:8080",
	} {
		got, err := LoadSettings(env(in, " "+testKey+"\n"))
		if err != nil || got != (Settings{Address: want, Key: testKey}) {
			t.Errorf("%q: got the address %q, %v", in, got.Address, err)
		}
	}
}

func TestLoadSettingsReadsNothingElse(t *testing.T) {
	var asked []string
	_, err := LoadSettings(func(name string) string {
		asked = append(asked, name)
		return env("https://links.example.com", testKey)(name)
	})
	slices.Sort(asked)
	if err != nil || !slices.Equal(slices.Compact(asked), []string{"PENNY_API_KEY", "PENNY_URL"}) {
		t.Errorf("asked for %v, %v", asked, err)
	}
}

func TestLoadSettingsRefusesAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    wantNoAddress,
		"  ":                                  wantNoAddress,
		"links.example.com":                   wantBadAddress,
		"links.example.com:8080":              wantBadAddress,
		"localhost:8080":                      wantBadAddress,
		"//links.example.com":                 wantBadAddress,
		"ftp://links.example.com":             wantBadAddress,
		"https://":                            wantBadAddress,
		"https://:8080":                       wantBadAddress,
		"https:links.example.com":             wantBadAddress,
		"https://links.example.com/app":       wantBadAddress,
		"https://links.example.com//":         wantBadAddress,
		"https://links.example.com/api/v1":    wantBadAddress,
		"https://links.example.com?":          wantBadAddress,
		"https://links.example.com/?q=1":      wantBadAddress,
		"https://links.example.com#":          wantBadAddress,
		"https://links.example.com/#x":        wantBadAddress,
		"https://links.example.com:99999":     wantBadAddress,
		"https://links.example.com:0":         wantBadAddress,
		"https://links.example.com:port":      wantBadAddress,
		"https://links example.com":           wantBadAddress,
		"https://name@links.example.com":      wantBadAddress,
		"https://name:word@links.example.com": wantBadAddress,
		"http://name@localhost":               wantBadAddress,
		"http://[::1%25eth0]:8080":            wantBadAddress,
		"https://[fe80::1%25eth0]":            wantBadAddress,
		"http://localhost/app":                wantBadAddress,
		"http://links.example.com":            wantPlainHTTP,
		"http://192.168.1.20:8080":            wantPlainHTTP, // a home network
		"http://10.0.0.5":                     wantPlainHTTP, // an office network
		"http://169.254.10.10":                wantPlainHTTP,
		"http://[fd00::1]":                    wantPlainHTTP,
		"http://0.0.0.0:8080":                 wantPlainHTTP,
		"http://penny:8080":                   wantPlainHTTP,
		"http://localhost.example.com":        wantPlainHTTP,
		"http://127.0.0.1.example.com":        wantPlainHTTP,
	} {
		got, err := LoadSettings(env(in, testKey))
		if err == nil || err.Error() != want || got != (Settings{}) {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
	}
}

func TestLoadSettingsRefusesKeys(t *testing.T) {
	const random = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	for in, want := range map[string]string{
		"":                                 wantNoKey,
		" \n":                              wantNoKey,
		random:                             wantBadKey,
		"penny_":                           wantBadKey,
		"penny_" + random[:31]:             wantBadKey,
		"penny_" + random + "A":            wantBadKey,
		"Penny_" + random:                  wantBadKey,
		"penny_" + strings.ToLower(random): wantBadKey,
		"penny_" + random[:31] + "1":       wantBadKey,
		"penny_" + random[:16] + " " + random[16:]: wantBadKey,
		"penny_" + random + "\nx":                  wantBadKey,
		"Bearer penny_" + random:                   wantBadKey,
	} {
		got, err := LoadSettings(env("https://links.example.com", in))
		if err == nil || err.Error() != want || got != (Settings{}) {
			t.Errorf("%q: got %v, want %s", in, err, want)
			continue
		}
		// The prefix is no secret, but no part of the rest may be shown.
		for i := range len(random) - 3 {
			if part := random[i : i+4]; strings.Contains(strings.ToUpper(err.Error()), part) {
				t.Errorf("%q: the message has the part %s of the key", in, part)
			}
		}
	}
}

func TestLoadSettingsReportsEverythingAtOnce(t *testing.T) {
	for _, tc := range []struct{ address, key, want string }{
		{"", "", wantNoAddress + "\n" + wantNoKey},
		{"http://links.example.com", testKey + "A", wantPlainHTTP + "\n" + wantBadKey},
		{testKey, "https://links.example.com", wantBadAddress + "\n" + wantBadKey}, // the two mixed up
	} {
		if _, err := LoadSettings(env(tc.address, tc.key)); err == nil || err.Error() != tc.want {
			t.Errorf("got %v, want %s", err, tc.want)
		}
	}
}
