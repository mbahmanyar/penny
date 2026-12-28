# Data Model: Release 1.0

The database does not change, unless a finding of the security review needs it. There is no migration planned.

## Files on a server

| File | Rules |
| --- | --- |
| `penny-YYYYMMDD-HHMMSS.dump` | A finished and checked backup. Time in UTC. Readable only by the user who made it |
| `penny-….dump.partial` | A backup in progress. Removed when it fails. Never counts as a backup |

**States of a backup**: partial, then checked and renamed, then copied, then deleted after 14 days. A failure stops at the current state, and nothing
older is deleted.

## Records in `specs/009-release/results/`

| File | Holds |
| --- | --- |
| `security-review.md` | For each area in FR-010: how it was checked and the result. For each finding: rating, what was wrong, correction, test. Accepted low ones with their reason |
| `load-test.md` | Date, commit, kind of computer, limits, the program's output, passed or failed |
| `restore-test.md` | Date, versions, counts before and after for each table, checks by hand, time taken, the update and the way back |
| `release-checks.md` | Each success and acceptance criterion of the PRD: passed or failed, how it was checked, the test that covers it. Below it, what only the maintainer can check |

They name no uncorrected weakness in a way that helps to exploit it, and no real computer, address or person.
