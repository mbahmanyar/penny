package mcp

import (
	"testing"
)

func TestFailureTexts(t *testing.T) {
	const (
		notReachableText = "Penny could not be reached. Check that it is running and that PENNY_URL is right, then try again."
		tooManyFields    = "tags: Use at most 10 tags.\nurl: Enter a destination.\nutm.source: Use at most 200 characters."
	)
	seen := map[string]string{}
	for _, tc := range []struct {
		name    string
		f       failure
		creates string
		reads   string // empty if it is the same
	}{
		{"unknown input", failure{kind: inputRefused, fields: map[string]string{"colour": unknownInput("colour")}},
			"Nothing was sent to Penny. colour: this tool has no such input.", ""},
		{"password", failure{kind: inputRefused, fields: map[string]string{"password": unknownInput("password")}},
			"Nothing was sent to Penny. password: this tool has no such input. A link password can only be set in Penny's dashboard.", ""},
		{"missing UTM field", failure{kind: inputRefused, fields: map[string]string{"utm.campaign": missingUTM}},
			"Nothing was sent to Penny. utm.campaign: required. Work it out from what the person said, or ask.", ""},
		{"link ID", failure{kind: inputRefused, fields: map[string]string{"link_id": badLinkID}},
			"Nothing was sent to Penny. link_id: send the ID of a link, a whole number. list_links shows it.", ""},
		{"several inputs refused", failure{kind: inputRefused, fields: map[string]string{
			"utm.source": missingUTM, "password": unknownInput("password"), "fallback_url": unknownInput("fallback_url")}},
			"Nothing was sent to Penny. fallback_url: this tool has no such input. " +
				"password: this tool has no such input. A link password can only be set in Penny's dashboard. " +
				"utm.source: required. Work it out from what the person said, or ask.", ""},
		{"key not accepted", failure{kind: keyNotAccepted},
			`Penny did not accept the API key. It may be mistyped, revoked or expired. Its owner can check it in Penny under "Settings".`, ""},
		{"key may only read", failure{kind: keyOnlyReads},
			"This API key may only read, so no link was created. Creating links needs a key that may read and write.", ""},
		{"link not found", failure{kind: linkNotFound},
			"There is no link with this ID among the links of the key's owner. list_links shows their IDs.", ""},
		{"slug taken", failure{kind: slugTaken},
			"This slug is or was in use, so no link was created. Choose another one, or leave it out for a random one.", ""},
		{"inputs wrong", failure{kind: inputsWrong, fields: map[string]string{
			"utm.source": "Use at most 200 characters.", "url": "Enter a destination.", "tags": "Use at most 10 tags."}},
			"Nothing was saved. Correct these inputs:\n" + tooManyFields, "Correct these inputs:\n" + tooManyFields},
		{"wrong cursor", failure{kind: inputsWrong, fields: map[string]string{"cursor": "Send next_cursor from the page before, unchanged."}},
			"Nothing was saved. Correct these inputs:\ncursor: Send next_cursor from the page before, unchanged. Or start again without one.",
			"Correct these inputs:\ncursor: Send next_cursor from the page before, unchanged. Or start again without one."},
		{"not readable", failure{kind: notReadable},
			"Penny could not read this request, so nothing was saved. Shorten the texts and try again.",
			"Penny could not read this request. Shorten the texts and try again."},
		{"limit", failure{kind: limitReached, seconds: 12}, "Too many requests with this API key. Try again in 12 seconds.", ""},
		{"limit, one second", failure{kind: limitReached, seconds: 1}, "Too many requests with this API key. Try again in 1 second.", ""},
		{"limit, time not known", failure{kind: limitReached}, "Too many requests with this API key. Try again in a minute.", ""},
		{"not reachable", failure{kind: notReachable}, notReachableText, ""},
		{"invalid certificate", failure{kind: notReachable, badCertificate: true},
			"Penny could not be reached, because the certificate of its address is not valid. " +
				"Check that PENNY_URL is right. If it is, whoever runs Penny has to correct the certificate.", ""},
		{"not Penny", failure{kind: notPenny},
			"The address in PENNY_URL answered, but not as Penny's API. It may have moved, or a CDN may be blocking programs. Check PENNY_URL.", ""},
		{"inside Penny", failure{kind: insidePenny},
			"Something went wrong inside Penny. Try again in a moment. If it happens again, whoever runs Penny can look in its log.", ""},
		{"result unknown", failure{kind: resultUnknown},
			"Penny's answer did not arrive complete, so it is not known whether the link was created. Look with list_links before trying again.", ""},
	} {
		if tc.reads == "" {
			tc.reads = tc.creates
		}
		if got := tc.f.text(true); got != tc.creates {
			t.Errorf("%s, creating:\n got %s\nwant %s", tc.name, got, tc.creates)
		}
		if got := tc.f.text(false); got != tc.reads {
			t.Errorf("%s, reading:\n got %s\nwant %s", tc.name, got, tc.reads)
		}
		if other := seen[tc.creates]; other != "" {
			t.Errorf("%s and %s have the same text", tc.name, other)
		}
		seen[tc.creates] = tc.name
	}
}
