package mcp

import (
	"encoding/json/jsontext"
	"net/http"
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
var tools []tool
