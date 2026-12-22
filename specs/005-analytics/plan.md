# Implementation Plan: Click analytics

**Branch**: `feature/005-analytics` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/005-analytics/spec.md`

## Summary

A redirect hands each click to a worker in memory and never waits for it. The worker turns the visitor's address and browser name into
a country, a device and an anonymous mark, and writes clicks to Postgres in batches. The link page and a new overview show the figures,
with a CSV file for each. Recording and reading live in a new package, `internal/analytics`; permissions reuse the rules of
`internal/links`. There is one new table, one new column, two optional settings and four Go dependencies, one of which Penny already
uses indirectly. The reasons behind each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 004, plus `github.com/mileusna/useragent` 1.3.5, `github.com/x-way/crawlerdetect` 0.2.33,
`github.com/oschwald/maxminddb-golang/v2` 2.10.0 and `golang.org/x/text`; uPlot 1.6.32 as a static file

**Storage**: PostgreSQL 18; new table `clicks`, new column `links.click_count`

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages

**Performance Goals**: redirects stay under 20 ms p95 at 100 per second; under 0.1% of clicks lost; pages with figures within 3 seconds
for 90 days with 1 million clicks

**Constraints**: visitor addresses and browser names stay in memory; nothing from third parties; no inline scripts or styles; no slugs
or visitor details in logs; one app instance

**Scale/Scope**: tens of users, thousands of links, millions of clicks; 1 new page (overview), 3 changed pages (link page, list,
delete confirmation), 2 CSV files

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.1.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | One worker, one table, no summary tables and no bot switch. Figures are plain queries over raw clicks. Dependencies are justified below |
| II. One binary, one database | Pass | uPlot is embedded. The country database is optional, and an unreadable one only gives a warning. The table arrives by a start-up migration |
| III. One service layer | Pass | `internal/analytics` decides which links the figures cover, with the same owner rule as the list, and gets a single link through `links.Get`. The pages only show the result |
| IV. Links always work | Pass | Handing over a click cannot block or fail a redirect; a full buffer drops the click. Every answer on `/{slug}` keeps `private, no-store`. Clicks belong to the link, so user removal does not touch them |
| V. Private and safe to publish | Pass | Addresses and browser names are never written. The daily secret stays in memory. The country header counts only from trusted proxies. `*.mmdb` is already ignored by Git and Docker |
| VI. Core logic is tested | Pass | Every area in FR-032 has tests; counting, retries, permissions and figures use real Postgres |
| Technical constraints | Pass | The listed stack; uPlot is named in the PRD. The click buffer is written out on shutdown |

**New dependencies**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| `mileusna/useragent` 1.3.5 (MIT, no dependencies) | Browser, operating system and device from the browser name | Rules of our own: browsers imitate each other, so these are easy to get wrong |
| `x-way/crawlerdetect` 0.2.33 (MIT) | Known bots and link previews. It caught all 18 bots tried; the parser alone missed 6, among them WhatsApp and Apple's previews | A short list of our own, which would age quickly |
| `oschwald/maxminddb-golang/v2` 2.10.0 (ISC) | Reads the GeoLite2 file, a binary format | Its larger wrapper `geoip2-golang`, which adds nothing Penny needs |
| `golang.org/x/text` | Country names in English. Already in the build through other packages | A list of 250 names kept by hand |
| uPlot 1.6.32 (MIT, 51 KB), a static file | Named in the PRD for clicks over time | Drawing the chart ourselves |

**PRD**: two lines were changed before any code. In section F, during clarify: bots are left out of all figures, and the pages say
how many. Under Frontend, after analyze: the other breakdowns use SVG bars.

## Project Structure

### Documentation (this feature)

```text
specs/005-analytics/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http.md          # pages, parameters, CSV files, what counts
│   └── settings.md      # COUNTRY_HEADER, GEOIP_DB_PATH
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/
├── analytics/                   # new
│   ├── recorder.go              # hand-over, worker, batches, retries, stopping
│   ├── visitor.go               # visitor mark, browser, system, device, bots, referring site
│   ├── country.go               # country header, country database, names
│   ├── period.go                # ranges and the edges of days and hours
│   ├── figures.go               # what the pages show, and who may see it
│   └── csv.go                   # rows of the file and safe cells
├── config/                      # changed: COUNTRY_HEADER, GEOIP_DB_PATH
├── db/
│   ├── migrations/0005_clicks.up.sql
│   ├── queries/clicks.sql       # new
│   ├── queries/links.sql        # changed: sorting by clicks; locking a user's links in a fixed order
│   └── sqlc/                    # regenerated
├── links/
│   ├── links.go, unlock.go      # changed: a visit also says which link to count
│   └── list.go                  # changed: clicks and two sort orders
├── users/access.go              # changed: removal locks links first
└── web/
    ├── redirect.go              # changed: hands over the click
    ├── clientip.go              # changed: the country header, only from a trusted proxy
    ├── analytics.go             # new: overview, CSV files, range and filters
    ├── links.go, server.go      # changed: figures on the link page, routes
    ├── render.go                # changed: what the new templates need
    ├── static/                  # new: uPlot.min.js, uPlot.min.css, chart.js; changed: app.css
    ├── uPlot.LICENSE            # new, beside htmx.LICENSE
    └── templates/               # new: analytics.html, figures.html; changed: layout, link, links, link_delete, partials
cmd/penny/main.go                # changed: starts the recorder, and stops it after the server
geoip/.gitignore                 # new: the place for the country database, like brand/
compose.yaml, .env.example       # changed: the two settings and the geoip folder
.dockerignore                    # changed: the geoip folder stays out of the image
README.md, docs/deployment.md    # changed: analytics, country, CDN settings, deleting old clicks
```

Tests sit beside the code they test.

**Structure Decision**: recording and reading share one package because they share the meaning of a click. `internal/links` does not
know about clicks beyond the total on its row, so `internal/analytics` depends on `internal/links` and not the other way round.

## Request flow

A visit that leads to a destination, from `GET` or a right password:

1. `internal/links` runs the checks of 003 and returns the address and the link's ID. For a fallback address, the ID is empty.
2. The handler writes the redirect. If there is an ID and the method is not `HEAD`, it hands over the time, link, visitor address,
   browser name, referrer, country header (only from a trusted proxy) and the QR mark. If the hand-over is full, the click is dropped
   and counted as lost.
3. The worker works out the stored fields at once and forgets the address and the browser name.
4. Every 5 seconds, or as soon as 500 clicks wait, it writes them, at most 500 at a time. A failed write is tried again 5 seconds
   later, however many wait. At most 10,000 clicks wait; more are dropped, and the log says how many, at most once a minute.
5. On a stop, the server finishes its requests, then the worker writes what is left, for at most 5 seconds. Both fit in the 20 seconds
   that Compose allows. The worker also writes when stopping the server reported an error.

## Build order

Each step ends with passing tests.

1. **Data and settings**: migration, queries, the two settings; `Visit` and `Unlock` say which link to count.
2. **Recording** (story 1): what counts, worker, batches, retries, stopping, visitor marks, bots, referring sites, QR mark.
3. **Figures on the link page** (story 1): ranges, day and hour edges, breakdowns, chart, text table.
4. **Overview and list** (story 2): all links, tag, top links, clicks column and sorting.
5. **CSV** (story 3): both files, safe cells, encoding.
6. **Everyone's figures** (story 4): owner choice, refusals, user removal, delete warning.
7. **Country** (story 5): header, database, names, warning.
8. **Documentation and final checks**: README, settings, deployment guide, [quickstart.md](quickstart.md).

## Risks

- **A click that Postgres refuses could block all later ones.** Every field is cleaned before it is stored. If Postgres still refuses
  the data itself, that batch is dropped and logged as lost instead of being tried forever.
- **A lost connection can hide that a write succeeded.** Each click has a random ID made before the write, and the total grows only by
  clicks that were really added, so trying again is safe.
- **Batches and user removal lock many links.** Both first lock them in the order of their IDs, so they cannot block each
  other for good. Removal includes links that the user held, because deleting the user changes those too.
- **Totals that do not add up.** A page reads all its figures in one read-only transaction that sees one moment.
- **Speed on small servers.** The queries for one page took about 0.9 seconds with 1 million made-up clicks and 2 CPUs. The quickstart
  measures the real page.
- **sqlc may not understand the grouped query.** If so, that one query is written directly with `pgx`, beside the others.
- **An Android tablet is reported as a phone by the parser.** Android without the word "Mobile" counts as a tablet.

## Complexity Tracking

No violations to justify.
