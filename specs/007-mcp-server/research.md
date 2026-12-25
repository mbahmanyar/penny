# Research: MCP Server

Based on the code as of 2026-12-23 and the source of the SDK at version 1.9.1.

## The protocol

- **Decision**: the official Go SDK, `github.com/modelcontextprotocol/go-sdk` 1.9.1, with newline-separated messages over the reader and
  writer that `run` in `cmd/penny` gets.
- **Rationale**: the PRD names it. Its `IOTransport` takes any reader and writer, so tests need no process. It needs Go 1.25, and Penny has
  1.27.
- **Alternatives considered**: writing the protocol by hand, which means following its versions ourselves.

## Checking inputs

- **Decision**: the SDK's plain `Server.AddTool`, which hands over the inputs unchecked. The connector reads the object strictly and refuses
  inputs that the tool does not have. The API checks everything else.
- **Rationale**: the typed `mcp.AddTool` checks inputs against the schema itself and answers with its own technical text. The API's messages
  name every wrong field in plain words, and one place for the rules keeps SC-003 true.
- **Consequence**: the schemas only describe the inputs. They are written by hand, with the limits from the API's description.
- **Alternatives considered**: the typed handler; passing all inputs on, which would let `password` through.

## Reading inputs

- **Decision**: `encoding/json/v2` into raw parts, as `internal/web/api_input.go` does. Parts are passed on without being interpreted.
- **Rationale**: the API sees exactly what the assistant sent, and its messages fit. A repeated name is refused.
- **Query parameters**: for the three tools that read, a text is sent without its quotes and a number as it is. `null` counts as not sent,
  because many assistants send it for inputs they leave out. An empty `query`, `tag` or `status` means no filter, as in the API.
  `true`, `false`, a list or an object is refused by the connector: "send a text", or "send a whole number" for `limit`.

## Answers

- **Decision**: a link is passed on as the API sends it, as structured content and as the same JSON in text. Figures too. What bots,
  unique visitors and the end of a period mean is in the descriptions of the tools.
- **Rationale**: links and figures then have one shape everywhere, and a newer Penny's extra fields do no harm. A year of figures has at most
  366 days, which an assistant can take.
- **Before passing on**: the answer must be JSON with the fields that make it a link, list or figures. Otherwise it did not come from Penny.
- **Alternatives considered**: sentences instead of JSON, which assistants read less reliably and which mix data with Penny's own words.

## Failures

- **Decision**: the connector writes its own text for each case, chosen by the API's error code and never by its message. Messages for single
  fields are passed on, with the tool's names.
- **Rationale**: the API speaks to programmers ("Send an API key that works, as …"). The assistant needs to know what the person can do.
- **Marked as an error in the result**, not as a protocol error, so that the assistant sees the text and can react.
- **Not from Penny**: any answer below 500 that is not in the API's form, including redirects. From 500 on, a proxy or CDN probably answered
  for a Penny that is stopped, so a call that only reads says "not reachable"; for a create, see "Unknown results". The content is never quoted.

## Unknown results

- **Decision**: a failure before a connection exists is "not reachable". After that, a create without a complete answer has an
  unknown result, and the text says to look before trying again. An error from 500 on that is not `internal` in the API's form, or a 201 that
  is not a link, counts the same.
- **Rationale**: a server or CDN may have done the work before the answer was lost.
- **No retries**: the connector has none. Go's HTTP client may resend a reading request when a kept connection turns out to be closed, which
  changes nothing. It never does this for creating once anything was sent.

## Proxies

- **Decision**: the connector ignores `HTTPS_PROXY` and similar settings and connects directly. The maintainer decided this on 2026-12-23. The
  README says so.
- **Rationale**: it reads only its own two settings and talks only to Penny.
- **Consequence**: on a network that requires a proxy, Penny cannot be reached.

## Time limits

- **Decision**: 25 seconds for a whole call, 10 of them at most for connecting.
- **Rationale**: leaves room within the 30 seconds of FR-022.

## Penny's address

- **Decision**: the form that `BASE_URL` has: scheme and host, optionally a port and one slash at the end. `http` only for `localhost` and
  loopback addresses.
- **Rationale**: the API answers only on the `BASE_URL` host, so a path can only be a mistake.
- **Not shared with `internal/config`**: its check is private, and that package pulls in the database driver. The rule is a few lines.

## The key

- **Decision**: at startup, only its form is checked: `penny_` and 32 characters from `A-Z2-7`. Whether it works shows at the first call.
- **Rationale**: catches a key that was copied incompletely. Asking the server at startup would break FR-006 when it cannot be reached.

## Marks of the tools

- **Decision**: the three tools that get something are read-only. `create_utm_link` only adds, and repeating it adds another link.
- **Rationale**: assistants use these marks to decide when to ask the person.

## The overview in the API

- **Decision**: `GET /api/v1/stats` with `tag`, `range`, `from` and `to`, answered from `analytics.Service.Overview`. The answer is that of a
  link plus `top_links`.
- **Rationale**: the service exists and is tested. `users.User.OwnLinksOnly` already limits a key to its owner's links there.
- **Alternatives considered**: adding up single links in the connector, which costs a request per link and gives wrong unique visitors, since
  one person can click on several links; `/api/v1/links/stats`, which reads like a link named "stats".

## Working out UTM fields

- **Decision**: the assistant does it, guided by the tool's description. The connector only refuses a call without a source, medium or
  campaign. The API keeps them optional.
- **Rationale**: the assistant knows the conversation, and Penny does not. Making them required keeps an assistant from skipping them.
- **Same names each time**: the description lists common channels, and has one form for dates, and tells the assistant to look at the
  newest links with `list_links` first. Without this, a real assistant gave one campaign three names. The connector does not rewrite values, so a person can choose others.
- **Alternatives considered**: a list of allowed values, which never fits everyone; deriving them from the destination in Penny, which says
  nothing about where the link will be used.

## Building for other systems

- **Decision**: `docker run` with the official Go image, `GOOS` and `GOARCH`, and the result in `bin/`, which git ignores.
- **Tried on 2026-12-23**: Windows amd64, macOS arm64 and Linux amd64 build from today's code without changes, about 42 MB each. The Windows
  file starts. The other two were not run.
- **`-buildvcs=false`** is needed, because git in the container refuses a folder that belongs to someone else.
- **Alternatives considered**: a build stage in the `Dockerfile` that exports a file, which is more to explain for the same result; a smaller
  program of its own, which the constitution rules out.
