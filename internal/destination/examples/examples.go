// Package examples lists unusual destinations and where they should lead. The
// tests of the address rules, the preview and the redirect all use it.
package examples

import "penny/internal/destination"

// Example is a destination with the address that visitors should reach.
type Example struct {
	Address string
	UTM     destination.UTM
	Want    string
}

var (
	none   = destination.UTM{}
	source = destination.UTM{Source: "newsletter"}
	full   = destination.UTM{Source: "a", Medium: "b", Campaign: "c", Term: "d", Content: "e"}
)

// All holds every example.
var All = []Example{
	// Without UTM fields, nothing changes.
	{"https://example.com", none, "https://example.com"},
	{"https://example.com/?b=2&a=1&a=3&&c", none, "https://example.com/?b=2&a=1&a=3&&c"},
	{"https://example.com/p?", none, "https://example.com/p?"},
	{"https://example.com/p?x=a+b%20c%2f#", none, "https://example.com/p?x=a+b%20c%2f#"},
	{"https://example.com/p?utm_source=old", none, "https://example.com/p?utm_source=old"},

	// Adding
	{"https://example.com", source, "https://example.com?utm_source=newsletter"},
	{"https://example.com/p?", source, "https://example.com/p?utm_source=newsletter"},
	{"https://example.com/p?b=2&a=1", source, "https://example.com/p?b=2&a=1&utm_source=newsletter"},
	{"https://example.com/p", full, "https://example.com/p?utm_source=a&utm_medium=b&utm_campaign=c&utm_term=d&utm_content=e"},
	{"https://example.com/p", destination.UTM{Campaign: "Spring & Summer=50%"}, "https://example.com/p?utm_campaign=Spring+%26+Summer%3D50%25"},
	{"https://example.com/p", destination.UTM{Term: "بهار"}, "https://example.com/p?utm_term=%D8%A8%D9%87%D8%A7%D8%B1"},

	// Replacing
	{"https://shop.example.com/p?id=7&utm_source=old#reviews", source, "https://shop.example.com/p?id=7&utm_source=newsletter#reviews"},
	{"https://example.com/?utm_source=1&a=1&utm_source=2&b", source, "https://example.com/?utm_source=newsletter&a=1&b"},
	{"https://example.com/?utm%5Fsource=1&a=%zz", source, "https://example.com/?utm_source=newsletter&a=%zz"},
	{"https://example.com/?utm_source", source, "https://example.com/?utm_source=newsletter"},
	{"https://example.com/?UTM_Source=1&my_utm_source=2", source, "https://example.com/?UTM_Source=1&my_utm_source=2&utm_source=newsletter"},
	{"https://example.com/?utm_medium=mail", source, "https://example.com/?utm_medium=mail&utm_source=newsletter"},

	// Fragments
	{"https://example.com/#/app?utm_source=x", source, "https://example.com/?utm_source=newsletter#/app?utm_source=x"},
	{"https://example.com/a#b#c", source, "https://example.com/a?utm_source=newsletter#b#c"},

	// Other letters and characters
	{"https://example.com/کتاب?نام=بهار#بخش", none, "https://example.com/%DA%A9%D8%AA%D8%A7%D8%A8?%D9%86%D8%A7%D9%85=%D8%A8%D9%87%D8%A7%D8%B1#%D8%A8%D8%AE%D8%B4"},
	{"https://example.com/a b?c=d e", none, "https://example.com/a%20b?c=d%20e"},
	{`https://example.com/?q="<x>"`, none, "https://example.com/?q=%22%3Cx%3E%22"},
	{"https://münchen.example/ä", source, "https://xn--mnchen-3ya.example/%C3%A4?utm_source=newsletter"},
	{"https://name:pass@münchen.example:8443?x=1", none, "https://name:pass@xn--mnchen-3ya.example:8443?x=1"},
	{"https://[2001:db8::1]:8443/a", source, "https://[2001:db8::1]:8443/a?utm_source=newsletter"},
	{"HTTPS://Example.com/A", none, "HTTPS://Example.com/A"},
}
