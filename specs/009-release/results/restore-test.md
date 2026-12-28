# Restore test

Rows 1 to 6, 10 and 14 of [quickstart.md](../quickstart.md). Rows 1 to 6 follow the steps of "Backups", "Restoring" and "Trying a backup" in `docs/deployment.md`.

- **Date**: 2026-12-27
- **Versions**: Penny at commit `0d5c38f`, PostgreSQL 18.7, Docker 29.5.3, Compose 5.1.4, Ubuntu 24.04 under WSL 2
- **Result**: passed

## The loss and the restore

The installation was removed with its containers, volume, image and folder. Only a copy of the last backup was kept. Penny was then set up
from a fresh clone, with another `POSTGRES_PASSWORD`.

**Time taken**: 15 seconds, by a script and with Docker's build cache filled. The limit is 30 minutes (SC-001). Not in this figure: a
first build without the cache, reading the guide, typing, and moving the domain.

| Table | Before | After | Same contents |
| --- | --- | --- | --- |
| `users` | 2 | 2 | Yes |
| `sessions` | 2 | 2 | Yes |
| `password_tokens` | 1 | 1 | Yes |
| `links` | 6 | 6 | Yes |
| `clicks` | 250 | 250 | Yes |
| `api_keys` | 3 | 3 | Yes |
| `audit_log` | 7 | 7 | Yes |
| `schema_migrations` | 1 | 1 | Yes |

"Same contents" compares a checksum over all rows of the table.

## Checks by hand

| Row | Check | Result |
| --- | --- | --- |
| 1 | Back up while a link is opened 200 times | One dated file; all 200 answers were the redirect |
| 3 | Active link, with tags and UTM fields | Leads to its destination |
| 3 | Address in the QR code | Leads to its destination. The QR code made again is identical to the file from before the loss |
| 3 | Disabled, expired and deleted link | 410, the fallback, and 404, as before |
| 3 | Link with a password | Asks for it, opens with the old one, refuses a wrong one |
| 3 | Admin and user log in with their old passwords | Works; the dashboard shows the links |
| 3 | Setup page | 404, and no setup token in the log |
| 3 | Old API keys | Work; the one that may only read cannot write |
| 3 | Ask for the slug of the deleted link | Refused as taken |
| 4 | Command of the cron line, in the `docker exec` form, with a copy over SSH | The copy is identical |
| 4 | The same with the other machine stopped | Error; the backup on the server stays |
| 5 | Backup with the database stopped | Error, exit code 1; no new file, the older ones are still there |
| 6 | Try a backup beside the running Penny | Same counts; Penny keeps answering |

Penny writes clicks every 5 seconds. A backup made within that time after a click does not hold it yet.

## Updating and going back

Rows 10 and 14, by the steps of "Updating", "Before updating to 1.0.0" and "Going back" in `docs/deployment.md`.

- **Date**: 2026-12-27
- **Versions**: from commit `1ce48e3`, the state before this feature, to commit `9c8e0d6` and back. There was no tag `v1.0.0` yet, so the
  commit was used in its place
- **Settings of the older version**: the removed `PROXY_PROVIDER` value, a header name of its own and a trusted range
- **Result**: passed

| Table | Rows before the update | After the update | After going back |
| --- | --- | --- | --- |
| `users` | 2 | Same | Same |
| `sessions` | 1 | Same | Same |
| `password_tokens` | 1 | Same | Same |
| `links` | 4 | Same | Same |
| `clicks` | 60 | Same | Same |
| `api_keys` | 1 | Same | Same |
| `audit_log` | 4 at the backup, 5 at the update | Same | Same as at the backup |
| `schema_migrations` | 1 | Same | Same |

"Same" means the same number of rows and the same checksum over all of them. The fifth row of `audit_log` is the login limit that the check below
reached.

| Check | Result |
| --- | --- |
| Update without the steps before 1.0.0 | Penny refuses to start: "PROXY_PROVIDER must be none or cloudflare" |
| The older version after the steps | Starts, no warnings, the login still works |
| Failed logins, before and after the update | One visitor is stopped at the sixth attempt, another one is not affected |
| After the update | Links and the login work, no warnings |
| After going back | Links and the login work. A link created after the update is gone, as the guide says |

The backup before going back ran in Ubuntu 24.04 under WSL 2. In Git Bash on Windows the script stops with an error, and the guide now says so.

## Repeated on the final state

After `compose.yaml` and the guide had changed, the loss and the restore were repeated on 2026-12-27 at commit `702a016`, by the same steps: 14 seconds
with a filled build cache, and all 8 tables with the same counts and contents (1 user, 2 links, 43 clicks, 1 API key, 1 session, 8 entries of the
audit log). A link, the session from before the loss and the old API key worked.
