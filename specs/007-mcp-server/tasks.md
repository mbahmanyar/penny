# Tasks: MCP Server

**Input**: Design documents from `/specs/007-mcp-server/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-027 and constitution principle VI. Write each story's tests first and see them fail. Where the
foundation or an earlier story already does what a test checks, the test may pass at once. Tests of the tools run against the real
API handler and a real Postgres; a small fake HTTP server stands in only for answers that Penny does not give.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

The new package `internal/mcp` is itself named `mcp`, so import the SDK's `github.com/modelcontextprotocol/go-sdk/mcp` as `sdk`.

---

## Phase 1: Setup

**Purpose**: The one new dependency.

- [X] T001 Run `go get github.com/modelcontextprotocol/go-sdk@v1.9.1`, which changes `go.mod` and `go.sum`. It stays marked indirect until T013 imports it, so do not run `go mod tidy` before that. The database, `.env.example`, `compose.yaml` and `Dockerfile` do not change in this feature

**Checkpoint**: `go test ./...` passes.

---

## Phase 2: Foundational

**Purpose**: The overview in the API, and the command `penny mcp`: settings, the request to the API, every kind of failure, and a
server that offers no tools yet. The order is that of the plan's "Build order".

### The overview in the API

- [X] T002 [P] Test `GET /api/v1/stats` (contracts/api.md), with a helper constant `statsPath = "/api/v1/stats"`. In `internal/web/api_figures_test.go`, in a time zone that is not UTC, with several links of different tags and known clicks, bots included: for `24h`, `7d`, `30d`, `90d` and `custom`, with and without `tag`, every number equals what `analytics.Service.Overview` gives the page "Analytics" for the same person; the answer has every field of a link's figures and `top_links`, each with `id`, `short_url`, `slug`, `title`, `clicks` and `share`, at most 10, the most clicks first; `30d` without a range; an empty `tag` means all; a tag that no link has, and a person without links, give zeros and `[]`, never `null`; the errors of a range are those of a link's figures, all named at once; a read-only key works; `owner`, `user_id` and other unknown or repeated parameters are 422 by name, also with an admin's key. In `internal/web/api_access_test.go`: add the route to `apiRoutes` (first request `?range=7d`, then `?tag=x` and `?range=nope`), let `TestAPIRoutesAreAllChecked` accept this address and adapt its comment, and add `TestTheOverviewCountsOnlyOwnLinks`: with an admin's key, a user's key and clicks on each other's links, held and moved links included, all figures and `top_links` count only the key owner's links, also with a tag that both use
- [X] T003 [P] Extend `internal/web/openapi_test.go` for the new address: add `"GET /api/v1/stats 200": overviewAnswer{}` to the answers in `TestTheDescriptionFitsTheAnswers`; make `wantSchema` treat the fields of an embedded struct as those of the outer one; add `"GET /api/v1/stats": 200` to `TestTheDescribedRequestsWork` (every parameter needs an `example`); add its `range` to the default and to the choices in `TestTheDescribedChoices`
- [X] T004 Add `apiOverview` to `internal/web/api_figures.go` and `api.GET("/stats", s.apiOverview)` to `internal/web/server.go`. It calls `s.readQuery(c, "tag", "range", "from", "to")` itself, with plain texts (a test reads them from the code), checks the range as `apiLinkStats` does (move that check into one function for both), and calls `s.analytics.Overview(ctx, actor, links.Filter{Tag: query.Get("tag")}, asked)`. No owner is read from the request: the key's user has `OwnLinksOnly`, so the service counts only their links. The answer `overviewAnswer` embeds `figuresAnswer`, so the two share their figures, and adds `top_links`, never `null`, with `id`, `short_url` (from `s.shortAddress`), `slug`, `title`, `clicks`, `share` (contracts/api.md; FR-017; needs T002, T003)
- [X] T005 Describe `GET /api/v1/stats` in `internal/web/openapi.yaml` under the tag "Figures and QR codes": the parameters `tag`, `range`, `from`, `to` with examples that work together, the schema and an example of the answer (all fields of `Figures` and `top_links`), and the answers 200, 400, 401, 404, 422, 429 and 500. In the section "API" of `README.md`, mention the overview across one's own links. T004 and T005 are committed together, because a test compares the routes with the description (FR-017; needs T004)

**Checkpoint**: `go test ./...` passes. The API gives the overview.

### Connecting: settings and requests

- [X] T006 [P] Test `LoadSettings(getenv)` in `internal/mcp/settings_test.go`, from data-model.md "Settings". `PENNY_URL`: "Required. `https://` with a host, optionally a port and a slash at the end. `http://` only for `localhost`, `127.0.0.0/8` and `::1`. No user name, path, query or fragment". `PENNY_API_KEY`: "Required. `penny_` and 32 characters from `A-Z2-7`. Never part of a message". "Spaces around both are ignored. All problems are reported together." Each wrong value gives exactly the message of contracts/command.md for it, one line each; an `http://` address of a home or office network is refused; no message holds the key or any part of it
- [X] T007 Implement `internal/mcp/settings.go`: the type `Settings` (the address without the slash at the end, and the key) and `LoadSettings`, which reads only these two variables and joins the problems into one error. Do not import `internal/config` (research.md "Penny's address"; FR-002 to FR-005; needs T006)
- [X] T008 [P] Test the failure texts in `internal/mcp/errors_test.go`: each kind of data-model.md "Failure" gives its text of contracts/tools.md "Errors", all different. `Nothing was saved. Correct these inputs:` is followed by one line for each field, sorted by name, such as `utm.source: Use at most 200 characters.`; for a tool that only reads, "Nothing was saved. " and ", so nothing was saved" are left out; a wrong `cursor` adds that one should start again without one; a limit names the seconds; an invalid certificate is named as the reason for "not reachable"; unknown inputs are all named, and `password` adds that it can only be set in the dashboard; a missing UTM field adds "Work it out from what the person said, or ask."
- [X] T009 Implement `internal/mcp/errors.go`: a type for a failure (its kind, the fields, the seconds, whether the certificate is at fault) and one function that writes its text for a tool that reads or creates. The kinds: input refused here, key not accepted, key may only read, link not found, slug taken, inputs wrong, request not readable, limit reached, not reachable, not Penny, error inside Penny, result unknown. The API's `message` is never used; only its messages for single fields are passed on (FR-019, FR-020; needs T008)
- [X] T010 [P] Test the client in `internal/mcp/client_test.go` against fake servers from `httptest`: it sends `Authorization: Bearer <key>` to `PENNY_URL` plus the path, with `Content-Type: application/json` for a body; 201 for `POST` and 200 for `GET` give the body, unknown fields included; each API code (`invalid_key`, `read_only_key`, `not_found`, `slug_taken`, `invalid_fields`, `invalid_request`, `too_large`, `rate_limited` with `Retry-After`, `internal`) gives its kind, and any other code, `link_held` included, gives "error inside Penny"; `not_found` gives "link not found" for a tool with a link ID and "not Penny" for one without; a redirect is not followed, the other server gets no request and no key, and the kind is "not Penny"; HTML, empty or other JSON answers, also with 200, are "not Penny", and nothing of them is in the failure; a closed port, and a self-signed certificate from `httptest.NewTLSServer`, give "not reachable", the latter naming the certificate; with short time limits set by the test, a slow answer and a connection that breaks off give "not reachable" for `GET` and "result unknown" for `POST`; an error 500 to 599 without the API's form gives "result unknown" for `POST` and "not Penny" for `GET`; each request arrives once; no failure holds the key, the address with its query or a search text
- [X] T011 Implement `internal/mcp/client.go`: one request to the API and what its answer means. 25 seconds for a whole call, at most 10 of them for connecting and the TLS handshake, both as fields that tests can shorten; `CheckRedirect` returns `http.ErrUseLastResponse`; certificates are checked as normal; no retries. Use `net/http/httptrace` to know whether a connection existed: before that, a failure is "not reachable"; after it, a `POST` without a complete answer is "result unknown". The API's form of an error is `{"error": {"code": "…", "fields": {…}}}`. Errors of Go's HTTP client are never passed on or printed, because they name the address with its query; only their kind is used. Before a success is passed on, check that it is JSON with the fields that make it a link (`id`, `short_url`, `slug`, `destination`), a list (`links`, `next_cursor`), figures (`range`, `from`, `to`, `time_zone`, `clicks`) or an overview (those and `top_links`); otherwise it is "not Penny" (FR-002, FR-005, FR-006, FR-022; needs T009, T010)

### Connecting: the server and the command

- [X] T012 [P] Test reading a tool's inputs in `internal/mcp/calls_test.go`, with tools made up by the test: no arguments and `null` as a whole are an empty object; a name that the tool does not have is refused, all such names at once; a repeated name and arguments that are not an object are refused; `null`, `""` and "not sent" stay apart, and every value is kept exactly as sent; `link_id` is a whole number from 1, and missing, `null`, `0`, `-1`, `1.5`, `"5"` and a number too large are refused with the text for it; for a tool that reads, a text becomes a query parameter without its quotes, a number as it is, `null` is left out, and `true`, `false`, a list or an object is refused with "send a text", or "send a whole number" for `limit`. Nothing is sent when anything here is refused
- [X] T013 Implement `internal/mcp/calls.go`, `internal/mcp/tools.go` and `internal/mcp/server.go`. In `tools.go`, a type for a tool (the SDK's `Tool` with name, description, input schema and marks; the list of input names; method and path; whether it needs `link_id`; input names that the API calls otherwise; which answer it expects; any further check before sending) and an empty list of tools. In `calls.go`, one handler for every tool: read the inputs with `encoding/json/v2` into raw parts, as `internal/web/api_input.go` does, refuse as in T012 before any request, build the body or the query (what is not sent stays out), call the client, and return either the API's answer as structured content and the same JSON in text, or the failure text with `IsError` set (not a protocol error). Field names from the API are given back under the tool's names. In `server.go`, `Serve(ctx, settings, in io.Reader, out io.Writer) error`, which makes the client and calls an unexported `serve` with it, so that tests can pass a client with short time limits. `serve` sets up an SDK server named `penny`, with `ServerOptions.Instructions` from contracts/tools.md "General instructions to the assistant" and no `Logger`; every tool added with the plain `Server.AddTool`, never the typed `mcp.AddTool`; an `IOTransport` over `io.NopCloser(in)` and `out` with a closing method that does nothing. Run it in a goroutine and return `nil` when the input ends or `ctx` ends, without waiting for a blocked read. An error from input that is not MCP is replaced by a fixed text that quotes nothing of it. The package never prints or logs (FR-001, FR-007 to FR-009, FR-013, FR-019, FR-023; needs T007, T011, T012)
- [X] T014 [P] Test in `cmd/penny/main_test.go`, after giving `run` a standard input (`run(ctx, args, getenv, stdin, stdout, stderr)`, adapting the existing calls): `mcp` without settings exits with 1 and one line on standard error for each setting, and nothing on standard output; with a wrong key or address the key is not in the output; `mcp` with any argument exits with 2 and the usage, which has the line `penny mcp` with "connect an AI assistant (started by the assistant)"; with only `PENNY_URL` (a closed port) and `PENNY_API_KEY`, it answers `initialize` through pipes, standard output holds only protocol messages, and it exits with 0 when the input ends and when the context is cancelled while the input stays open; input that is not MCP exits with 1 without quoting it; no server setting is asked for
- [X] T015 Add the `mcp` command to `cmd/penny/main.go`: pass `os.Stdin` to `run`, take exactly `mcp` with no further arguments, call `mcp.LoadSettings` and then `mcp.Serve` with `stdin` and `stdout`, and add the line to `usage`. It must not call `config.Load`, open the database or create the JSON logger on standard output. `penny` alone and `penny admin reset-password` do not change. Then run `go mod tidy` (FR-001 to FR-004; needs T013, T014)
- [X] T016 [P] Test in `internal/mcp/deps_test.go`, with `go/build`, that the files of the package that are not tests import nothing under `penny/` and no database driver (`github.com/jackc/`), so that the connector can only go through the API (constitution principle III; needs T013)

**Checkpoint**: `go test ./...` passes. An assistant can start `penny mcp`, which offers no tools yet.

---

## Phase 3: User Story 1 - Get a link with the right UTM fields by asking for it (Priority: P1) 🎯 MVP

**Goal**: A connected assistant works out the UTM fields and creates the link.

**Independent Test**: Build the connector, enter it in an assistant with the address of Penny and a key, ask for a link for a
campaign, open the short address, and see the UTM fields in the address it leads to and in the dashboard.

### Tests

- [ ] T017 [US1] Write the test helpers in `internal/mcp/penny_test.go`: `TestMain` with `dbtest.Main`; a real Penny from `web.New` behind `httptest.NewUnstartedServer`, whose own address is `BaseURL` (the API answers only on that host), with a given time zone and request limit (high unless a test needs a low one), the services as in `cmd/penny/main.go`, a recorder that is stopped after the test and a log in a buffer that is safe to use from several goroutines; an admin from `PrepareSetup`, `Setup` and `UserBySession`, a user from `AddUser`, and keys from `CreateKey`; and a connector started with `serve` over `io.Pipe`, with the SDK's client on the other end, that keeps the raw output (needs T013)
- [ ] T018 [US1] Test `create_utm_link` in `internal/mcp/create_test.go`: from `url` and `utm` with `source`, `medium` and `campaign`, the link belongs to the key's owner, the answer has every field of contracts/tools.md "A link", as structured content and as the same JSON in text, and the short address redirects to the destination with the UTM fields added; `term`, `content`, `slug`, `title`, `tags` and `expires_at` are saved as sent; `utm` missing, `null` or not an object, and `source`, `medium` or `campaign` missing, `null`, `""` or only spaces, create nothing, send nothing and name all that are missing together with all unknown inputs; a taken slug creates nothing and says so; several wrong inputs create nothing and are all named as the tool names them (`url`, not `destination`, and `utm.source`); a missing `url` is named `url`; an expiry without offset is refused with an example, and one in the past, a tag with a comma and a reserved slug give the API's messages; a text too large for one request says to shorten the texts; `password`, `fallback_url`, `status`, `destination` and an unknown field inside `utm` are refused by name and nothing is created; a table of accepted and refused values that have the three UTM fields, given to the tool and to `POST /api/v1/links`, is accepted and refused alike and saves the same link (SC-003); the raw output of the session holds only protocol messages (needs T017)

### Implementation

- [ ] T019 [US1] Add `create_utm_link` to `internal/mcp/tools.go`: `POST /api/v1/links`, marked as not read-only and not destructive (`DestructiveHint` false). Inputs, with `url` sent as `destination` and the others under their own names: `url` (required; a complete `https://` or `http://` address, not on Penny's own host, at most 2048 characters), `utm` (required object with `source`, `medium`, `campaign` required and `term?`, `content?`, each at most 200 characters), `slug?` (3 to 50 of the letters a to z, digits, `-` and `_`; capitals become small; some words are reserved), `title?` (at most 200 characters), `tags?` (list of at most 10 texts of at most 50 characters each, without commas, saved in small letters), `expires_at?` (RFC 3339 with an offset or `Z`, in the future; rounded down to the minute). Before sending, refuse in one answer the unknown inputs (also inside `utm`) and each of `utm.source`, `utm.medium`, `utm.campaign` that is missing, `null` or a text that is empty after trimming spaces (the API trims, so spaces alone would be saved empty); the connector checks no other value. The description says: it returns the new link, `id` is the `link_id` of the other tools, a slug can never be changed or used again, a link and a wrong UTM field are changed in the dashboard, and then every naming rule of contracts/tools.md "create_utm_link", all eight points. The schema is written by hand and only describes (FR-010, FR-012 to FR-014, FR-018; needs T018)

**Checkpoint**: An assistant can create links with UTM fields. This is the MVP of 007.

---

## Phase 4: User Story 2 - Connect without being left guessing (Priority: P1)

**Goal**: A person sets up the connector from the documentation, and every problem says what to correct.

**Independent Test**: Follow the documentation on a computer that has never seen Penny. Then start the connector with each setting
missing or wrong, with a revoked key, and with Penny stopped, and read what the person and the assistant are told.

### Tests

- [ ] T020 [US2] Test in `internal/mcp/connection_test.go`, with a table that has one valid call for each tool and fails when the connector offers a tool that is missing from it: a revoked, expired (set by SQL) and unknown key, and the key of a deactivated user, each say that Penny did not accept the key; a read-only key may not create, and the number of links does not change; with Penny stopped, the connector still starts, says that Penny cannot be reached, and works without a restart once Penny listens on the same address again; beyond a limit of 1, the call names the seconds to wait; on a database of its own with the `links` table renamed, the call says that something went wrong inside Penny, without details; a `PENNY_URL` that redirects, or answers with a web page, says to check the address, without the page's content; a call that is not answered ends within the time limit (shortened by the test) and, for creating, says that it is not known whether the link was created, and is sent only once; after each failure the next call works; no answer, output or log holds the key (needs T019)

### Implementation

- [ ] T021 [US2] Make T020 pass, fixing in `internal/mcp/` whatever it finds (FR-006, FR-019, FR-020, FR-022, FR-023; needs T020)
- [ ] T022 [US2] In `README.md`, add a section "AI assistants" before "Development", and name assistants in the first paragraphs, which say what Penny can do. Building: from a copy of the repository, with Docker as the only requirement, one complete command on one line for each of Windows (PowerShell, `"${PWD}:/src"`), macOS and Linux (`"$PWD:/src"`), as `docker run --rm -v … -w /src -e CGO_ENABLED=0 -e GOOS=… -e GOARCH=… golang:1.27 go build -buildvcs=false -trimpath -o bin/penny ./cmd/penny`, with `GOOS=windows` and `-o bin/penny.exe` for Windows; name the other processor type of each (Windows `amd64` or `arm64`, macOS `arm64` or `amd64` for Intel, Linux `amd64` or `arm64`); say that macOS and Windows may warn about a file that someone else sent, because it is not signed. Run all three commands and see that each makes its file, and that the one for this computer starts (contracts/command.md "Building"; FR-024; needs T015)
- [ ] T023 [US2] In the same section of `README.md`: create a key, then enter the connector in an assistant with the JSON of contracts/command.md "Entry in an assistant" (`https://links.example.com` and `your key`, no real key), with the full path to the file; say where Claude Desktop keeps this file on each system, and give the command that adds the connector to Claude Code (check both against their current documentation or `claude mcp add --help`; do not run a command that changes this computer's settings). Say what can be asked for (create links with UTM fields, list links, figures, overview) and what only the dashboard does. What to check when it does not work: each startup message, the path, the key in "Settings", the address without a path, `https`, the certificate, a CDN that challenges programs, the request limit; `penny mcp` started by hand only waits. Say that the assistant's settings file holds the key as plain text and must not be shared; recommend a key of its own for each assistant, read-only where that is enough; advise letting the assistant ask before it creates a link; say that link data, destinations and figures included, goes to the assistant and whoever provides it; and that an address with `http://` works only on the same computer (FR-025, FR-026, SC-001, SC-007; needs T021, T022)

**Checkpoint**: A person can connect with the README alone, and every failure says what to do next.

---

## Phase 5: User Story 3 - Ask how links and campaigns do (Priority: P1)

**Goal**: An assistant finds links and reads the figures of one link and of all of one's own.

**Independent Test**: With 120 links of several tags and known clicks, compare the overview and the figures of single links with the
dashboard for every range, with and without a tag. List links by search, tag and status, and go through all pages.

### Tests

- [ ] T024 [P] [US3] Test `list_links` in `internal/mcp/list_test.go`: with 120 links, following `next_cursor` gives every link exactly once, 25 at a time unless `limit` says otherwise, newest first, and `next_cursor` is `null` on the last page; `query`, `tag` and `status`, alone and together, give the same links as `GET /api/v1/links` with `q`, `tag` and `status`; `null` for any input counts as not sent, and an empty `query`, `tag` or `status` means no filter; no match gives an empty list, not an error; `limit` 0 and 101 name the allowed numbers, and an unknown status and a damaged `cursor` are named as the tool names them, the latter with the advice to start again without one, and without "Nothing was saved"; a held link has `disabled_by_admin` with the reason; a link with a password shows `has_password` and nothing of the password; a title that reads like an instruction stays in its field. Add the row for this tool to the table in `internal/mcp/connection_test.go`, and see that a read-only key may list (needs T020)
- [ ] T025 [P] [US3] Test `get_link_stats` in `internal/mcp/stats_test.go`, in a time zone that is not UTC, with clicks inserted by SQL into `clicks` as in `internal/analytics/figures_test.go` (bots, several countries, devices, browsers, systems, referring sites and QR clicks, and `links.click_count` to match): for `24h`, `7d`, `30d`, `90d`, and `custom` with `from` and `to`, the answer is what `GET /api/v1/links/{id}/stats` gives, every field (SC-004); without `range` it is `30d`, with `time_zone`; `from` or `to` with another range, only one of them with `custom`, and an unknown range are refused by name; a link ID that does not exist is "not found", and a missing or malformed one sends nothing; a read-only key may read. Add the row for this tool to the table in `internal/mcp/connection_test.go` (needs T020)
- [ ] T026 [P] [US3] Test `get_overview_stats` in `internal/mcp/overview_test.go`, in a time zone that is not UTC, with links of several tags and clicks inserted by SQL: for every range, with and without `tag`, the answer is what `GET /api/v1/stats` gives, every field and `top_links` (SC-004); without `range` it is `30d`; a tag that no link has, and a key owner without links, give zeros and empty lists, not an error; wrong days are refused by name; `link_id`, `owner` and other unknown inputs are refused by name and nothing is sent; a read-only key may read. Add the row for this tool to the table in `internal/mcp/connection_test.go`; a `not_found` for it says that the address is not Penny's API (needs T020)

### Implementation

- [ ] T027 [US3] Add `list_links` to `internal/mcp/tools.go`: `GET /api/v1/links`, marked read-only. Inputs: `query?` (part of a slug, title or destination; sent as `q`, and an error for `q` is named `query`), `tag?`, `status?` (`active`, `disabled`, `expired`), `limit?` (1 to 100, normally 25; not sent if the assistant sends none), `cursor?` (`next_cursor` from the answer before, with the same filters). The description says that the newest come first, how to get the next page and that `next_cursor` `null` means there is none, that `id` is the `link_id` of the other tools, and that changing, disabling and deleting links is done in the dashboard. The answer is `links` and `next_cursor` as the API sends them (FR-012, FR-015, FR-018; needs T024)
- [ ] T028 [US3] Add `get_link_stats` to `internal/mcp/tools.go`: `GET /api/v1/links/{link_id}/stats`, marked read-only. Inputs: `link_id` (required, whole number from 1), `range?` (`24h`, `7d`, `30d`, `90d`, `custom`; normally `30d`), `from?` and `to?` (the first and last day, like `2026-12-01`, only with `custom` and then both; not before 2026; `from` not in the future, `to` not before `from`). The description names what it returns (contracts/tools.md "get_link_stats") and says that bots are in no other number, that unique visitors are an estimate that adds up days, and that `to` in the answer is the first moment that is not covered. The figures are passed on as the API sends them (FR-012, FR-016; needs T025, T027)
- [ ] T029 [US3] Add `get_overview_stats` to `internal/mcp/tools.go`: `GET /api/v1/stats`, marked read-only. Inputs: `tag?` (only links with this tag; empty means all), `range?`, `from?`, `to?` as in T028. The description says that it covers all links of the key's owner, or those with the tag, and nobody else's; that it returns the figures of T028 and `top_links`, the 10 links with the most clicks with `id` (the `link_id`), `short_url`, `slug`, `title`, `clicks` and `share`; and the same three notes about bots, unique visitors and `to` (FR-012, FR-016, FR-017; needs T026, T028)

**Checkpoint**: An assistant can answer how links do, with the dashboard's numbers. All four tools exist.

---

## Phase 6: User Story 4 - Let an assistant in without giving up control (Priority: P2)

**Goal**: Whatever is asked, no link is changed or deleted, no link password is read or set, and nobody else's link is reached.

**Independent Test**: With an admin's key and links of an admin and a user, call every tool, with the ID of the user's link and with
an ID that does not exist, and compare the answers. Try to send a password, and look for any way to change or delete.

### Tests

- [ ] T030 [P] [US4] Test in `internal/mcp/access_test.go`: the list of tools is exactly `create_utm_link`, `list_links`, `get_link_stats` and `get_overview_stats`; each has a description, a description for every input (those inside `utm` too), and as schema properties exactly the inputs that it accepts; the three that only read are marked read-only, and `create_utm_link` only adds (not read-only, not destructive, not idempotent); with an admin's key, the figures of a user's link give the same answer as ID 999999, also with other inputs that are wrong; `list_links` and `get_overview_stats` give the admin only their own, `top_links` and every number included, with any filter or tag; every tool refuses `password`, `fallback_url` and an unknown input by name, sends nothing, and `password` adds that it is set in the dashboard; after all these calls, every link that existed is unchanged and none has a new password (SC-005, SC-006; needs T029)
- [ ] T031 [P] [US4] Test in `internal/mcp/secrets_test.go`: run a session with every tool, successes and failures of each kind, on a link with a password, and search all tool results, the raw output, the server's log and the error returned by `serve` for the key and the link password; neither is there (SC-009, FR-008; needs T029)

### Implementation

- [ ] T032 [US4] Make T030 and T031 pass, fixing in `internal/mcp/` whatever they find. The limit to own links stays in the API and the services, not in the connector (FR-010 to FR-013, FR-021; needs T030, T031)

**Checkpoint**: All stories work together.

---

## Phase 7: Final checks

- [ ] T033 Run `go mod tidy` and check that `go.mod` only gained `github.com/modelcontextprotocol/go-sdk` 1.9.1 as a direct dependency, with what it needs as indirect ones. Check that `internal/db/`, `internal/links/`, `internal/users/`, `internal/analytics/`, `internal/config/`, `compose.yaml`, `.env.example` and `Dockerfile` did not change, and that in `internal/web/` only the files of T002 to T005 did
- [ ] T034 Follow `specs/007-mcp-server/quickstart.md` with the connector built by the README's command, including the description's new address (with a public OpenAPI linter from Docker on `internal/web/openapi.yaml`), the processes left after closing (row 15, on Windows), the search of the logs for the key (row 16) and the time added to a call (row 19, under 0.1 seconds, SC-008). Left to the maintainer: whatever needs an assistant and could not be seen to pass (rows 1 to 5, 10 to 14, 17 and 18), the parts of rows 15 and 20 that need a Mac or a second assistant, and row 21
- [ ] T035 Compare the result with FR-001 to FR-027 and SC-001 to SC-011 in `specs/007-mcp-server/spec.md` and fix any gap, checking that each case of FR-020 and each item of FR-027 has a test
- [ ] T036 Run all checks under "Before merging" in `README.md` and see them pass, and that Penny still runs with `docker compose up`

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> Final checks
```

- **US1** needs only the setup and the connecting parts of the foundation. Every other story needs its test helpers (T017).
- **US2** needs US1 for a tool to call. Its table of calls then makes US3 add its three tools.
- **US3** needs the table of US2. Its overview tool also needs the overview in the API (T002 to T005).
- **US4** checks all four tools, so it comes after US3.
- The overview in the API, the client and all kinds of failure are built in the foundation, as in the plan, and proved through the
  tools in US2 and US3.

Within a story: tests, then the implementation.

### Parallel opportunities

- Overview: T002 beside T003.
- Connecting: the test tasks T006, T008 and T010 are in separate files. T012, T014 and T016 are too, each after what it names.
- US3: T024, T025 and T026 are in separate files, except for their rows in `connection_test.go`.
- US4: T030 beside T031.
- Tasks that change `internal/mcp/tools.go` never run at the same time.
- With `implementer`, never two at once: they share files and the test database.

### Example: User Story 3

```text
Together: T024 list_test.go, T025 stats_test.go, T026 overview_test.go
Then:     T027 -> T028 -> T029
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then create a link from an assistant and open it.
2. **Setting up**: add US2 before anyone else connects an assistant.
3. **Everyday use**: add US3.
4. **The rest**: add US4, then the final checks.

The foundation has more than about 8 tasks: implement it in three parts, T002 to T005, T006 to T011 and T012 to T016, each ending
with passing tests. T004 and T005 are about whose links a key counts, so they need the same care as permissions.

Commit after each phase or part, through the `git-flow` subagent on `feature/007-mcp-server`. The feature is finished only when T036
passes, and then merges into `dev`. Merging into `main` is left to the maintainer.

---

## Open questions

None. Status 414 and 431, in any form, count as "request not readable" (T010, T011; data-model.md "Failure").
