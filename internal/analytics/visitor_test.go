package analytics

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	webKit     = "Mozilla/5.0 (%) AppleWebKit/537.36 (KHTML, like Gecko) "
	appleKit   = "Mozilla/5.0 (%) AppleWebKit/605.1.15 (KHTML, like Gecko) "
	windows    = "Windows NT 10.0; Win64; x64"
	mac        = "Macintosh; Intel Mac OS X 10_15_7"
	linux      = "X11; Linux x86_64"
	androidTel = "Linux; Android 10; K"
	iPhone     = "iPhone; CPU iPhone OS 18_5 like Mac OS X"
	iPad       = "iPad; CPU OS 17_7 like Mac OS X"
)

// on puts a system into the start of a browser name.
func on(start, system string) string { return strings.Replace(start, "%", system, 1) }

func TestBrowsers(t *testing.T) {
	for _, tc := range []struct{ name, browser, system, device string }{
		{on(webKit, windows) + "Chrome/143.0.0.0 Safari/537.36", "Chrome", "Windows", "desktop"},
		{on(webKit, mac) + "Chrome/143.0.0.0 Safari/537.36", "Chrome", "macOS", "desktop"},
		{on(webKit, linux) + "Chrome/143.0.0.0 Safari/537.36", "Chrome", "Linux", "desktop"},
		{on(webKit, "X11; CrOS x86_64 14541.0.0") + "Chrome/143.0.0.0 Safari/537.36", "Chrome", "ChromeOS", "desktop"},
		{on(webKit, androidTel) + "Chrome/143.0.0.0 Mobile Safari/537.36", "Chrome", "Android", "mobile"},
		{on(webKit, "Linux; Android 14; SM-X710") + "Chrome/143.0.0.0 Safari/537.36", "Chrome", "Android", "tablet"},
		{on(appleKit, iPhone) + "CriOS/143.0.7499.92 Mobile/15E148 Safari/604.1", "Chrome", "iOS", "mobile"},
		{on(webKit, windows) + "Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0", "Edge", "Windows", "desktop"},
		{on(webKit, androidTel) + "Chrome/143.0.0.0 Mobile Safari/537.36 EdgA/143.0.0.0", "Edge", "Android", "mobile"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:146.0) Gecko/20100101 Firefox/146.0", "Firefox", "Windows", "desktop"},
		{"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0", "Firefox", "Linux", "desktop"},
		{"Mozilla/5.0 (Android 15; Mobile; rv:146.0) Gecko/146.0 Firefox/146.0", "Firefox", "Android", "mobile"},
		{"Mozilla/5.0 (Android 15; Tablet; rv:146.0) Gecko/146.0 Firefox/146.0", "Firefox", "Android", "tablet"},
		{on(appleKit, iPhone) + "FxiOS/146.0 Mobile/15E148 Safari/605.1.15", "Firefox", "iOS", "mobile"},
		{on(appleKit, mac) + "Version/18.5 Safari/605.1.15", "Safari", "macOS", "desktop"},
		{on(appleKit, iPhone) + "Version/18.5 Mobile/15E148 Safari/604.1", "Safari", "iOS", "mobile"},
		{on(appleKit, iPad) + "Version/17.7 Mobile/15E148 Safari/604.1", "Safari", "iOS", "tablet"},
		{on(webKit, androidTel) + "SamsungBrowser/29.0 Chrome/136.0.0.0 Mobile Safari/537.36", "Samsung Browser", "Android", "mobile"},
		{on(webKit, windows) + "Chrome/142.0.0.0 Safari/537.36 OPR/126.0.0.0", "Opera", "Windows", "desktop"},
		{on(webKit, windows) + "Chrome/142.0.0.0 Safari/537.36 Vivaldi/7.7", "Vivaldi", "Windows", "desktop"},
		{on(webKit, windows) + "Chrome/142.0.0.0 YaBrowser/25.10.0.0 Safari/537.36", "Yandex Browser", "Windows", "desktop"},
		{on(webKit, "Linux; arm_64; Android 14; SM-G998B") + "Chrome/142.0.0.0 YaBrowser/25.10.0.0.00 SA/3 Mobile Safari/537.36",
			"Yandex Browser", "Android", "mobile"},
		{on(webKit, "Linux; U; Android 13; en-US; SM-A536E Build/TP1A.220624.014") +
			"Version/4.0 Chrome/100.0.4896.58 UCBrowser/13.7.0.1318 Mobile Safari/537.36", "UC Browser", "Android", "mobile"},
		{on(appleKit, iPhone) + "Mobile/22F76 Instagram 390.0.0.28.85 (iPhone15,2; iOS 18_5; en_US; en; scale=3.00; 1179x2556; 737577177)",
			"Instagram", "iOS", "mobile"},
		{on(webKit, "Linux; Android 14; Pixel 8 Build/AP2A.240805.005; wv") +
			"Version/4.0 Chrome/143.0.0.0 Mobile Safari/537.36 Instagram 390.0.0.43.81 Android (34/14; 420dpi; 1080x2205; Google/google; Pixel 8; shiba; shiba; en_US; 737577177)",
			"Instagram", "Android", "mobile"},
	} {
		if browser, system, device, bot := identify(tc.name); browser != tc.browser || system != tc.system || device != tc.device || bot {
			t.Errorf("%s\n is %q on %q, %q, bot %v; want %q on %q, %q", tc.name, browser, system, device, bot, tc.browser, tc.system, tc.device)
		}
	}
}

func TestBots(t *testing.T) {
	for _, name := range []string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
		on(webKit, "Linux; Android 6.0.1; Nexus 5X Build/MMB29P") +
			"Chrome/143.0.0.0 Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
		"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)",
		"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)",
		"WhatsApp/2.23.20.0",
		"WhatsApp/2.2587.9 W",
		"TelegramBot (like TwitterBot)",
		"Twitterbot/1.0",
		"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)",
		"Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)",
		"LinkedInBot/1.0 (compatible; Mozilla/5.0; Apache-HttpClient +http://www.linkedin.com)",
		"Mozilla/5.0 (Windows NT 6.1; WOW64) SkypeUriPreview Preview/0.5 skype-url-preview@microsoft.com",
		// Previews in Apple's Messages.
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_11_1) AppleWebKit/601.2.4 (KHTML, like Gecko) Version/9.0.1 Safari/601.2.4 " +
			"facebookexternalhit/1.1 Facebot Twitterbot/1.0",
		on(appleKit, mac) + "Version/17.4 Safari/605.1.15 (Applebot/0.1; +http://www.apple.com/go/applebot)",
		on(webKit, "compatible") + "; GPTBot/1.2; +https://openai.com/gptbot",
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; ClaudeBot/1.0; +claudebot@anthropic.com)",
		"Mozilla/5.0 (compatible; YandexBot/3.0; +http://yandex.com/bots)",
		"DuckDuckBot/1.1; (+http://duckduckgo.com/duckduckbot.html)",
		"Mozilla/5.0 (compatible; AhrefsBot/7.0; +http://ahrefs.com/robot/)",
		"Pinterest/0.2 (+https://www.pinterest.com/bot.html)",
		on(webKit, linux) + "HeadlessChrome/143.0.0.0 Safari/537.36",
		"curl/8.17.0",
		"Go-http-client/2.0",
		"python-requests/2.32.5",
	} {
		browser, system, device, bot := identify(name)
		if !bot {
			t.Errorf("not known as a bot: %s", name)
		}
		wantListed(t, name, browser, system, device)
	}
}

// wantListed checks that nothing but Penny's own words can reach the database.
func wantListed(t *testing.T, name, browser, system, device string) {
	t.Helper()
	listed := func(names map[string]string, value string) bool {
		for _, n := range names {
			if n == value {
				return true
			}
		}
		return value == ""
	}
	if !listed(browsers, browser) || !listed(systems, system) || !slices.Contains([]string{"desktop", "mobile", "tablet", ""}, device) {
		t.Errorf("%.80q gives %q on %q, %q", name, browser, system, device)
	}
}

func TestUnknownBrowserNames(t *testing.T) {
	for _, name := range []string{"", "Acme", "Acme/1.0", "Mozilla/5.0", "\x00", "\xff\xfe", "سلام"} {
		if browser, system, device, bot := identify(name); browser != "" || system != "" || device != "" || bot {
			t.Errorf("%q gives %q on %q, %q, bot %v", name, browser, system, device, bot)
		}
	}
	for _, name := range []string{
		on(webKit, windows) + "Chrome/143.0.0.0 Safari/537.36 private-text/1.0",
		on(webKit, windows) + "Chrome/143.0.0.0 Safari/537.36 \xff\x00/1.0",
		"Android", "Android; ", "Android/", "(Linux; Android", "CrOS x86_64 ", "XiaoMi/", "Instagram", "BlackBerry/", ";;;/// ((( )))", "http://",
	} {
		browser, system, device, _ := identify(name)
		wantListed(t, name, browser, system, device)
	}
}

func TestLongTextIsCut(t *testing.T) {
	if got := cut(strings.Repeat("a", 100_000)); len(got) != 512 {
		t.Errorf("%d bytes are left", len(got))
	}
	if got := cut("short"); got != "short" {
		t.Errorf("got %q", got)
	}
}

func TestVisitorMark(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	var (
		// In Berlin, 23:00 UTC is midnight.
		morning  = time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
		evening  = time.Date(2026, 12, 22, 22, 59, 59, 0, time.UTC)
		midnight = time.Date(2026, 12, 22, 23, 0, 0, 0, time.UTC)
		ip       = netip.MustParseAddr("203.0.113.77")
	)
	m := marker{zone: berlin}
	mark := func(at time.Time, address netip.Addr, name string) string {
		return string(m.mark(Visit{Time: at, Address: address, BrowserName: name}))
	}

	first := mark(morning, ip, "Acme/1.0")
	if len(first) != 16 {
		t.Errorf("%d bytes, want 16", len(first))
	}
	if mark(evening, ip, "Acme/1.0") != first {
		t.Error("the same visitor has another mark later that day")
	}
	if mark(morning, netip.MustParseAddr("203.0.113.78"), "Acme/1.0") == first {
		t.Error("another address has the same mark")
	}
	if mark(morning, ip, "Acme/1.1") == first {
		t.Error("another browser has the same mark")
	}
	if mark(morning, netip.MustParseAddr("203.0.113.7"), "7Acme/1.0") == first {
		t.Error("address and browser name run into each other")
	}
	other := marker{zone: berlin}
	if string(other.mark(Visit{Time: morning, Address: ip, BrowserName: "Acme/1.0"})) == first {
		t.Error("another secret gives the same mark")
	}

	next := mark(midnight, ip, "Acme/1.0")
	if next == first {
		t.Error("the mark did not change at midnight in the instance time zone")
	}
	// A click from just before midnight can arrive just after it. It must not
	// bring a third secret, or everyone would count again.
	if late := mark(evening, ip, "Acme/1.0"); late != next || mark(midnight.Add(time.Hour), ip, "Acme/1.0") != next {
		t.Error("a late click changed the secret")
	}
}

// A secret must not outlive its day because the clock was wrong for a while.
func TestVisitorMarkAfterAWrongClock(t *testing.T) {
	m := marker{zone: time.UTC}
	today := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	seen := map[string]string{}
	for _, step := range []struct {
		name string
		at   time.Time
	}{
		{"before", today}, {"five days ahead", today.AddDate(0, 0, 5)}, {"corrected", today}, {"the next day", today.AddDate(0, 0, 1)},
	} {
		v := Visit{Time: step.at, Address: netip.MustParseAddr("203.0.113.77"), BrowserName: "Acme/1.0"}
		mark := string(m.mark(v))
		if earlier, found := seen[mark]; found {
			t.Errorf("%s: the secret is still that of %q", step.name, earlier)
		}
		seen[mark] = step.name
		if string(m.mark(v)) != mark {
			t.Errorf("%s: the next click has another secret", step.name)
		}
	}
}

func TestReferringSite(t *testing.T) {
	longest := strings.Repeat("a", 249) + ".com"
	for referrer, want := range map[string]string{
		"https://example.org/":                         "example.org",
		"https://example.org":                          "example.org",
		"http://News.Example.ORG:8080/a/b?q=private#x": "news.example.org",
		"HTTPS://example.org?q=1":                      "example.org",
		"https://example.org#x":                        "example.org",
		"https://example.org/%zz":                      "example.org",
		"https://example.org/\x00\xff":                 "example.org",
		"https://xn--mgbh0fb.example/":                 "xn--mgbh0fb.example",
		"https://198.51.100.7/":                        "198.51.100.7",
		"https://" + longest + "/":                     longest,
		"https://a" + longest + "/":                    "",
		"":                                             "",
		"example.org":                                  "",
		"//example.org/":                               "",
		"https:example.org":                            "",
		"https://":                                     "",
		"https:///path":                                "",
		"android-app://com.example.app/":               "",
		"ftp://example.org/":                           "",
		"https://exa mple.org/":                        "",
		"https://exa_mple.org/":                        "",
		"https://example.org:port/":                    "",
		"https://[2001:db8::1]/":                       "",
		"https://مثال.example/":                        "",
		"https://\u212aelvin.example/":                 "", // lowercase of this sign is a plain k
		"https://example\x00.org/":                     "",
		"https://example\xff.org/":                     "",
		"https://ex%61mple.org/":                       "",
		"https://ex%ffmple.org/":                       "",
		"https://links.example.com/sale":               "", // Penny itself
		"https://LINKS.example.com:8443/sale":          "",
		"http://old.example.net/sale":                  "", // the host of the request
		"https://www.links.example.com/":               "www.links.example.com",
	} {
		if got := referringSite(referrer, "links.example.com", "Old.Example.net:8080"); got != want {
			t.Errorf("%q gives %q, want %q", referrer, got, want)
		}
	}
}
