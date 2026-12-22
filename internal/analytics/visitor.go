package analytics

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mileusna/useragent"
	"github.com/x-way/crawlerdetect"
)

// maxText is how much of a browser name, a referrer and a host is looked at.
// Visitors can send far more than any browser does.
const maxText = 512

// cut returns the first bytes of a text as a copy, so that the request it came
// from can be forgotten.
func cut(text string) string { return strings.Clone(text[:min(len(text), maxText)]) }

// browsers and systems name what can be stored, by the parser's own names. For
// unknown programs the parser returns text from the browser name itself, which
// must not reach the database.
var (
	browsers = map[string]string{
		useragent.Chrome:           "Chrome",
		useragent.Edge:             "Edge",
		useragent.Firefox:          "Firefox",
		useragent.Safari:           "Safari",
		useragent.SamsungBrowser:   "Samsung Browser",
		useragent.Opera:            "Opera",
		useragent.OperaMini:        "Opera Mini",
		useragent.OperaTouch:       "Opera",
		useragent.Vivaldi:          "Vivaldi",
		useragent.InternetExplorer: "Internet Explorer",
		"YaBrowser":                "Yandex Browser",
		"UCBrowser":                "UC Browser",
		"Huawei Browser":           "Huawei Browser",
		"Miui Browser":             "Mi Browser",
		"Android browser":          "Android Browser",
		useragent.FacebookApp:      "Facebook",
		useragent.InstagramApp:     "Instagram",
		useragent.TiktokApp:        "TikTok",
	}
	systems = map[string]string{
		useragent.Windows:  "Windows",
		useragent.MacOS:    "macOS",
		useragent.IOS:      "iOS",
		useragent.Android:  "Android",
		useragent.Linux:    "Linux",
		useragent.ChromeOS: "ChromeOS",
		useragent.Harmony:  "HarmonyOS",
	}
)

// identify works out what a browser name says. What it does not know is empty.
func identify(name string) (browser, system, device string, bot bool) {
	ua := useragent.Parse(name)
	switch {
	// The parser takes an Android tablet for a phone.
	case ua.Tablet, ua.OS == useragent.Android && !strings.Contains(name, "Mobile"):
		device = "tablet"
	case ua.Mobile:
		device = "mobile"
	case ua.Desktop:
		device = "desktop"
	}
	// On phones the parser takes these two for Chrome.
	for _, token := range []string{"YaBrowser", "UCBrowser"} {
		if strings.Contains(name, token+"/") {
			ua.Name = token
		}
	}
	return browsers[ua.Name], systems[ua.OS], device, ua.Bot || crawlerdetect.IsCrawler(name)
}

// marker makes the marks that recognise a visitor within one day. Its secret
// is never written or logged. Without it, nobody can find the address behind a
// mark, or tell that marks of two days belong to one visitor.
type marker struct {
	zone   *time.Location
	day    time.Time // of the secret, as midnight in UTC
	secret [32]byte
}

// mark returns 16 bytes that are the same for one address and browser on one
// day of the instance time zone.
func (m *marker) mark(v Visit) []byte {
	year, month, date := v.Time.In(m.zone).Date()
	day := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	// A click from just before midnight can arrive just after it, and then
	// gets the new secret. Any other day needs another one, also an earlier day
	// after the clock was wrong.
	if age := m.day.Sub(day); age != 0 && age != 24*time.Hour {
		m.day = day
		_, _ = rand.Read(m.secret[:]) // never fails
	}
	mac := hmac.New(sha256.New, m.secret[:])
	mac.Write([]byte(v.Address.String() + "\x00" + v.BrowserName))
	return mac.Sum(nil)[:16]
}

var hostForm = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`)

// referringSite returns the host of a referrer in lowercase, without its port.
// It is empty for anything but a usual web address, and for one of the hosts in
// own: a visitor who comes from Penny's password page comes from nowhere.
func referringSite(referrer string, own ...string) string {
	// Only the start is read, so that a strange path does not matter.
	scheme, rest, _ := strings.Cut(referrer, "://")
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	u, err := url.Parse(scheme + "://" + rest)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !hostForm.MatchString(u.Hostname()) {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, o := range own {
		if withPort := (&url.URL{Host: o}); strings.EqualFold(host, withPort.Hostname()) {
			return ""
		}
	}
	return host
}
