# Research: Release 1.0

Versions were checked and the findings below tried on 2026-12-27, in throwaway containers and a scratch copy.

## Known weaknesses in Go and the libraries

- **Decision**: raise `go` in `go.mod` to 1.27.5 and `github.com/quic-go/quic-go` to 0.59.1, as the first change of this feature. Add
  govulncheck 1.11.0, started with `go run` and not added to `go.mod`, to the checks before merging.
- **Rationale**: with Go 1.27.0, govulncheck reports 20 weaknesses that Penny's code can reach, among them two in `html/template` and
  several in `net/http`. With both changes it reports none, and the project builds and passes `go vet`. `quic-go` comes in through Gin
  and Penny never starts HTTP/3, but the update costs nothing.
- **Old images on a computer**: the official Go image does not fetch another Go by itself. With 1.27.5 in `go.mod`, a build with an older
  local image stops with a clear message instead of quietly using a weak version. The update steps use `docker compose build --pull`.

## Known weaknesses in the images

- **Decision**: Grype 0.124.0, limited to weaknesses that have a correction, for Penny's image and `postgres:18-alpine`.
  It reads image files made with `docker save`, and keeps its database in a named volume.
- **Rationale**: it needs no account and runs in Docker. Its first run downloads a large database, which took minutes here, so it must be
  kept between runs. Reading saved files avoids fetching images again, and avoids giving a scanner Docker's socket, which is control over
  the whole computer.
- **First result**, with the newest images of the day:
  - **Alpine 3.25**, under Penny, has open weaknesses in BusyBox. Penny only uses it for the health check inside the container, so a visitor
    does not reach it. Updating packages in the Dockerfile would need emulation for ARM, which the image avoids so far. Judge it in the review,
    and take a newer Alpine image if there is one.
  - **Postgres** (`18-alpine`, version 18.7) has the same ones in BusyBox and a critical one in its Kerberos library (CVE-2026-155441). Penny logs in
    to it with a password and never with Kerberos, and it is not reachable from the internet. Confirm this in the review, and take a newer image
    if there is one.
- **What cannot be corrected here**: a finding inside the Postgres image that waits for a new image is judged by hand: can it be
  reached in Penny's setup? The answer goes into the security report. An accepted one is listed in `.grype.yaml` with its reason as a comment.
- **Alternatives considered**: Trivy, whose releases and images were tampered with in March 2026; it is not needed as Grype does the same.
  Docker Scout wants an account.

## HTTPS without a proxy of our own

- **Decision**: remove the Caddy service, `Caddyfile`, its volume and its settings. The guide describes what any proxy must do, and gives a complete nginx
  example.
- **Rationale**: Caddy was only a convenience for a server that has nothing in front. It was the one part facing the internet, and its newest image
  (2.11.9, built with Go 1.27.3) has open weaknesses in `net/http`, HTTP/2 and OpenSSL. Without it there is one image less to watch.
- **What gets harder**: someone with an empty server has to set up a proxy and certificates. Trying Penny on one's own computer stays the same.
- **Alternatives considered**: HTTPS inside Penny, which needs certificate handling and ports 80 and 443, and would clash with proxies people already
  have.

## Removing two company names

- **Decision**: reword the settings example, Compose file, README, guide and the specifications of 001 and 005. Remove the preset and its tests from
  `internal/config`. `PROXY_PROVIDER` keeps `none` and `cloudflare`.
- **Rationale**: the preset had no header of its own and always needed `CLIENT_IP_HEADER`. That setting alone does the same, already in the running
  version, so a server can be changed before it is updated.
- **What stays**: the advice on hosting panels (finding the network's range, mounting a logo, container names) is useful for any of them.
- **Limit**: the names stay in 14 earlier commits, in some commit messages and on GitHub. The maintainer decided not to change the history.

## CI

- **Decision**: one GitHub Actions workflow, `.github/workflows/checks.yml`, for every push, every pull request, a weekly run and a start by hand. Its
  jobs run side by side: lint and generated code; tests with the race detector; secrets in files and history; the backup script; known weaknesses; the
  image for amd64 and arm64. The weekly run only does the known weaknesses.
- **Rationale**: the code is already on GitHub. Each job uses the Docker commands of the README, so a failure can be repeated on any
  computer. Pushes are covered as well as pull requests, because features are merged without one here.
- **Safety**: `permissions: contents: read`, no secrets, and the event `pull_request`, never `pull_request_target`, which would give a stranger's code more
  rights. The only action is `actions/checkout` 7.0.1, fixed to commit `3d3c42e5aac5ba805825da76410c181273ba90b1`, with `persist-credentials: false`.
  A tag can be moved to other code; a commit cannot.
- **Limits**: GitHub may switch off the weekly run of a public repository after about 60 days without activity; check this in its documentation. A
  failure does not block a merge or the deployment from `main` by itself.
- **Keeping both the same**: the commands stand in the README and in the workflow. A comment in each points to the other.
- **Alternatives considered**: running CI only for pull requests, which would miss this project's merges; ready-made actions for Go, lint and scanning,
  each one more part to trust; deploying from CI, which would need secrets.

## Security review

- **Decision**: four separate read-only reviews by `spec-reviewer`, each with some of the areas in FR-010, on a running Penny where that helps.
  The main conversation confirms every finding by reproducing it, rates it by FR-012 and writes the report.
  1. Setup, login, sessions, limits, link passwords, the server command
  2. Roles, API keys, the connector
  3. Forged requests, injected text, where links lead, protective headers, caching, excessive requests
  4. Visitor addresses, proxy headers, secrets in logs and errors, Compose, Dockerfile, deployment guide
- **Rationale**: each area gets a fresh look across all features. Reproducing keeps wrong findings out.
- **Alternatives considered**: a scanner for running websites, which finds little in a small server-rendered app that sets strict headers.

## Backup

- **Decision**: `scripts/backup.sh`, a short POSIX shell script that a cron line starts. It uses `pg_dump -Fc` inside the database container,
  and `scp` and `ssh` for the copy. See [contracts/backup.md](contracts/backup.md).
- **Rationale**: failing safely (FR-003) needs a temporary name, a check and the right order, which is too much for one cron line that people
  copy from a guide. A file can be tested. It is not part of the program or its image.
- **Checking a backup**: read it completely with `pg_restore -f /dev/null`. On a file cut to a fraction of its size, `pg_restore --list` still reported
  success, because it reads only the beginning. The full read failed as it should.
- **Size and time**: 10,000 links and 1 million clicks make a file of 57 MB in 3 seconds; reading it takes 5 seconds.
- **Alternatives considered**: a service in Compose, which the maintainer rejected; copying the database's files, which needs a stop and the
  same Postgres version; `rsync`, which many servers do not have.

## Restore

- **Decision**: one procedure for a new server and for going back: start only the database, stop the app, drop and create the database, restore in one
  transaction, start everything.
- **Rationale**: tried with the data above: 5 seconds, and all rows were there. Dropping first also covers the case that Penny already started and
  created empty tables. One transaction means that a failed restore leaves an empty database and never half of the data.
- **Older backups**: Penny's migrations run at the next start. They only go forward, so going back to an older version always means restoring the
  backup made before the update.
- **Trying a backup**: restore into a separate container without a network port, count links and clicks, and remove it.

## Load test

- **Decision**: a small Go program in `loadtest/`, using the standard library and `pgx`, started by `loadtest/run.sh`. It uses the real
  `compose.yaml` with a second file on top, under its own project name, network range and volumes. See
  [contracts/loadtest.md](contracts/loadtest.md).
- **Rationale**: vegeta, used so far, measures times but cannot fill the database, compare clicks or stop Penny halfway. With those parts needed
  anyway, sending requests is a few lines more.
- **The size of a small server**: Penny and Postgres are both pinned to processor core 0 and so share it. Memory is 256 MB for Penny and 768 MB for
  Postgres. The sender runs on other cores. Pinning was tried and works in Docker Desktop. Giving each half a core instead would pause them in
  turns and measure something no server does.
- **Honest times**: requests start on a fixed schedule, whether or not earlier ones were answered, and time counts from the planned start.
  Otherwise a pause in Penny would also pause the test and hide itself.
- **Length**: 10 minutes for the recorded result, as the spec demands. `LOAD_SECONDS=60` gives a quick look while working on something.
- **Alternatives considered**: k6, which is another tool with its own language and would still need the parts around it.

## Reporting a weakness

- **Decision**: `SECURITY.md` points to "Report a vulnerability" on the repository's page at GitHub. The maintainer has to turn on private
  vulnerability reporting there before the release; it is a step in the release guide.
- **Rationale**: it is private and needs no email address in the repository.

## Private data in the history

- **Decision**: gitleaks for credentials, as before, and a listing of every email address, domain and IP address ever added, read by hand.
- **First result**: email addresses use `example.com`, and domains are examples or public services. A few IP addresses in tests lie outside the
  ranges meant for examples and still have to be looked at. For the maintainer to decide: the name in the PRD's byline and the address on the
  commits.

## Documentation

- **Decision**: the README stays the way in. `docs/deployment.md` gets "Backups", "Restoring" and "Updating". New files: `CHANGELOG.md`,
  `SECURITY.md` and `docs/releasing.md`.
- **Version numbers** follow semantic versioning. What counts as a promise: links, settings, the API under `/api/v1`, and the connector's tools.
