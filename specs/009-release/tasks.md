# Tasks: Release 1.0

**Input**: Design documents from `/specs/009-release/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-003, FR-013 and constitution principle VI. Write each test first and see it fail.

**Organization**: Grouped by user story, in priority order, which is also the plan's "Build order".
T051 and T052 were added later and stand in Phase 2, where they belong.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

Rules for every task:

- **The two company names** of FR-031 are not written here. The main conversation gives them to `implementer` in its task. They go
  into no file, test or commit message.
- **No push before Phase 1 is committed**: tell `git-flow` so, also when it commits this file (plan "Risks").
- **A security finding** goes into no file or commit message until its correction is ready.
- **Trials** use a clone, project name, port, network range (`NETWORK_RANGE`) and volumes of their own, never the data of a Penny
  in use.
- In Git Bash on Windows, put `MSYS_NO_PATHCONV=1` before `docker run`.

---

## Phase 1: Setup

**Purpose**: Everything after this is tested with the Go and the library that get released, and weaknesses have a check.

- [X] T001 Run `go get go@1.27.5 github.com/quic-go/quic-go@v0.59.1`, so that `go.mod` has `go 1.27.5` and `quic-go v0.59.1` (still indirect), with `go.sum`. Run `docker pull golang:1.27` and `docker pull golang:1.27-alpine`, because an older local image refuses to build. `go vet ./...`, `go test ./...` and `docker build --pull .` must pass
- [X] T002 Add to "Before merging" in `README.md` the check "No known weakness in the code's libraries": `docker run --rm -v "$PWD:/src" -w /src golang:1.27 go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...`. Run it and see that it reports none. Do not add it to `go.mod` (FR-011; needs T001)
- [X] T003 Add to "Before merging" in `README.md` the check "No known weakness in the images", with Grype 0.124.0 (`anchore/grype:v0.124.0`), and create `.grype.yaml` with a comment that each accepted finding stands there with its reason, and no entry yet. The commands: `docker build --pull` of Penny's image under a tag, `docker pull postgres:18-alpine`, `docker save` of both into files in `dist/` (ignored by Git), then Grype on each file with `--only-fixed`, `--fail-on negligible`, `-c .grype.yaml` and its database in a named volume, which is kept between runs. Never give Grype Docker's socket. Run them as written. The check may fail now: report its findings to the main conversation and accept none here, because T024 judges them (FR-011; research.md "Known weaknesses in the images"; needs T002)

**Checkpoint**: `go test ./...` passes and govulncheck reports nothing. The branch may be pushed from here on.

---

## Phase 2: Foundational

**Purpose**: The removals (FR-030 to FR-033), before anything is reviewed, measured or documented, so that each of those sees what
gets released.

### The preset and the HTTPS proxy

- [X] T004 Change the tests in `internal/config/proxy_test.go`: remove every row for the third value of `PROXY_PROVIDER`, the one besides `none` and `cloudflare` (in `TestAddressRules` and `TestCountryHeader`, with the comment above the last such row). Keep the row with `"other"`, which stands for any value that is not allowed, and add a test that its message is exactly `PROXY_PROVIDER must be none or cloudflare`. See it fail. Do not write the removed value into a test (FR-032)
- [X] T005 In `internal/config/proxy.go`, remove the third preset: the case allows `""`, `none` and `cloudflare`; the message is `must be none or cloudflare`; remove the rule that requires `CLIENT_IP_HEADER` for that preset, and its exceptions in the two "has no effect" checks. `CLIENT_IP_HEADER` and `COUNTRY_HEADER` work for any CDN as before. Commit with T004 (FR-032; needs T004)
- [X] T006 [P] Remove the HTTPS proxy: in `compose.yaml` the service `caddy` with its comment and the volume `caddy`; delete `Caddyfile`; remove the line `Caddyfile` from `.dockerignore`. `docker compose config` must still work, and only `app` and `postgres` remain (FR-030)
- [X] T007 [P] In `.env.example`: `PROXY_PROVIDER` is `none or cloudflare`; remove the block "No reverse proxy yet" with `COMPOSE_PROFILES`; describe the settings for a reverse proxy of one's own (`CLIENT_IP_HEADER=X-Forwarded-For`, `TRUSTED_PROXIES` the range that Penny receives its requests from: `172.30.250.0/24`, or `NETWORK_RANGE`, for a proxy on the server, and the shared network's range for a proxy in a container), then Cloudflare in front of it; reword the two places that name a hosting panel (lines 52 and 76) for any panel (FR-030, FR-031)

### The documentation around them

- [X] T008 Rewrite the proxy parts of `docs/deployment.md`. Penny speaks plain HTTP and brings no proxy. Remove the section "Supplied Caddy" and its row in "Which setup is yours?". In "Existing reverse proxy", say what any proxy must do: provide HTTPS with a certificate for the domain in `BASE_URL`; pass on the original `Host`; add the visitor's address to `X-Forwarded-For`; forward to `127.0.0.1:8080`, or to `app`, port `8080`, on a shared Docker network. Give one complete nginx example for `links.example.com`: a server on port 80 that redirects to HTTPS; a server on 443 with `ssl_certificate` and `ssl_certificate_key`, `access_log off;` and `error_log … crit;` so that visitor addresses are not logged, `proxy_pass http://127.0.0.1:8080`, `proxy_set_header Host $http_host;` and `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`; say where a certificate comes from. Turn the section about one hosting panel into "Hosting panels", for any of them: find the range of the panel's network with `docker network inspect`, set the Compose path, the settings and the domain for `app` on port `8080`, a separate network has another range, keep a logo outside the repository folder and point `BRAND_DIR` there, and container names with `docker exec` in place of `docker compose exec`. No product name and no link to its documentation. In "CDN and reverse proxy", keep Cloudflare and say that another CDN is set with `CLIENT_IP_HEADER` naming its header. In "Changing the domain", replace the `Caddyfile` sentence with the old domain in nginx's `server_name` and certificate. In the rest, reword each mention of the panel. Keep the headings "Visitors' countries" and "CDN settings to check", which `README.md` links to (FR-030, FR-031; needs T005, T006)
- [X] T009 Add the section "Updating" to `docs/deployment.md`, with "Before updating to 1.0.0", both done on the running older version: (1) if `PROXY_PROVIDER` names a CDN other than `cloudflare`, remove the line and keep `CLIENT_IP_HEADER`, `COUNTRY_HEADER` and `TRUSTED_PROXIES`; run `docker compose up -d`, log in, and look for a warning about a forwarding header. (2) If `COMPOSE_PROFILES=caddy` is set, have another proxy ready with its certificate, run `docker compose stop caddy`, start the new one, and remove the line; links do not work in the seconds between, because both need ports 80 and 443 (contracts/backup.md; FR-033; needs T008)
- [X] T010 [P] In `README.md`, under "First run", reword the sentence that names the supplied HTTPS proxy and a hosting panel (lines 38 and 39): the guide covers the reverse proxy that provides HTTPS, hosting panels, CDNs and visitors' countries (FR-030, FR-031)
- [X] T011 [P] Reword only the two names, for any CDN or hosting panel, keeping the meaning: `specs/001-foundation/spec.md` (lines 206, 328, 335, 340, 418), `specs/001-foundation/contracts/settings.md` (lines 13, 14, 26, 37, 38, 48; the two rows for the removed preset go), `specs/001-foundation/plan.md` (139), `specs/001-foundation/research.md` (91), `specs/001-foundation/tasks.md` (207), `specs/005-analytics/research.md` (76), `specs/005-analytics/spec.md` (348), `specs/005-analytics/tasks.md` (165). Change nothing else in these files (FR-031)
- [X] T012 Search all files that Git tracks or would add, ignoring letter case, for the two names: nothing may be found (SC-010; quickstart row 15). Run `go test ./...` and `docker compose up -d --wait` with `compose.yaml` under a trial project (needs T005 to T011)

**Checkpoint**: Penny runs without a proxy of its own, and no current file names the two companies.

### CI

- [X] T051 Write `.github/workflows/checks.yml` as decided in research.md "CI": on `push`, `pull_request`, `workflow_dispatch` and a weekly `schedule`; `permissions: contents: read`; no secrets; never `pull_request_target`; a time limit for each job; a newer push stops the older run of the same branch. Jobs side by side, with the commands and versions of "Before merging" in `README.md`: lint and generated code; tests with `-race` against `compose.test.yaml`; gitleaks with the complete history (`fetch-depth: 0`); govulncheck; the image for `linux/amd64` and `linux/arm64`. The schedule runs only the known weaknesses. The only action is `actions/checkout`, fixed to the commit in research.md, with its version as a comment and `persist-credentials: false`. The image check of T003 joins in T024 and the backup test in T015. A comment in the workflow and a sentence in `README.md` say that both must be changed together, and that CI repeats these checks (FR-034 to FR-036; needs T002, T012)
- [X] T052 Main conversation: have `git-flow` push the branch, and check the run on GitHub with `browser-check`. Quickstart row 17 needs a branch for trying: ask the maintainer before pushing it, and before deleting it (SC-012; needs T051)

**Checkpoint**: The branch passes on GitHub.

---

## Phase 3: User Story 1 - Get every link back after losing the server (Priority: P1) 🎯 MVP

**Goal**: An operator backs up every night, copies the backup away, and restores it on a new server.

**Independent Test**: Fill Penny with links, clicks, users and API keys, take a backup with the documented commands, delete the whole
installation with its data, restore on a fresh one by the guide alone, and compare.

### Tests

- [X] T013 [US1] Write `scripts/backup_test.sh`, a POSIX shell test that runs `scripts/backup.sh` in a temporary folder with stand-ins for `docker`, `scp` and `ssh` put first on `PATH`, in seconds (contracts/backup.md). Cases: success without a copy, which says that the backup is only on this server; success with a copy, under a `.partial` name and renamed there; the dump fails; the dump is damaged (the full read fails); the copy fails, and the backup on the server stays; old backups go only after a full success; other files in the folder stay; only the owner can read the backup; a folder with a space in its name. Every failure gives a message on standard error that names the step, an exit code other than 0 and no `.partial` file. It exits with 0 only if all cases pass. Run it with `docker run --rm -v "$PWD:/src" -w /src alpine:3.25 sh scripts/backup_test.sh`, because file rights cannot be tested on a Windows disk, and see it fail

### Implementation

- [X] T014 [US1] Write `scripts/backup.sh`, POSIX shell, that works from any folder and that cron can start with few settings. Settings from the environment: `BACKUP_DIR` (default `backups` in Penny's folder, the parent of `scripts/`; created if missing), `BACKUP_COPY_TO` (none; `user@host:folder`, the folder must exist and `ssh` work without a question), `BACKUP_KEEP_DAYS` (14), `DB_CONTAINER` (none; the database container, used with `docker exec` for a hosting panel; without it, `docker compose exec -T postgres` in Penny's folder). Files (data-model.md): `penny-YYYYMMDD-HHMMSS.dump` is "A finished and checked backup. Time in UTC. Readable only by the user who made it"; `penny-….dump.partial` is "A backup in progress. Removed when it fails. Never counts as a backup". Order: (1) `pg_dump -U penny -d penny -Fc` into the `.partial` file, under `umask 077`; (2) read it completely inside the container with `pg_restore -f /dev/null` (not `--list`, which reads only the beginning); (3) rename it; (4) with `BACKUP_COPY_TO`, `scp` it under a `.partial` name and rename it there with `ssh`; (5) delete `penny-YYYYMMDD-HHMMSS.dump` files older than `BACKUP_KEEP_DAYS` directly in `BACKUP_DIR`, and nothing else, never copies elsewhere. Success: exit code 0 and one line with the file's name. "A failure stops at the current state, and nothing older is deleted." Make T013 pass (FR-001 to FR-003; needs T013)
- [X] T015 [US1] Add the test of the backup script to "Before merging" in `README.md`, and to `.github/workflows/checks.yml`, with the command of T013 (needs T014, T051)
- [X] T016 [US1] Write the section "Backups" in `docs/deployment.md`: the command `sh scripts/backup.sh`; a cron line for every night that keeps the script's output; the copy to another machine with `BACKUP_COPY_TO` over SSH; the 14 days on the server, while how long copies are kept is up to the operator; `DB_CONTAINER` under a hosting panel; what a backup does not hold (`.env`, the logo), which belong somewhere safe, apart from the backups; that everything since the last backup is lost, so that a slug can then be taken again, and that an extra backup before printing helps; that a backup holds password hashes, email addresses and all links, so keep it private and keep others from reading it. In "Deleting old clicks", use `sh scripts/backup.sh` in place of the own `pg_dump` command (contracts/backup.md; FR-001, FR-002, FR-006; needs T014)
- [X] T017 [US1] Write the sections "Restoring" and "Trying a backup" in `docs/deployment.md`. Restoring, one procedure for a new server and for going back: (1) get Penny in the version that made the backup, or a newer one, with its `.env`; (2) `docker compose up -d --wait postgres` and `docker compose stop app`; (3) drop and create the database `penny` with `dropdb` and `createdb` inside the container, with a sentence in bold that this deletes what is there; (4) `docker compose exec -T postgres pg_restore -U penny -d penny --exit-on-error --single-transaction` with the file as input; (5) `docker compose up -d --wait`. Then how to check: open a link, log in, compare the counts. Give the `docker exec` form for a hosting panel. Trying a backup: restore into a separate `postgres:18-alpine` container with `--network none`, count links and clicks, remove it with its volume, and advise doing this from time to time (FR-004, FR-005, FR-007; needs T016)
- [X] T018 [US1] Main conversation: run quickstart.md rows 1 to 6 by the written steps only, with a clock for row 2 (under 30 minutes, SC-001) and another database password. The data: two users, active, disabled, expired and deleted links, a link password, a QR code, clicks and API keys; the counts of every table before and after. Row 4 copies to a second container that accepts `ssh`. Write `specs/009-release/results/restore-test.md`: "Date, versions, counts before and after for each table, checks by hand, time taken" (T041 adds the update and the way back), with no real computer, address or person. Fix the script or guide where a step fails, and repeat it (FR-008; needs T017)

**Checkpoint**: A lost server can be rebuilt from a backup by the guide alone.

---

## Phase 4: User Story 2 - Trust that nothing leaks before others rely on it (Priority: P1)

**Goal**: The whole product is reviewed as one piece, what is wrong is corrected, and what is accepted is written down.

**Independent Test**: Go through the promises in FR-010, try to break each one on a running Penny, and see a result for each in the
report, with no open critical, high or medium finding.

### The reviews

T020 to T023 are each given to a `spec-reviewer` of its own and only read. Each may send requests to the Penny of T019. Each covers
its areas of FR-010 across dashboard, redirects, API, connector, server command, supplied configuration and documentation (FR-009),
and returns for every area how it was checked and the result, and for every finding what goes wrong, in which case, and the smallest
correction. Nothing of it is written to a file yet.

- [X] T019 [US2] Main conversation: start a Penny for the review from `compose.yaml`, with settings in a file outside the repository: an admin and a user, links of both (one with a password, one disabled, one deleted), clicks, and API keys that may read and that may write (needs T012, T014)
- [ ] T020 [P] [US2] Review first setup; login, sessions and login limits; link passwords; and the server command: `internal/users/`, `internal/attempts/`, `internal/password/`, `internal/links/unlock.go`, `internal/web/` (setup, login, session, setpassword), `cmd/penny/` (needs T019)
- [ ] T021 [P] [US2] Review what each role and API key can reach, and the connector: `internal/links/`, `internal/users/`, `internal/analytics/`, `internal/web/` (access, api, keys), `internal/mcp/` (needs T019)
- [ ] T022 [P] [US2] Review forged requests from other websites; injected text in pages, files (CSV, QR codes, logo) and database requests; where links may lead; protective headers and caching; and excessive requests: `internal/web/`, `internal/destination/`, `internal/analytics/csv.go`, `internal/db/queries/` (needs T019)
- [ ] T023 [P] [US2] Review visitor addresses and proxy headers; secrets in logs, errors and the database; and what the supplied installation exposes to the internet: `internal/web/clientip.go`, `internal/config/`, `compose.yaml`, `Dockerfile`, `.env.example`, `scripts/backup.sh`, `.github/workflows/checks.yml`, `docs/deployment.md` with its nginx example (needs T019)

### Weaknesses in the parts, and the history

- [X] T024 [US2] Run the two checks of T002 and T003 and judge each finding by whether it can be reached in Penny's setup: Penny uses BusyBox in its image only for the health check, and logs in to Postgres with a password, never with Kerberos (research.md). Update a part where a corrected version exists, a newer Alpine or Postgres image in `Dockerfile`, `compose.yaml` and `compose.test.yaml` included. Only what waits for a new image and cannot be reached is accepted, as an entry in `.grype.yaml` with its reason as a comment. Both checks must then pass. Add the image check to `.github/workflows/checks.yml` (FR-011, FR-034, SC-005; needs T003, T019, T051)
- [X] T025 [US2] Main conversation: search the complete history for credentials with the gitleaks command of `README.md`, and list every email address, domain and IP address ever added (`git log -p --all`, and the authors and messages), with the output kept outside the repository. Read the list by hand, the IP addresses in tests that lie outside the ranges for examples included. Ask the maintainer to decide on each hit, the name in the byline of `docs/prd.md` and the address on the commits included; a credential also counts as stolen and is replaced. Rewrite no history unless the maintainer asks. Let `implementer` replace in the current files what is not accepted, in the test files with addresses from `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` or `2001:db8::/32` (FR-027, SC-009; quickstart row 8)

### Corrections and report

- [X] T026 [US2] Main conversation: confirm every finding of T020 to T024 by reproducing it, on the Penny of T019 or with a test, and drop those that are wrong. Rate each by FR-012: "**Critical**: a stranger can reach data or take control. **High**: a user can go beyond their rights, or a secret or visitor address is exposed. **Medium**: a protection can be got around, but harm needs further conditions. **Low**: everything else." A correction that changes the product's behaviour waits until the maintainer agreed and `docs/prd.md` was changed. Keep the list outside the repository until the corrections are in (needs T020 to T024)
- [X] T027 [US2] Correct every critical, high and medium finding, one `implementer` at a time (`model: opus` for access, sign-in, concurrency or losing data): first an automated test that fails without the correction, in the `_test.go` file of the code concerned under `internal/` or `cmd/penny/`, or a repeatable check written into the report where a test is not possible; then the correction. One commit for each (FR-013, FR-029; needs T026)
- [X] T028 [US2] For each low finding, correct it as in T027, or ask the maintainer to accept it and note the reason for `specs/009-release/results/security-review.md` (FR-013; needs T026)
- [X] T029 [US2] Write `specs/009-release/results/security-review.md`: "For each area in FR-010: how it was checked and the result. For each finding: rating, what was wrong, correction, test. Accepted low ones with their reason". The areas: first setup; login, sessions and login limits; what each role and API key can reach; forged requests from other websites; injected text in pages, files and database requests; where links may lead; link passwords; visitor addresses and proxy headers; secrets in logs, errors and the database; protective headers and caching; excessive requests; what the supplied installation exposes to the internet. Add the accepted image findings and what was decided about the history, without repeating anything private. Describe no uncorrected weakness in a way that helps to exploit it (FR-014, SC-004; needs T025, T027, T028)

**Checkpoint**: No critical, high or medium finding is open, both weakness checks pass, and `go test ./...` passes.

---

## Phase 5: User Story 3 - Know that links are fast enough (Priority: P2)

**Goal**: One command shows whether redirects are fast enough and whether clicks were lost.

**Independent Test**: Run the command on a computer with Docker and read the result: passed or failed, with the measured figures.

### Tests

- [ ] T030 [US3] Write `loadtest/main_test.go` for the percentiles (p50, p95, p99, max) and the verdict, from contracts/loadtest.md "Targets": Rate, "At least 99% of the planned requests started within 10 ms of their time. Otherwise \"the computer was too busy\", which is not a pass"; Time, "p95 under 20 ms"; Failures, "None: every answer is a 302 to the right destination"; Clicks, "Recorded at least 99.9% of the expected, never more. The sum of `click_count` grows by the same number"; Stop, "Recorded at least as many as answered, and at most those plus the ones not answered". Test each target just met and just missed, that each missed one gets its own line with the measured value, and that a measurement under 600 seconds says that it does not count for the release

### Implementation

- [ ] T031 [US3] Write `loadtest/main.go`, package `main`, with the standard library and `pgx` only. It fills the database with SQL: one user, 10,000 links and 1 million clicks over the last 90 days (columns and limits as in `internal/db/migrations/`), with `links.click_count` to match. It sends 100 requests per second for `LOAD_SECONDS` (default 600) on a fixed schedule, whether or not earlier ones were answered, and counts each time from the planned start; to links in random order; with changing visitor addresses from documentation ranges in `X-Forwarded-For`, and changing names of real browsers, none of which Penny takes for a bot; without following redirects. Then it waits until the clicks are written, at most 30 seconds. A second mode sends the same load while Penny is stopped and started, counting answered and unanswered requests, and compares the clicks. Output lines `rate`, `times`, `failures`, `clicks`, `stop`, `result`, as in contracts/loadtest.md "Output"; exit code 0 only if every target is met. Make T030 pass (FR-015 to FR-017; needs T030)
- [ ] T032 [P] [US3] Write `loadtest/compose.yaml`, on top of the real `compose.yaml` (relative paths count from the repository's folder): `app` and `postgres` with `cpuset: "0"`, `mem_limit` 256m and 768m; no published port (`ports: !reset []`); a service for the program from `golang:1.27` that runs `go run ./loadtest` on a core other than 0, with the repository mounted read-only, on the same network and outside these limits. Write `loadtest/test.env`, used in place of `.env`, with nothing secret: a plain word as `POSTGRES_PASSWORD`, `BASE_URL`, its own `NETWORK_RANGE`, `CLIENT_IP_HEADER=X-Forwarded-For` and `TRUSTED_PROXIES` set to that range (FR-015, FR-016)
- [ ] T033 [US3] Write `loadtest/run.sh`, POSIX shell that also runs in Git Bash (set `MSYS_NO_PATHCONV=1`): `docker compose -p penny-load -f compose.yaml -f loadtest/compose.yaml --env-file loadtest/test.env`; build and start Penny and Postgres; fill; measure; then start the stop phase, after 10 seconds `stop` the app as Compose normally does and `start` it again, and let the program compare. A trap for exit, Ctrl+C and failure runs `down -v --remove-orphans`, so it never touches another Penny. It ends with the program's exit code (FR-015; needs T031, T032)
- [ ] T034 [US3] Run `LOAD_SECONDS=60 sh loadtest/run.sh` and check the output, that no container or volume of `penny-load` is left, also after Ctrl+C, and that the limits are in force (`docker stats`, `docker inspect`). Then add to `README.md` under "Development" a part "Load test": the command, that it needs Docker, a POSIX shell and 2 processor cores, takes about 12 minutes and a quiet computer, `LOAD_SECONDS`, that the same command runs it on another server, and a warning not to do that on a server in use, because it takes a whole core (FR-015; US3 scenario 5; needs T033)
- [ ] T035 [US3] Main conversation: with nothing else running, run `sh loadtest/run.sh` for the full 10 minutes on the code after the corrections. If a target is missed, find the cause, have `implementer` correct it with a test, and run again; the target is not lowered without a change to the PRD. Write `specs/009-release/results/load-test.md`: "Date, commit, kind of computer, limits, the program's output, passed or failed" (FR-018, FR-019, SC-003; needs T027, T028, T034)

**Checkpoint**: `result PASSED` is recorded.

---

## Phase 6: User Story 4 - Start and keep up to date with only the documentation (Priority: P2)

**Goal**: A stranger starts Penny in minutes, and an operator moves to a newer version without fear for their links.

**Independent Test**: On a computer that never had Penny, follow the README from a fresh copy to a first working link, with a clock
running. Then follow the update steps from an older version with data.

### Writing

- [ ] T036 [P] [US4] Write `CHANGELOG.md`, newest first, with the entry 1.0.0. First, what to change before updating: a removed `PROXY_PROVIDER` value and the removed HTTPS proxy, with a link to "Updating" in `docs/deployment.md`. Then what 1.0.0 contains, the corrections of the review that an operator should know of, and the known limits (source code only, no Google sign-in, one app instance, and what `.grype.yaml` and the report accept) (FR-025; needs T029)
- [ ] T037 [P] [US4] Write `SECURITY.md`: report a weakness privately with "Report a vulnerability" under the "Security" tab of the repository's page at GitHub, not in a public issue; which version gets corrections (the newest). No email address and no name (FR-024)
- [ ] T038 [US4] Rework `README.md` as that of a finished product: at the beginning, what Penny does, for whom (one person or a small team, for marketing links next to an existing site), and what it leaves out on purpose (the "Non-goals" of `docs/prd.md`: no public registration or guest links, no email, no teams, one app instance, English only); how to start; where to find the rest (`docs/deployment.md`, `CHANGELOG.md`, `SECURITY.md`); and what a version number promises: semantic versioning, over links, settings, the API under `/api/v1` and the connector's tools; safe changes, and a new first number for manual work or something that no longer works the same. Remove "being built step by step" and every promise of Google sign-in (FR-020, FR-022, FR-024; needs T036, T037)
- [ ] T039 [US4] Complete "Updating" in `docs/deployment.md`, keeping "Before updating to 1.0.0": how to see which versions exist (`git fetch --tags`, `git tag`); read `CHANGELOG.md`; back up; change removed settings first; note the current version (`git describe --tags --always`, which before 1.0.0 is a commit); get the new version by its tag; `docker compose build --pull`; `docker compose up -d --wait`; check. Going back: get the old tag or commit, build, and restore the backup made before the update as in "Restoring", because migrations only go forward. Say what differs under a hosting panel (FR-021; needs T017, T036)

### Trying it

The main conversation runs these, with `browser-check` for pages. What fails goes to `implementer`, and the trial is repeated.

- [ ] T040 [US4] Quickstart row 9: from a fresh clone, with only `README.md` and a clock, to a first working link in under 10 minutes. For the empty build cache, use a new builder of `docker buildx` and remove it afterwards; do not prune the computer's cache (SC-006; needs T038)
- [ ] T041 [US4] Quickstart row 10: in a clone at the commit `1ce48e3` (the state before this feature), with data, follow "Updating" in `docs/deployment.md` to the new state, then the way back; counts equal both times. Add both to `specs/009-release/results/restore-test.md` (SC-007; needs T039)
- [ ] T042 [US4] Quickstart row 14: the version at `1ce48e3` with the removed preset, a header name and a trusted proxy; follow "Before updating to 1.0.0" in `docs/deployment.md` and update, and see that failed logins are still counted per visitor. Then update without those steps and see a clear refusal to start that names the allowed values (SC-011, FR-032, FR-033; needs T039)
- [ ] T043 [US4] Quickstart row 16: run the nginx example of `docs/deployment.md` in front of a trial Penny with a self-made certificate: HTTPS works, the login cookie is `Secure`, visitors are told apart, and no visitor address is in nginx's logs (FR-030; needs T008)
- [ ] T044 [US4] Quickstart row 11: try every command in `README.md` and `docs/deployment.md`, open every link, and compare each setting with `.env.example`, `compose.yaml`, `internal/config/` and `internal/mcp/settings.go`. Correct what differs in these files. List for the maintainer what cannot be tried here, such as a real CDN, a hosting panel and a Mac (FR-023; needs T038, T039)

**Checkpoint**: The documentation alone is enough to start, update and go back.

---

## Phase 7: User Story 5 - Release version 1.0.0 (Priority: P3)

**Goal**: One place shows that every promise for v1 was checked, and a few written steps publish the version.

**Independent Test**: Read the list of checks, find a result for each criterion of the PRD, and follow the release steps up to the
point where the maintainer decides.

- [ ] T045 [US5] Write `docs/releasing.md`, steps for the maintainer only: first, change the settings of the running server as in "Before updating to 1.0.0", because a merge into `main` deploys and Penny would otherwise refuse to start; run all checks under "Before merging" again, the weakness checks included, and see that CI passed for `dev`; turn on private vulnerability reporting at GitHub; merge `dev` into `main`; tag `v1.0.0`; see that the tag has the same files as the checked commit (`git diff` between them is empty); push; publish the release on GitHub with the notes from `CHANGELOG.md` and no attached files (FR-028; needs T036, T037)
- [ ] T046 [US5] Quickstart row 13: follow `docs/releasing.md` in a scratch clone without a remote, up to the tag, and see that the tag marks the same files. The maintainer allowed this merge into `main` and the tag in the scratch clone only, never in the real repository (needs T045)
- [ ] T047 [US5] Write `specs/009-release/results/release-checks.md`: "Each success and acceptance criterion of the PRD: passed or failed, how it was checked, the test that covers it. Below it, what only the maintainer can check". One row for each of the 4 rows of "Success criteria" and the 9 items of "Acceptance criteria (sample)" in `docs/prd.md`, each with the name of the test function, or how it was tried. A failed one is shown as failed, and the feature is then not finished. Below: changing the settings of the running server before the update, a phone and a printed code, a real CDN or hosting panel, a Mac, turning on private reporting at GitHub, the release itself, and what T044 listed. Do not change `docs/prd.md` (FR-026, SC-008; quickstart row 12; needs T018, T029, T035, T040 to T044)

**Checkpoint**: Every criterion has a result, and nothing is merged into `main`, tagged or published.

---

## Phase 8: Final checks

- [ ] T048 Compare the result with FR-001 to FR-036 and SC-001 to SC-012 in `specs/009-release/spec.md` with `spec-reviewer`, quickstart row 7 included, and have `implementer` close any gap. Check that in `internal/web/` and `internal/mcp/` nothing changed except for findings (FR-029), and that `README.md` and `.github/workflows/checks.yml` have the same commands and versions
- [ ] T049 Repeat what later changes may have made outdated, and update the commit in the files of `specs/009-release/results/`: `sh loadtest/run.sh` if redirects, clicks, the database or Compose changed after T035; the restore of T018 if the database, `compose.yaml`, `scripts/backup.sh` or the guide's steps changed. Repeat the search of T025 for the commits made since, and the search of T012 in all current files and in the commit messages of this branch (SC-009, SC-010)
- [ ] T050 Have `check-runner` run all checks under "Before merging" in `README.md`, both weakness checks and the backup test included, and see them pass, and that Penny runs with `docker compose up` (SC-005; needs T048, T049)

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> US5 -> Final checks
```

- **US1** needs the foundation only.
- **US2** reviews what gets released, so it comes after the removals and the backup script.
- **US3** can be built after the foundation, but its recorded run (T035) comes after the corrections of US2.
- **US4** describes the backup of US1, and its change list needs the report of US2.
- **US5** needs the results of all the others.

Within a story: tests, then the implementation, then the trial by hand.

### Parallel opportunities

- Foundational: T006, T007, T010 and T011 are in separate files.
- US2: the four reviews T020 to T023, because they only read.
- US3: T032 beside T030 and T031.
- US4: T036 beside T037.
- With `implementer`, never two at once: they share files and the test database. The load test runs alone, because other work would
  falsify its times.

### Example: User Story 2

```text
First:    T019 a Penny to review
Together: T020, T021, T022, T023 (one spec-reviewer each)
Then:     T024, T025 -> T026 -> T027, T028 -> T029
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1. A lost server can then be rebuilt.
2. **Safe to rely on**: add US2.
3. **Fast enough**: add US3.
4. **For strangers**: add US4.
5. **Release**: add US5 and the final checks.

Phases of more than about 8 tasks go to `implementer` in parts that each end with passing tests: Phase 2 as T004 to T007, T008
to T012, and T051. In Phase 4, only T024, the corrections and the report change files. In Phase 6, T036 to T039 are written first, then tried.
Use `model: opus` for the backup (T013, T014) and for corrections about access or sign-in.

Commit after each phase or part, through the `git-flow` subagent on `feature/009-release`. The feature is finished only when T050
passes, and then merges into `dev`. Merging into `main`, tagging and publishing are left to the maintainer.

