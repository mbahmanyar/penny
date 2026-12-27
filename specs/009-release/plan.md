# Implementation Plan: Release 1.0

**Branch**: `feature/009-release` | **Date**: 2026-12-27 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/009-release/spec.md`

## Summary

Penny itself changes little: a newer Go, one newer library, and whatever the security review finds. Around it come a tested backup script, a
load test that runs with one command, and finished documentation. The optional HTTPS proxy and one CDN preset are removed. CI repeats the checks on every push. The proof that Penny keeps the PRD's promises is written down in this folder. The
reasons behind each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27.5 (from 1.27.0); POSIX shell for two scripts

**Primary Dependencies**: as in 007; `quic-go` raised to 0.59.1. Tools run in Docker or with `go run`, not added to `go.mod`: govulncheck 1.11.0,
Grype 0.124.0. CI: GitHub Actions with `actions/checkout` 7.0.1

**Storage**: Postgres 18; no change to the schema

**Testing**: `go test` with a real Postgres, a shell test for the backup script, the load test, and checks by hand from the quickstart

**Target Platform**: Linux server with Docker Compose; the load test also on Docker Desktop

**Project Type**: web service, plus scripts and documentation around it

**Performance Goals**: 95% of redirects under 20 ms at 100 per second, on one core and 1 GB for Penny and Postgres together

**Constraints**: nothing new in the dashboard, API or connector; no weakness described before it is corrected; nothing merged into `main`

**Scale/Scope**: 10,000 links and 1 million clicks in the load test; the whole product in the review

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.2.0, amended with this plan for CI.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | Two scripts and one small test program. No backup service, no monitoring, and no HTTPS proxy any more. Google sign-in and downloads are not prepared for |
| II. One binary, one database | Pass | The load test and scripts are tools of the repository, and are not in the image. Compose loses a service and gets none |
| III. One service layer | Pass | Unchanged. The review checks it across all three interfaces |
| IV. Links always work | Pass | Measured under load, during a stop and after a restore |
| V. Private and safe to publish | Pass | Backups are readable only by their owner. The history is searched. Reports name nothing private |
| VI. Core logic is tested | Pass | Each corrected finding gets a test that failed before. The backup script has a test, because its mistakes lose data unnoticed |
| Technical constraints | Pass | The load test proves the 20 ms that the constitution asks for before v1.0 |

**New dependencies**: none in the program.

**PRD**: updated with the spec, before any code.

## Project Structure

### Documentation (this feature)

```text
specs/009-release/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── backup.md        # the script, restoring, updating
│   └── loadtest.md      # command, course, output, targets
├── checklists/requirements.md
├── results/             # security-review, load-test, restore-test, release-checks
└── tasks.md             # created by /speckit-tasks
```

### Repository root

```text
scripts/
├── backup.sh            # new
└── backup_test.sh       # new: with stand-ins for docker, scp and ssh
.github/workflows/checks.yml  # new: the checks before merging, on every push
loadtest/
├── run.sh               # new: starts, stops and always cleans up
├── compose.yaml         # new: limits, on top of the real compose.yaml
├── test.env             # new: settings in place of .env, nothing secret
├── main.go              # new: fills, sends, compares
└── main_test.go         # new: percentiles and the verdict
go.mod, go.sum           # changed: Go 1.27.5, quic-go 0.59.1
.grype.yaml              # new: accepted findings, each with its reason
README.md                # changed: a finished product; new checks; updating
CHANGELOG.md             # new
SECURITY.md              # new
docs/deployment.md       # changed: backups, restoring, updating
docs/releasing.md        # new: steps for the maintainer
Caddyfile                # removed
compose.yaml             # changed: without Caddy and its volume
.env.example, .dockerignore  # changed: without Caddy and the two names
internal/config/         # changed: one preset less, and its tests
specs/001-*, specs/005-* # changed: only the two names
internal/                # otherwise changed only to correct findings
```

**Structure Decision**: `loadtest/` and `scripts/` stay outside `cmd/` and `internal/`, because they are not part of Penny. The load test uses the real
`compose.yaml`, so that it measures what people run.

## Build order

Each step ends with passing tests.

1. **Newer Go and library** (story 2): first, so that everything after it is tested with what gets released. Add the two checks for known weaknesses.
2. **Removals** (FR-030 to FR-033): Caddy, the preset, the two names, the nginx example. Before the review, so that it sees what gets released.
3. **CI** (FR-034 to FR-036): now, so that everything after it is checked on each push. Later checks are added to it together with the README.
4. **Backup and restore** (story 1): the script and its test, the guide, then the full loss and restore by the written steps.
5. **Security review** (story 2): four reviews, reproduce, rate, correct with tests, report.
6. **Load test** (story 3): after the corrections, because they can change the speed. A short run while building it, the full run on the final code.
7. **Documentation** (story 4): README, updating, changes, reporting a weakness; then try every command.
8. **Release checks** (story 5): each criterion with its evidence, the history, `docs/releasing.md`. Then finish into `dev` and stop.

The four reviews only read, so they may run at the same time. Work that changes files goes to one `implementer` at a time; use Opus for the
backup and for corrections about access or sign-in. The load test runs alone, because other work would falsify its times.

## Risks

- **A correction after the load test or restore test makes the result outdated.** Results name the commit. Anything that touches redirects, clicks,
  the database or Compose afterwards means running the affected one again.
- **The target is missed on one core.** Both programs, the disk and Docker Desktop share it. First find the cause; the target stays (FR-019).
  Docker Desktop's disk is slower than a server's, so a miss there can be compared with a real server.
- **The backup script deletes the wrong files.** It only deletes names that it makes itself (`penny-YYYYMMDD-HHMMSS.dump`) directly in its folder, after everything else succeeded. The test
  puts other files beside them.
- **Cron runs with few settings and hides errors.** The script finds its own folder, and the guide's cron line keeps the output. Tried in a minimal
  environment.
- **The update stops a running server that still uses the preset.** Penny then refuses to start, and links stop working. A merge into `main` deploys, so
  the maintainer changes the server's settings before it. `CHANGELOG.md` and the release guide put this first.
- **CI runs code from strangers' pull requests.** It has only reading rights and no secrets, so there is nothing to take. The workflow is part of the
  security review.
- **CI and the README drift apart.** Whoever changes a check changes both; the final checks compare them.
- **The names remain in the public history.** Accepted by the maintainer. Agents get the names in their task and must not write them into
  files or commit messages.
- **A restore under a hosting panel differs**, and cannot be tried here. The guide gives the commands with container names, and it is on the maintainer's list.
- **The images contain weaknesses without a newer image.** Already true for Alpine and Postgres, see research.md. Those that a visitor cannot reach are
  accepted with a reason.
- **New weaknesses become known at any time**, so a check can fail without a change to Penny. That is its purpose. SC-005 counts on the day of
  finishing, and the release guide repeats the check.
- **Something private is in the history.** The repository is already public, so it counts as known: the maintainer is told at once, and a credential is
  replaced. Nothing rewrites history without being asked.
- **Weaknesses are visible before they are corrected**, because every push is public. These documents name some that step 1 corrects, so the first push
  of this branch waits until step 1 is done. Later findings stay out of files and commit messages until their correction is ready.

## Complexity Tracking

No violations to justify.
