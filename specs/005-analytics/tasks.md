# Tasks: Click analytics

**Input**: Design documents from `/specs/005-analytics/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-032 and constitution principle VI. Write each story's tests first and see them fail.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: The dependencies and files that the plan allows.

- [X] T001 [P] Add `github.com/mileusna/useragent` v1.3.5, `github.com/x-way/crawlerdetect` v0.2.33 and `github.com/oschwald/maxminddb-golang/v2` v2.10.0 to `go.mod` and `go.sum`, and make `golang.org/x/text` a direct dependency. Do not run `go mod tidy` until all four are imported, because it would remove them
- [X] T002 [P] Copy `uPlot.iife.min.js` and `uPlot.min.css` from the npm package `uplot` 1.6.32 to `internal/web/static/uPlot.min.js` and `internal/web/static/uPlot.min.css`, unchanged, and its MIT licence to `internal/web/uPlot.LICENSE`, beside `htmx.LICENSE`

**Checkpoint**: `go build ./...` succeeds and all 004 tests still pass.

---

## Phase 2: Foundational

**Purpose**: The table, the queries, and visits that say which link to count. Nothing new is visible yet.

- [X] T003 Write `internal/db/migrations/0005_clicks.up.sql`, wrapped in a transaction. Table `clicks`: `id` uuid primary key, "Random, made by Penny before writing"; `link_id` bigint not null references `links`, no cascade; `ts` timestamptz not null; `country` text not null, "Two capital letters, or empty for unknown"; `device` text not null, "`desktop`, `mobile`, `tablet`, or empty for unknown"; `os` and `browser` text not null, "A name from Penny's list, or empty"; `referrer_domain` text not null, "Host in lowercase, up to 253 characters, or empty"; `is_qr` and `is_bot` boolean not null; `visitor_hash` bytea not null, "16 bytes". Enforce the quoted rules for country, device, length of the referrer and length of the hash with checks. Indexes `(link_id, ts)` and `(ts)`. Column `links.click_count` bigint not null default 0, "Never below 0". Add `clicks` to the `TRUNCATE` in `internal/db/dbtest/dbtest.go`, which otherwise fails because of the new reference
- [X] T004 Test in `internal/db/db_test.go` that a 004 database with links migrates, that existing links have a `click_count` of 0, and that each check of T003 rejects a wrong value (needs T003)
- [X] T005 Write `internal/db/queries/clicks.sql` and generate `internal/db/sqlc/` with the command in `README.md`: lock links by ID, `ORDER BY id FOR NO KEY UPDATE`; insert a batch from arrays with `ON CONFLICT (id) DO NOTHING` and, in the same statement, raise `click_count` by the rows really added that are not bots. In `internal/db/queries/links.sql`, add `LockLinksOfUser`, which locks every link whose `user_id` or `held_by` is the user, `ORDER BY id FOR NO KEY UPDATE`. Call it in `RemoveUser` in `internal/users/access.go` just before `MoveLinks`, because `DeleteUser` also changes the links that the user held (needs T003)
- [X] T006 [P] Test in `internal/links/links_test.go`, `internal/links/unlock_test.go` and `internal/links/combinations_test.go` that a visit returns the ID of the link to count for a destination, and 0 for a fallback address, for `Visit` and for `Unlock` with and without a password
- [X] T007 Return `Arrival{Address string; LinkID int64}` from `Visit` and `Unlock` in `internal/links/unlock.go`, with a `LinkID` of 0 when the visit must not be counted. Adapt `Follow` in `internal/links/links.go` and the handlers in `internal/web/redirect.go`. Answers to visitors do not change (FR-001; needs T006)

**Checkpoint**: Every 004 test passes, with only the calls of `Visit` and `Unlock` adapted.

---

## Phase 3: User Story 1 - See how a link is doing (Priority: P1) 🎯 MVP

**Goal**: Clicks are recorded without slowing redirects, and a link's page shows them.

**Independent Test**: Open one link a known number of times, with different browsers, referring sites and with `?src=qr`. Wait a minute
and compare the link's page with what was done.

### Tests

- [X] T008 [P] [US1] Test `internal/analytics/visitor_test.go`, with a table of at least 20 common browsers and 20 known crawlers and link previews (SC-009; include those named in research.md, WhatsApp, Apple's previews, an Android tablet and Instagram): bot or not, browser, system and device. An unknown or empty browser name gives empty fields and no bot; no text outside Penny's lists is ever returned; a name of 100,000 characters is cut to 512 bytes. Visitor mark: 16 bytes; the same for the same address, browser and day; different for another address, browser, day or secret; the day changes at midnight in the instance time zone. Referring site: host in lowercase without port; empty for no referrer, `android-app://`, malformed text, more than 253 characters, characters other than letters, digits, dots and hyphens, Penny's own host and the host of the request
- [X] T009 [P] [US1] Test `internal/analytics/recorder_test.go` against real Postgres: clicks are written at 500 or after the interval, whichever comes first; `click_count` equals the clicks that are not bots; writing the same batch twice changes nothing; a write that fails, also with `40P01` or `57P01`, is tried again and each click ends up stored once; with 500 or more waiting, the next try still waits for the interval; no batch has more than 500 clicks; a backlog is written without waiting between batches; a batch whose data Postgres refuses is dropped, counted as lost and does not hold up the next; with a full hand-over or 10,000 waiting, new clicks are dropped without blocking and the log gives only a number, at most once a minute; stopping writes everything waiting and gives up after its deadline; a click on a link deleted meanwhile causes no error; `RemoveUser`, for an admin who owns links and holds links of others, never deadlocks with batches running beside it; no address, browser name or referrer appears in the log. Pass the race detector
- [X] T010 [P] [US1] Test `internal/analytics/period_test.go` with a fixed time: the edges in data-model.md "Range" for all five ranges in UTC and `Europe/Berlin`; 24 hours has 24 hours; the days of a clock change have 23 and 25 hours and appear once; today is included; a custom range that reaches into the future ends now; refused with a message under `from` or `to`: a missing or impossible day (`2026-02-30`), last before first, first before 2026-01-01 or after today; an unknown range counts as `30d`
- [X] T011 [P] [US1] Test `internal/analytics/figures_test.go` against real Postgres, for one link: every row of data-model.md "Figures"; 3 visits on Monday and 1 on Tuesday give 4 clicks and 2 unique visitors; bots only in "left out"; clicks exactly on the first and last edge of a range; zeros for empty hours and days; 12 countries give 10 and "Other", ties in alphabetical order; empty values as "Unknown", or "None or unknown" for sites; totals, clicks over time and each breakdown add up to the same number (SC-005); another user gets `ErrNotFound`, and so does everyone for a deleted link
- [X] T012 [P] [US1] Test in `internal/web/analytics_test.go` every row of the counting table in contracts/http.md, through the handlers: GET and a right password count once, everything else does not; `src=qr` counts as a scan, also through the password page; `src=QR`, `src=qr&src=qr` and `src=qr1` do not; no cookie is set for counting; a full recorder leaves the redirect unchanged
- [X] T013 [P] [US1] Test the figures on the link page in `internal/web/link_page_test.go`: `range`, `from` and `to` from the address; a 422 with the message beside the field and no figures; the time zone, the note about returning visitors and the "left out" line, which is absent at 0; every number of the chart in a table; one sentence instead of charts without clicks; no inline style or script; uPlot loaded only on pages with a chart

### Implementation

- [X] T014 [P] [US1] Implement `internal/analytics/visitor.go`: Penny's lists of browser and system names, device with "Android without `Mobile` is a tablet", bots by `crawlerdetect` or the parser, the referring site, and the visitor mark with its daily secret (HMAC-SHA256, 32 random bytes, cut to 16 bytes), as in research.md. The secret is never written or logged (FR-007, FR-008, FR-011, FR-012; needs T001, T008)
- [X] T015 [US1] Implement `internal/analytics/recorder.go`: a hand-over channel of 1,000 that never blocks; one worker that works out the stored fields at once and drops the address and browser name; at most 10,000 waiting; a write every 5 seconds or at 500 clicks, with a timeout of 5 seconds, in one transaction that locks links first; at most 500 clicks per batch; drop on SQLSTATE class 22 or 23 and retry on every other error, at the pace in research.md "Pace", logging codes only; lost clicks logged at most once a minute; `Stop(ctx)`. The interval and the clock can be set in tests (FR-002 to FR-005; needs T005, T009, T014)
- [X] T016 [US1] Hand over clicks in `internal/web/redirect.go` after the redirect is written, for GET and POST but not HEAD, with the time, link, visitor address, browser name cut to 512 bytes, referrer, host and QR mark. Add the recorder to `web.Options` in `internal/web/server.go`. In `cmd/penny/main.go`, start it and, after the server has stopped, give it 5 seconds to finish, also when stopping the server reported an error; only then close the database (FR-001, FR-010; needs T007, T012, T015)
- [X] T017 [P] [US1] Implement `internal/analytics/period.go`: ranges, their edges in the instance time zone, and the messages for refused custom ranges (FR-019, FR-020; needs T010)
- [X] T018 [US1] Add the figure queries to `internal/db/queries/clicks.sql`, using `width_bucket` with the edges from Go: totals with bots, different marks, clicks per bucket, and one grouped query for all breakdowns and top links. They take an optional link, owner and tag, and leave out deleted links. If sqlc cannot generate the grouped query, write that one with `pgx` in `internal/analytics/figures.go` (needs T005)
- [X] T019 [US1] Implement `internal/analytics/figures.go`: a service that gets the link through `links.Get`, reads all figures in one read-only `REPEATABLE READ` transaction, and makes the top 10 and "Other" (FR-017, FR-021 to FR-023, FR-029; needs T011, T017, T018)
- [X] T020 [US1] Add `internal/web/templates/figures.html` with the parts and order of contracts/http.md "On the page", bars as SVG rectangles whose width is an attribute, and the numbers of the chart in a table under "Show as a table". Show it with a range form (GET) in `internal/web/templates/link.html`, from `internal/web/links.go`, below "Where it leads" (FR-017, FR-024; needs T013, T019)
- [X] T021 [US1] Write `internal/web/static/chart.js`, which draws the table's numbers with uPlot, in the page's colours, for light and dark and at any width, and leaves the table visible if it cannot. Load it, uPlot and its styles only on pages with a chart, in `internal/web/templates/layout.html`. Add the styles for figures to `internal/web/static/app.css` (FR-033; needs T002, T020)

**Checkpoint**: Every link shows its clicks. This is the MVP of 005. The country is "Unknown" until US5.

---

## Phase 4: User Story 2 - Compare links and campaigns (Priority: P2)

**Goal**: An overview of all links, narrowed by tag, and clicks in the list.

**Independent Test**: Create links with two tags, open them a known number of times, and compare the overview for each tag, the top links
and the order of the list with those numbers.

### Tests

- [X] T022 [P] [US2] Test the overview in `internal/analytics/figures_test.go`: all of a user's links together; a tag as it is on the links today; one visitor of two links on one day is one unique visitor; the 10 links with the most clicks in the range; deleted links in no figure, also for past days; disabled and expired links included
- [X] T023 [P] [US2] Test in `internal/links/list_test.go` the orders `clicks` and `clicks-asc`, with equal numbers newest first, together with search, tag and status, and `Clicks` on each link
- [X] T024 [P] [US2] Test in `internal/web/analytics_test.go` and `internal/web/links_test.go`: `/app/analytics` with `range`, `from`, `to` and `tag` of contracts/http.md; an unknown range as not set, a tag that no link has gives no clicks; the same address gives the same view; top links lead to the link page with the same range; "Analytics" in the navigation after "Links"; the "Clicks" column labelled as all time, and both sort orders in the form

### Implementation

- [X] T025 [US2] Add the overview to `internal/analytics/figures.go`, taking a `links.Filter` for tag and owner. Export the owner rule of `links.Filter` in `internal/links/list.go`, so that both use the same one (FR-018, FR-031; needs T019, T022)
- [X] T026 [US2] Add GET `/app/analytics` in `internal/web/analytics.go` with `internal/web/templates/analytics.html`, using `figures.html` and the tag filter of the list. Register it in `internal/web/server.go`, and add it to the navigation in `internal/web/templates/layout.html` (FR-018, FR-024; needs T021, T024, T025)
- [X] T027 [US2] Add `Clicks` to `Link` in `internal/links/links.go`, the two sort orders in `internal/links/list.go` and `ListLinks` in `internal/db/queries/links.sql`, and the column and options in `internal/web/templates/links.html` (FR-025; needs T023)

**Checkpoint**: Campaigns can be compared.

---

## Phase 5: User Story 3 - Take the numbers elsewhere (Priority: P2)

**Goal**: A CSV file for what the page shows.

**Independent Test**: Download the file for a range and a tag, open it in a spreadsheet, and compare the sums with the overview. Repeat
with a link whose title starts with `=`.

### Tests

- [X] T028 [P] [US3] Test `internal/analytics/csv_test.go`: the columns and order of contracts/http.md "Files"; one row per link and day with clicks, by day and then slug; days in the instance time zone; clicks add up to the total of the same range and filters, also for 24 hours; bots left out; cells starting with `=`, `+`, `-` or `@` get a `'`, others do not; commas, quotes, line breaks and non-Latin letters survive reading back; a UTF-8 mark at the start; the first line only without clicks
- [X] T029 [P] [US3] Test both addresses in `internal/web/analytics_test.go`: content type, file names, `private, no-store`, 422 for a refused range, a failed query gives the usual error page and not a download, and a download link on each page that keeps the range and filters

### Implementation

- [X] T030 [US3] Add the query for clicks per link and day to `internal/db/queries/clicks.sql`, and write `internal/analytics/csv.go`, which returns the finished file and holds no database connection afterwards (FR-026, FR-027; needs T019, T025, T028)
- [X] T031 [US3] Add GET `/app/analytics.csv` and `/app/links/:id/clicks.csv` in `internal/web/analytics.go`, register them in `internal/web/server.go`, and link them from `internal/web/templates/figures.html`. Send the headers and file only once the file is complete (needs T026, T029, T030)

**Checkpoint**: Reports can be made outside Penny.

---

## Phase 6: User Story 4 - Oversee everyone's figures (Priority: P2)

**Goal**: Admins see everyone's figures, users only their own, and figures move with links.

**Independent Test**: With two users and an admin who all have clicked links, compare what each sees in the overview, on the links' pages
and in the files. Then remove one user and compare again.

### Tests

- [X] T032 [P] [US4] Test in `internal/analytics/access_test.go`, for the overview, a link's figures and both files: an admin starts with their own links and can choose all or one person's; a user gets only their own, whatever owner is asked for (SC-008); someone else's link is `ErrNotFound` for a user and works for an admin; after a user is removed, the clicks and `click_count` belong to the admin's links unchanged
- [X] T033 [P] [US4] Test in `internal/web/access_test.go`: the owner choice appears for admins only, on the overview; for an admin, `all` and a person's ID work on the overview and its file, an `owner` that is not a number counts as not set, and an unknown ID gives no clicks; for a user, `?owner=all` and another person's ID give their own figures and file; someone else's figures and file give the 404 of an unknown ID; the delete page says that the figures disappear and suggests disabling

### Implementation

- [X] T034 [US4] Read `owner` and add its choice to `internal/web/templates/analytics.html` and `internal/web/analytics.go`, like that of the list, and keep it in the links to the file. Make T032 pass in `internal/analytics/figures.go` and `internal/analytics/csv.go` (FR-028 to FR-030; needs T026, T031, T032, T033)
- [X] T035 [US4] Say in `internal/web/templates/link_delete.html` that the link's figures disappear from all totals and files, and that disabling keeps them (FR-031; needs T033)

**Checkpoint**: Nobody sees figures that are not theirs.

---

## Phase 7: User Story 5 - Know the country (Priority: P3)

**Goal**: The country comes from the CDN or a database, and Penny works with neither.

**Independent Test**: Visit a link with a country header from a trusted and an untrusted address, then with only the database, then with
neither, and compare the recorded countries.

### Tests

- [X] T036 [P] [US5] Test in `internal/config/proxy_test.go` and `internal/config/config_test.go`: `CF-IPCountry` preset with `cloudflare`; `COUNTRY_HEADER` replaces it; an invalid name, or one without a visitor-address header, is refused and listed with other problems; `GEOIP_DB_PATH` is passed on unchecked
- [X] T037 [P] [US5] Test `internal/analytics/country_test.go`, with a stand-in for the lookup: header before database before unknown; `de` and `DEU` count as no header; `XX` and `T1` give unknown without asking the database; a missing and a broken file give one warning that names `GEOIP_DB_PATH`, and recording works; names such as "Germany", and the code itself where there is no name
- [X] T038 [P] [US5] Test in `internal/web/analytics_test.go` that the country header counts only from a trusted proxy

### Implementation

- [X] T039 [P] [US5] Read both settings in `internal/config/proxy.go` and `internal/config/config.go` (contracts/settings.md). Pass them on in `compose.yaml`, mount `${GEOIP_DIR:-./geoip}` as `/geoip` read-only, add `geoip/.gitignore` like `brand/.gitignore`, add `geoip` to `.dockerignore`, and describe all three in `.env.example` (FR-014, FR-015; needs T036)
- [X] T040 [US5] Implement `internal/analytics/country.go`: header, database opened at start-up, and names in English with `golang.org/x/text`. Use it in `internal/analytics/recorder.go` and `internal/analytics/figures.go`, take the header from trusted proxies only in `internal/web/redirect.go` with the check in `internal/web/clientip.go`, and open the file in `cmd/penny/main.go` (FR-013 to FR-015; needs T016, T037, T038, T039)

**Checkpoint**: All stories work together.

---

## Phase 8: Final checks

- [X] T041 Run `go mod tidy` and check that `go.mod` gained only the dependencies in plan.md. Extend `internal/web/routes_test.go` to the new routes: signed in only, and a 404 on another host (needs T040)
- [X] T042 [P] Update `README.md` (what Penny can do now; reading the figures; unique visitors and bots; the CSV) and `docs/deployment.md`: `COUNTRY_HEADER`; turning on the country header at Cloudflare; getting and updating GeoLite2 with a free account and the official `geoipupdate` image, a restart afterwards, deleting old versions within 30 days, and the credit to MaxMind; on a hosting panel, which empties the repository folder on each deployment, keeping the file outside it with `GEOIP_DIR=../files/geoip`, and having `geoipupdate` write to that same folder; no caching of short links; deleting old clicks by hand, which leaves the total in the list as it is (FR-016)
- [X] T043 Have the `browser-check` subagent check the overview, the link page, the list and the delete page in light and dark at 360 pixels, by keyboard, with an automated accessibility check, no console or content policy errors and no request to another site. Fix what it finds in `internal/web/static/` and `internal/web/templates/` (FR-033, SC-010)
- [X] T044 Follow every step of `specs/005-analytics/quickstart.md`, from a fresh clone and on a copy of a 004 database, including the checks for lost clicks, speed with 1 million clicks, and leaks (SC-001 to SC-007). Left to the maintainer: the CSV in Excel and LibreOffice (row 11) and the timed step (row 19)
- [X] T045 Compare the result with FR-001 to FR-033 in `specs/005-analytics/spec.md` and fix any gap
- [X] T046 Run all checks under "Before merging" in `README.md` and see them pass

## Phase 9: Countries only from the CDN

Changed after the feature was finished, at the maintainer's wish. This replaces the database parts of T001, T036 to T040 and T042.

- [X] T047 Remove the country database: the lookup in `internal/analytics/`, `GEOIP_DB_PATH` in `internal/config/`, `cmd/penny/main.go`, `compose.yaml` and `geoip/`, the `maxminddb-golang` dependency, and their tests (FR-013)
- [X] T048 Leave the list of countries out of both figures pages when no click in the figures has a known country, tests first (FR-015)
- [X] T049 Run all checks under "Before merging" in `README.md`, look at both pages with and without countries, and start an installation that still has the old settings in `.env`

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> Final checks
                                  \-> US5 ------------/
```

- **US1** needs only the foundation. Every other story needs its recorder and figures.
- **US3** offers the file on the overview, so it follows US2. **US4** checks everything that US2 and US3 show.
- **US5** needs only US1, and can be done at any point after it.

Within a story: tests, then the service, then pages.

### Parallel opportunities

- Setup: T001 and T002 together.
- Foundational: T006 beside T003 to T005.
- Each story's test tasks together. T008 to T013 are in separate files; T012, T024, T029 and T038 share `analytics_test.go`, but belong to
  different stories.
- US1: T014 and T017 together, then T015 and T018.
- US5 beside US2 to US4, except in `figures.go`, which T025, T034 and T040 all change.

### Example: User Story 1

```text
Together: T008 visitor_test.go, T009 recorder_test.go, T010 period_test.go, T011 figures_test.go, T012 analytics_test.go,
          T013 link_page_test.go
Together: T014 visitor.go, T017 period.go
Then:     T015 -> T016, and T018 -> T019 -> T020 -> T021
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then compare a link's page with visits made by hand.
2. **Campaigns**: add US2, then US3 for reports.
3. **Everyone's figures**: add US4.
4. **Countries**: add US5, then the final checks.

Commit after each phase, or sooner at a natural point, through the `git-flow` subagent on `feature/005-analytics`. The feature is finished
only when T046 passes, and then merges into `dev`. Merging into `main` is left to the maintainer.
