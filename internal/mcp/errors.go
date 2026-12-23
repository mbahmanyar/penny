package mcp

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// failureKind is why a call failed, as far as it matters for what to do next.
type failureKind int

const (
	inputRefused   failureKind = iota // here, before anything was sent
	keyNotAccepted                    // by Penny
	keyOnlyReads
	linkNotFound
	slugTaken
	inputsWrong
	notReadable
	limitReached
	notReachable
	notPenny      // something else answered
	insidePenny   // an error of the server
	resultUnknown // a link may have been created
)

// failure is a call that failed. It holds nothing of what was sent, of the
// settings, or of an answer that did not come from Penny.
type failure struct {
	kind   failureKind
	fields map[string]string // for inputRefused and inputsWrong: what is wrong with each input
	// seconds is for limitReached: how long to wait, or 0 if that is not known.
	seconds int
	// badCertificate is for notReachable.
	badCertificate bool
}

// What is wrong with an input that is refused here.
const (
	noUTM      = "send an object with source, medium and campaign."
	missingUTM = "required. Work it out from what the person said, or ask."
	badLinkID  = "send the ID of a link, a whole number. list_links shows it."
	notText    = "send a text."
	notWhole   = "send a whole number."
	// badArguments is for all inputs together, under the name "arguments".
	badArguments = "send one valid JSON object that has each input only once."
)

func unknownInput(name string) string {
	text := "this tool has no such input."
	if name == "password" {
		text += " A link password can only be set in Penny's dashboard."
	}
	return text
}

// text tells the assistant what is wrong and what can be done. A tool that only
// reads never saves anything, so it does not say that nothing was saved.
func (f failure) text(creates bool) string {
	switch f.kind {
	case inputRefused:
		return "Nothing was sent to Penny. " + strings.Join(f.lines(), " ")
	case keyNotAccepted:
		return `Penny did not accept the API key. It may be mistyped, revoked or expired. Its owner can check it in Penny under "Settings".`
	case keyOnlyReads:
		return "This API key may only read, so no link was created. Creating links needs a key that may read and write."
	case linkNotFound:
		return "There is no link with this ID among the links of the key's owner. list_links shows their IDs."
	case slugTaken:
		return "This slug is or was in use, so no link was created. Choose another one, or leave it out for a random one."
	case inputsWrong:
		text := "Correct these inputs:\n" + strings.Join(f.lines(), "\n")
		if creates {
			text = "Nothing was saved. " + text
		}
		return text
	case notReadable:
		if creates {
			return "Penny could not read this request, so nothing was saved. Shorten the texts and try again."
		}
		return "Penny could not read this request. Shorten the texts and try again."
	case limitReached:
		return "Too many requests with this API key. Try again in " + f.wait() + "."
	case notReachable:
		if f.badCertificate {
			return "Penny could not be reached, because the certificate of its address is not valid. " +
				"Check that PENNY_URL is right. If it is, whoever runs Penny has to correct the certificate."
		}
		return "Penny could not be reached. Check that it is running and that PENNY_URL is right, then try again."
	case notPenny:
		return "The address in PENNY_URL answered, but not as Penny's API. It may have moved, or a CDN may be blocking programs. Check PENNY_URL."
	case resultUnknown:
		return "Penny's answer did not arrive complete, so it is not known whether the link was created. Look with list_links before trying again."
	}
	return "Something went wrong inside Penny. Try again in a moment. If it happens again, whoever runs Penny can look in its log."
}

// lines are the wrong inputs, sorted by name.
func (f failure) lines() []string {
	var lines []string
	for _, name := range slices.Sorted(maps.Keys(f.fields)) {
		line := name + ": " + f.fields[name]
		if name == "cursor" && f.kind == inputsWrong {
			line += " Or start again without one."
		}
		lines = append(lines, line)
	}
	return lines
}

func (f failure) wait() string {
	switch f.seconds {
	case 0:
		return "a minute"
	case 1:
		return "1 second"
	}
	return fmt.Sprintf("%d seconds", f.seconds)
}
