# Implementation Plan: MCP Server

**Branch**: `feature/007-mcp-server` | **Date**: 2026-12-23 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/007-mcp-server/spec.md`

## Summary

`penny mcp` is a thin translator. It reads tool calls on standard input, sends each as one request to the API of 006, and returns the
answer. It creates links with UTM fields and reads analytics, and changes nothing else. It lives in one new package. The API gets one new
address for the overview, which the analytics service already works out for the dashboard. The database does not change. The reasons behind
each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 006; new: `github.com/modelcontextprotocol/go-sdk` 1.9.1

**Storage**: none; nothing is kept on the person's computer, and nothing new on the server

**Testing**: `go test`, with the SDK's own client against the real API handler and a real Postgres container

**Target Platform**: the connector on Windows, macOS and Linux, amd64 and arm64; the server as before

**Project Type**: command of the existing program, speaking MCP over standard input and output

**Performance Goals**: less than a tenth of a second added to a call, compared with the same request to the API

**Constraints**: only through the API; the key in no output; standard output carries nothing but the protocol; a call ends within 30 seconds

**Scale/Scope**: one person, one Penny and one key per connector; 4 tools, 2 settings; 1 new address in the API

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.2.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | One package without layers. No cache, no retries, no settings file. The only rule of its own is that three UTM fields are required. The overview reuses the dashboard's service |
| II. One binary, one database | Pass | A command of the same binary. No new storage |
| III. One service layer | Pass | Everything goes through the API. The package imports neither the services nor the database. The new address is a thin handler, and the services limit it to the key owner's links |
| IV. Links always work | Pass | The redirect route does not change. No tool changes or deletes a link |
| V. Private and safe to publish | Pass | The key comes from the environment only and is in no message. Examples use neutral addresses and no real key |
| VI. Core logic is tested | Pass | Every area in FR-027 has tests against the real API and Postgres |
| Technical constraints | Pass | The PRD names the official SDK. The connector's two settings are its own, so they are documented in the README and not in the server's `.env.example` |

**New dependency**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| `modelcontextprotocol/go-sdk` 1.9.1 (moving from MIT to Apache-2.0) | Speaks the protocol, including its older versions, and gives tests a client | Writing the protocol by hand: it still changes, and assistants support different versions |

**PRD**: sections G and H were updated with the spec, before any code.

## Project Structure

### Documentation (this feature)

```text
specs/007-mcp-server/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── api.md           # the new address for the overview
│   ├── command.md       # penny mcp: settings, output, exit codes, building
│   └── tools.md         # the four tools, their answers and errors
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/mcp/                    # new
├── settings.go                  # reads and checks PENNY_URL and PENNY_API_KEY
├── client.go                    # one request to the API, and what its answer means
├── errors.go                    # the text for each kind of failure
├── tools.go                     # names, descriptions, inputs and marks of the four tools
├── calls.go                     # turns a tool call into a request, and the answer into a result
└── server.go                    # connects the tools to standard input and output
internal/web/
├── api_figures.go               # changed: the overview; shares its figures with those of a link
├── server.go                    # changed: the route
├── openapi.yaml                 # changed: the address and its answer
└── api_access_test.go           # changed: whose links the overview covers
cmd/penny/main.go                # changed: the mcp command; run also gets standard input
go.mod, go.sum                   # changed: the SDK
README.md                        # changed: building, connecting, safety, troubleshooting; the overview in the API
```

Tests sit beside the code they test.

**Structure Decision**: one package named after the command, like the other areas. A test fails if it comes to import the database or a
service, which keeps principle III true.

## How a call runs

1. The SDK reads the call from standard input and hands over the inputs unchecked.
2. The connector refuses inputs that the tool does not have, a missing or malformed link ID, and a missing or empty source, medium or campaign.
   It names all of them, and nothing is sent.
3. It builds one request. `url` becomes `destination`, and `query` becomes `q`. All other names and values are passed on as they are.
4. It sends the request with the key, waits at most 25 seconds, and follows no redirect.
5. A success becomes the tool's answer. A failure becomes a text for the assistant, marked as an error, with the names of the tool's inputs.

Step 2 is a safety rule, not a convenience: the API accepts `password` and `fallback_url`, so an input passed on unseen could set a link
password.

## Build order

Each step ends with passing tests.

1. **Overview in the API** (story 3): the route, its description, and the proof that a key counts only its owner's links.
2. **Connecting** (stories 1 and 2): settings, the command, the client, all kinds of failure.
3. **Creating** (story 1): `create_utm_link`, required UTM fields, naming rules, refused inputs, a read-only key.
4. **Finding and figures** (story 3): `list_links` with paging, `get_link_stats` and `get_overview_stats` with every range.
5. **Limits** (story 4): an admin's key and other people's links with every tool, the exact list of tools and marks, a search of all output
   for the key and link passwords.
6. **Documentation and final checks**: README, [quickstart.md](quickstart.md).

## Risks

- **An admin's key could count everyone's links in the overview.** `links.Filter.Owner` already limits a key to its owner. The existing test of
  all API routes only knows the list and single links, so the overview gets its own test with an admin's key and clicks on other people's links.
- **The assistant could name the same channel differently each time**, which splits a campaign in the figures. The description has fixed rules
  and tells it to look at earlier links first. Checked by hand with real requests (SC-011), because no test can prove it.
- **A link password could be set through an input that is passed on.** Each tool has a fixed list of inputs. Tests send `password` and
  `fallback_url` to every tool and check that no link was created.
- **The process could outlive the assistant on Windows**, because a waiting read of standard input cannot always be interrupted. The command
  returns when the input ends or a signal arrives, and the program then exits without waiting for that read. Checked by hand on Windows.
- **Anything else on standard output breaks the connection.** The package never prints, and the SDK's log stays off. A test reads the raw
  output of a whole session and accepts only protocol messages.
- **An error of Go's HTTP client names the address with its query**, and so search texts. Such errors are never passed on or printed; only
  their kind is used.
- **A create that broke off could be repeated by the assistant.** The text says that the result is unknown and to look first.
- **macOS and Windows may warn about a file that someone else sent**, because it is not signed. The README says so. Signing belongs to
  ready-made downloads.
- **The SDK or protocol changes.** The version is pinned, and only `internal/mcp` uses it.

## Complexity Tracking

No violations to justify.
