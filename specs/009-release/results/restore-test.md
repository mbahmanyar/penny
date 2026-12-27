# Restore test

Rows 1 to 6 of [quickstart.md](../quickstart.md), by the steps of "Backups", "Restoring" and "Trying a backup" in `docs/deployment.md`.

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
