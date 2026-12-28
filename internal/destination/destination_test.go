package destination_test

import (
	"net/url"
	"strings"
	"testing"

	"penny/internal/destination"
	"penny/internal/destination/examples"
)

func TestCheck(t *testing.T) {
	long := "https://example.com/"
	long += strings.Repeat("a", destination.MaxLength-len(long))
	for _, address := range []string{
		"https://example.com", "http://example.com/a?b=c#d", "HTTPS://Example.com/", long,
		"https://example.com/" + strings.Repeat("س", destination.MaxLength-20),
		"https://example.com/می\u200cشود?a=%E2%80%AE",
		"https://links.example.com.evil.example/", "https://sub.links.example.com/",
		"https://my_shop.example.com/", "https://münchen.example/", "https://[2001:db8::1]:8443/",
	} {
		if text := destination.Check(address, "links.example.com"); text != "" {
			t.Errorf("%.60s was refused: %s", address, text)
		}
	}
	for _, address := range []string{
		"", long + "a", "example.com", "//example.com", "ftp://example.com", "javascript:alert(1)", "https://", "https:/example.com",
		"https:example.com", "https://exa mple.com", "https://example.com/\nx", "https://example.com/\x00", "https://example.com/\xff",
		"https://example.com:port/", `https://links.example.com\@evil.example/`,
		"https://links.example.com", "http://LINKS.Example.COM/x", "https://links.example.com:8443/", "https://links.example.com./",
		"https://user@links.example.com/", "https://ｌｉｎｋｓ.example.com/", "https://links。example。com/",
		"https://example.com/\u202ex", "https://example.com/?a=\u2066", "https://example.com/#\u2069", "https://exa\u202bmple.com/",
	} {
		if destination.Check(address, "links.example.com") == "" {
			t.Errorf("%.60q was accepted", address)
		}
	}
}

func TestFinal(t *testing.T) {
	if len(examples.All) < 20 {
		t.Fatalf("only %d examples", len(examples.All))
	}
	for _, e := range examples.All {
		if text := destination.Check(e.Address, "links.example.com"); text != "" {
			t.Errorf("%s was refused: %s", e.Address, text)
		}
		got := destination.Final(e.Address, e.UTM)
		if got != e.Want {
			t.Errorf("%s\n got %s\nwant %s", e.Address, got, e.Want)
		}
		if _, err := url.Parse(got); err != nil {
			t.Errorf("%s: %v", e.Address, err)
		}
		if again := destination.Final(got, e.UTM); again != got {
			t.Errorf("%s: a second run gives %s", e.Address, again)
		}
	}
}

// Characters that nobody sees get a message that helps to find them.
func TestCheckNamesInvisibleCharacters(t *testing.T) {
	const hidden = "This address may hold invisible characters. Type it instead of pasting it."
	for address, want := range map[string]string{
		"https://example.com/\nx": hidden, "https://example.com/\x00": hidden, "https://exa\tmple.com/": hidden,
		"https://example.com/\u202ex": hidden, "https://example.com/\u2066": hidden,
		"https://example.com/\xff": "This address contains characters that cannot be used.",
	} {
		if text := destination.Check(address, "links.example.com"); text != want {
			t.Errorf("%q: %q, want %q", address, text, want)
		}
	}
}
