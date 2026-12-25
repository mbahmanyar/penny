package mcp

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// call does what the tool is for. A failure is a result too, because the assistant
// would not see the text of a protocol error.
func (t tool) call(ctx context.Context, c *client, arguments []byte) *sdk.CallToolResult {
	r, f := t.request(arguments)
	if f == nil {
		var answer jsontext.Value
		if answer, f = c.do(ctx, r); f == nil {
			return &sdk.CallToolResult{
				Content:           []sdk.Content{&sdk.TextContent{Text: string(answer)}},
				StructuredContent: answer,
			}
		}
		f.fields = t.inputNames(f.fields)
	}
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: f.text(t.creates())}}, IsError: true}
}

// inputNames gives what the API says about its fields the names of the inputs.
func (t tool) inputNames(fields map[string]string) map[string]string {
	named := maps.Clone(fields)
	for input, field := range t.names {
		if problem, ok := fields[field]; ok {
			delete(named, field)
			named[input] = problem
		}
	}
	return named
}

// request builds the request of a call, or refuses the inputs. Apart from what is
// checked here, it passes them on as they are: the rules are in the API.
func (t tool) request(arguments []byte) (request, *failure) {
	inputs, ok := readInputs(arguments)
	if !ok {
		return request{}, &failure{kind: inputRefused, fields: map[string]string{"arguments": badArguments}}
	}
	problems := map[string]string{}
	for name := range inputs {
		if !slices.Contains(t.inputs, name) {
			problems[name] = unknownInput(name)
		}
	}
	if t.check != nil {
		maps.Copy(problems, t.check(inputs))
	}
	r := request{method: t.method, path: t.path, ofLink: t.ofLink(), answer: t.answer}
	if r.ofLink {
		id, err := strconv.ParseInt(string(inputs["link_id"]), 10, 64)
		if err != nil || id < 1 {
			problems["link_id"] = badLinkID
		}
		r.path = strings.Replace(t.path, linkIDPart, strconv.FormatInt(id, 10), 1)
		delete(inputs, "link_id")
	}

	body, query := map[string]jsontext.Value{}, url.Values{}
	for name, part := range inputs {
		field := name
		if other, ok := t.names[name]; ok {
			field = other
		}
		if t.creates() {
			body[field] = part
		} else if text, problem := queryText(name, part); problem != "" && problems[name] == "" {
			problems[name] = problem
		} else if part.Kind() != jsontext.KindNull {
			query.Set(field, text)
		}
	}
	if len(problems) > 0 {
		return request{}, &failure{kind: inputRefused, fields: problems}
	}
	if !t.creates() {
		r.query = query
		return r, nil
	}
	// These parts were just read from JSON, so they can be written as JSON.
	r.body, _ = json.Marshal(body, json.Deterministic(true), jsontext.PreserveRawStrings(true))
	return r, nil
}

// queryText is an input as a query parameter has it, or what is wrong with it.
// null is the same as not sent, because many assistants send it for that.
func queryText(name string, part jsontext.Value) (text, problem string) {
	switch part.Kind() {
	case jsontext.KindNull:
		return "", ""
	case jsontext.KindNumber:
		return string(part), ""
	case jsontext.KindString:
		if json.Unmarshal(part, &text) == nil {
			return text, ""
		}
	}
	if name == "limit" {
		return "", notWhole
	}
	return "", notText
}

// readInputs takes the object with the inputs apart. No arguments are an empty one.
func readInputs(arguments []byte) (map[string]jsontext.Value, bool) {
	inputs := map[string]jsontext.Value{}
	if len(arguments) == 0 {
		return inputs, true
	}
	// This also refuses repeated names, invalid characters and text at the end. It
	// makes null a nil map.
	err := json.Unmarshal(arguments, &inputs)
	return inputs, err == nil
}
