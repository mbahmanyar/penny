package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// tool is something that an assistant can do. Each call of it is one request to
// the API.
type tool struct {
	// about is what the assistant is told. Its schema only describes the inputs, and
	// nothing is checked with it.
	about *sdk.Tool
	// inputs are the names of all inputs. Any other is refused, so that nothing gets
	// to the API unseen that it would accept, such as a password.
	inputs []string
	method string
	path   string            // from /api/ on, where linkIDPart stands for the input link_id
	names  map[string]string // how the API calls an input, if not by the same name
	answer []string          // the fields that the API's answer must have
	// check says what else is wrong with the inputs, by name. It may be nil.
	check func(inputs map[string]jsontext.Value) map[string]string
}

const linkIDPart = "{link_id}"

func (t tool) creates() bool { return t.method == http.MethodPost }

func (t tool) ofLink() bool { return strings.Contains(t.path, linkIDPart) }

// tools are all that Penny offers to an assistant.
var tools = []tool{createUTMLink, listLinks, getLinkStats, getOverviewStats}

// createUTMLink has the naming rules in its description, because the assistant
// sees nothing else. Penny does not check that they are followed.
var createUTMLink = tool{
	about: &sdk.Tool{
		Name: "create_utm_link",
		Description: `Creates a short link that adds UTM fields to its destination, and returns the new link. Its id is the link_id of the other tools. ` +
			`A slug can never be changed or used again. No tool changes a link: that, and correcting a wrong UTM field, is done in Penny's dashboard.

Work out the UTM fields by these rules, so that each channel and campaign always has the same name:
- Use only lowercase letters from a to z without accents, digits from 0 to 9, and hyphens between words, like summer-sale.
- source is where the link is placed: instagram, linkedin, newsletter, google, or the name of a partner.
- medium is the kind of channel: social, email, cpc for paid ads, referral for partners, print for paper and posters.
- campaign is what the link is for, then the year if a time is named or it happens again: summer-sale-2027. Add a month only if it happens several times a year, as a number after the year, never as a word: newsletter-2027-03.
- term is only for paid search words. content tells apart several links of one campaign on the same channel: story, bio.
- Before creating a link, look at the newest links with list_links without query (it does not search UTM fields), unless you already did in this conversation. For the same thing, use their campaign, source and medium exactly, unless the person names others.
- If the person names values, use those as given. If it is not clear where the link will be used or what for, ask. Do not make up a campaign.
- Afterwards, show the person the short address and the UTM fields that you used.`,
		Annotations: &sdk.ToolAnnotations{DestructiveHint: new(false)},
		InputSchema: jsontext.Value(`{
			"type": "object",
			"properties": {
				"url": {"type": "string", "description": "Where the link leads: a complete address with https:// or http://, not on Penny's own host. At most 2048 characters."},
				"utm": {
					"type": "object",
					"description": "The UTM fields, by the rules in the description of this tool.",
					"properties": {
						"source": {"type": "string", "description": "Where the link is placed, like instagram. At most 200 characters."},
						"medium": {"type": "string", "description": "The kind of channel, like social. At most 200 characters."},
						"campaign": {"type": "string", "description": "What the link is for, like summer-sale-2027. At most 200 characters."},
						"term": {"type": "string", "description": "Paid search words only. At most 200 characters."},
						"content": {"type": "string", "description": "Tells apart links of one campaign on the same channel, like story. At most 200 characters."}
					},
					"required": ["source", "medium", "campaign"],
					"additionalProperties": false
				},
				"slug": {"type": "string", "description": "The last part of the short address: 3 to 50 of the letters a to z, digits, - and _. Capital letters become small ones, and some words are reserved. Leave it out for a random one."},
				"title": {"type": "string", "description": "A name for the person's own list. Visitors do not see it. At most 200 characters."},
				"tags": {"type": "array", "items": {"type": "string"}, "description": "At most 10 tags of at most 50 characters each, without commas. They are saved in small letters."},
				"expires_at": {"type": "string", "description": "When the link stops working: a time in the future in the form of RFC 3339, with an offset from UTC or Z, like 2030-12-31T18:00:00+01:00. It is rounded down to the minute. Leave it out for a link that does not expire."}
			},
			"required": ["url", "utm"],
			"additionalProperties": false
		}`),
	},
	inputs: []string{"url", "utm", "slug", "title", "tags", "expires_at"},
	method: http.MethodPost, path: "/api/v1/links", names: map[string]string{"url": "destination"}, answer: linkFields,
	check: checkUTM,
}

var listLinks = tool{
	about: &sdk.Tool{
		Name: "list_links",
		Description: `Lists the links of the key's owner, the newest first, each with its short address, destination, title, tags, UTM fields, status and clicks. ` +
			`A link's id is the link_id of the other tools. Its clicks are all since Penny began to count them, without bots. ` +
			`For the next page, call again with the same filters and with cursor set to next_cursor. A next_cursor of null means that there are no more links. ` +
			`No tool changes, disables or deletes a link: that is done in Penny's dashboard.`,
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: jsontext.Value(`{
			"type": "object",
			"properties": {
				"query": {"type": "string", "description": "Only links with this in their slug, title or destination."},
				"tag": {"type": "string", "description": "Only links with this tag."},
				"status": {"type": "string", "enum": ["active", "disabled", "expired"], "description": "Only links with this status."},
				"limit": {"type": "integer", "minimum": 1, "maximum": 100, "description": "How many links a page has at most. Normally 25."},
				"cursor": {"type": "string", "description": "next_cursor from the answer before, sent with the same filters. Leave it out for the first page."}
			},
			"additionalProperties": false
		}`),
	},
	inputs: []string{"query", "tag", "status", "limit", "cursor"},
	method: http.MethodGet, path: "/api/v1/links", names: map[string]string{"query": "q"}, answer: listFields,
}

// What the two tools with figures say alike: what is in them, how to read it, and
// which period they cover.
const (
	aboutFigures = `range, from, to and time_zone, which say what period is covered; clicks; unique_visitors; bot_clicks_left_out; ` +
		`clicks_over_time, by hour for 24h and by day otherwise; countries, devices, browsers, operating_systems and referrers ` +
		`(the websites that visitors came from); qr_clicks, which came from the QR code, and other_clicks, which did not.

- Clicks by bots are in no other number. bot_clicks_left_out only says how many there were.
- unique_visitors is an estimate that adds up days: someone who comes back on another day counts again.
- to in the answer is the first moment that is not covered.`

	periodInputs = `
				"range": {"type": "string", "enum": ["24h", "7d", "30d", "90d", "custom"], "description": "The period: the last 24 hours, the last 7, 30 or 90 days with today, or custom for the days from and to. Normally 30d."},
				"from": {"type": "string", "description": "The first day, like 2026-12-01. Only with range custom, which needs both from and to. Not before 2026 and not in the future."},
				"to": {"type": "string", "description": "The last day, which is included, like 2026-12-31. Only with range custom, which needs both from and to. Not before from."}`
)

var getLinkStats = tool{
	about: &sdk.Tool{
		Name:        "get_link_stats",
		Description: `Returns the click figures of one link for a period, the last 30 days unless range says otherwise: ` + aboutFigures,
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: jsontext.Value(`{
			"type": "object",
			"properties": {
				"link_id": {"type": "integer", "minimum": 1, "description": "The id of the link, as list_links and create_utm_link show it."},` +
			periodInputs + `
			},
			"required": ["link_id"],
			"additionalProperties": false
		}`),
	},
	inputs: []string{"link_id", "range", "from", "to"},
	method: http.MethodGet, path: "/api/v1/links/" + linkIDPart + "/stats", answer: figureFields,
}

var getOverviewStats = tool{
	about: &sdk.Tool{
		Name: "get_overview_stats",
		Description: `Returns the click figures of all links of the key's owner together, or of those with one tag, and of nobody else's links. ` +
			`top_links are the 10 links with the most clicks in the period, the most first, each with id (the link_id of the other tools), ` +
			`short_url, slug, title, clicks and share (of all these clicks, from 0 to 1). ` +
			`The period is the last 30 days unless range says otherwise. The other figures are: ` + aboutFigures,
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: jsontext.Value(`{
			"type": "object",
			"properties": {
				"tag": {"type": "string", "description": "Only links with this tag. Leave it out for all links."},` +
			periodInputs + `
			},
			"additionalProperties": false
		}`),
	},
	inputs: []string{"tag", "range", "from", "to"},
	method: http.MethodGet, path: "/api/v1/stats", answer: overviewFields,
}

var (
	requiredUTM = []string{"source", "medium", "campaign"}
	optionalUTM = []string{"term", "content"}
)

// checkUTM refuses a source, medium or campaign that is not there or empty, which
// the API would accept, and names that utm does not have. The API judges the
// values. No name is there twice, because reading the inputs has refused that.
func checkUTM(inputs map[string]jsontext.Value) map[string]string {
	problems := map[string]string{}
	var utm map[string]jsontext.Value
	if json.Unmarshal(inputs["utm"], &utm) != nil || utm == nil { // null gives a nil map
		problems["utm"] = noUTM
	}
	for _, name := range requiredUTM {
		var text string
		// null gives an empty text too.
		if part := utm[name]; part == nil || json.Unmarshal(part, &text) == nil && strings.TrimSpace(text) == "" {
			problems["utm."+name] = missingUTM
		}
	}
	for name := range utm {
		if !slices.Contains(requiredUTM, name) && !slices.Contains(optionalUTM, name) {
			problems["utm."+name] = unknownInput(name)
		}
	}
	return problems
}
