# Contract: backup, restore and update

## `scripts/backup.sh`

Runs on the server with a POSIX shell, Docker and, for the copy, `ssh` and `scp`. It works from any folder.

| Setting (environment) | Default | Meaning |
| --- | --- | --- |
| `BACKUP_DIR` | `backups` in Penny's folder | Where backups are kept. Created if missing |
| `BACKUP_COPY_TO` | none | `user@host:folder` on another machine. The folder must exist, may only have letters, digits and `. _ / ~ -` in its name, and `ssh` must work without a question |
| `BACKUP_KEEP_DAYS` | 14 | Backups in `BACKUP_DIR` older than this are deleted |
| `DB_CONTAINER` | none | Name of the database container, for a hosting panel that starts Penny itself. Without it, `docker compose` finds it |

Each Penny needs a `BACKUP_DIR` and a copy folder of its own.

**Order**

1. Write the dump to a `.partial` file, readable only by its owner.
2. Read it completely, inside the container. A damaged one is a failure.
3. Rename it to its final name.
4. With `BACKUP_COPY_TO`, copy it under a `.partial` name and rename it there.
5. Delete old backups in `BACKUP_DIR`, and nothing else: only files with a name that the script makes itself, `penny-YYYYMMDD-HHMMSS.dump`
   with digits. A file named by hand, such as `penny-before-print.dump`, is never deleted. Copies elsewhere are never deleted.

**Time limit**: steps 1 and 2 may take an hour each, and the dump waits at most 60 seconds for a locked table. After that, the step has failed.

**Result**: exit code 0 and one line with the file's name. On any failure: a message on standard error that names the step, an exit code other than
0, no `.partial` file left on the server, and step 5 does not run. If only the copy fails, the backup on the server stays.

Without `BACKUP_COPY_TO`, it says that the backup is only on this server.

## `scripts/backup_test.sh`

Runs the script with stand-ins for `docker`, `scp`, `ssh` and `timeout`, in a temporary folder and in seconds. Cases: success with and without a copy; the dump fails;
the dump is damaged; the dump or the check hangs; the copy fails; old backups go only after a full success; other files stay; file rights; a folder with a space.
It is one of the checks before merging.

## In `docs/deployment.md`

- **Backups**: the command, a cron line for every night that keeps its output, the copy, hosting panels, what a backup does not hold (`.env`, the logo), what
  is lost since the last one, slugs that become free again and so an extra backup before printing, and keeping backups private.
- **Restoring**: the steps below, then how to check: open a link, log in, compare the counts.
- **Trying a backup**: in a separate container, without touching Penny.
- **Updating**: read `CHANGELOG.md`, back up, change removed settings first (below), get the version by its tag, `docker compose pull postgres`, `docker compose build --pull`, `docker compose up -d --wait`, check. Going back:
  get the old tag, build, and restore the backup from before.

**Before updating to 1.0.0**, both on the running older version, which already understands them:

1. If `PROXY_PROVIDER` names a CDN other than `cloudflare`: remove the line. Keep `CLIENT_IP_HEADER`, `COUNTRY_HEADER` and `TRUSTED_PROXIES` as they are.
   Run `docker compose up -d`, log in, and look for a warning about a forwarding header.
2. If `COMPOSE_PROFILES=caddy` is set: have another proxy ready with its certificate, stop the old one with `docker compose stop caddy`, start the
   new one, and remove the line. Links do not work in the seconds between the two, because both need ports 80 and 443.

**Steps of a restore**

1. Get Penny in the version that made the backup, or a newer one, with its `.env`.
2. Build Penny, start only the database, and read the whole backup with `pg_restore -f /dev/null`, before anything is deleted. Then stop the app if
   it runs.
3. Drop and create the database `penny`. The guide says in bold that this deletes what is there.
4. Restore with `pg_restore --exit-on-error --single-transaction`.
5. Start everything with `docker compose up -d --wait`.
