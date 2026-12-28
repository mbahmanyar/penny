#!/bin/sh
# Makes a backup of Penny's database, checks it, copies it to another machine and deletes old ones.
# Any failure ends it with an error, before it deletes anything.
#
# Settings, from the environment:
#   BACKUP_DIR        where backups are kept; "backups" in Penny's folder if not set
#   BACKUP_COPY_TO    user@host:folder on another machine; the folder must exist
#   BACKUP_KEEP_DAYS  backups in BACKUP_DIR older than this are deleted; 14 if not set
#   DB_CONTAINER      the database container, if a hosting panel starts Penny and not Docker Compose
# Each Penny needs a BACKUP_DIR and a copy folder of its own.
set -eu
umask 077
CDPATH=
# Cron may look for programs in fewer places than a login does.
PATH=${PATH:+$PATH:}/usr/local/bin:/usr/bin:/bin:/snap/bin
export PATH

partial=
step="reading the settings"
finish() {
    status=$?
    [ -z "$partial" ] || rm -f "$partial"
    [ "$status" = 0 ] || printf 'backup.sh: failed while %s\n' "$step" >&2
    exit "$status"
}
trap finish EXIT
trap 'exit 1' HUP INT TERM

invalid() {
    printf 'backup.sh: %s\n' "$1" >&2
    exit 2
}

# Runs a program in the database container. After an hour, something hangs, and cron would start the next run
# beside it. What still runs a minute after being told to end is killed.
db() {
    if [ -n "${DB_CONTAINER:-}" ]; then
        timeout -k 60 3600 docker exec -i "$DB_CONTAINER" "$@"
    else
        (cd "$penny" && timeout -k 60 3600 docker compose exec -T postgres "$@")
    fi
}

penny=$(cd "$(dirname "$0")/.." && pwd)
dir=${BACKUP_DIR:-$penny/backups}
case $dir in
/*) ;;
*) dir=$PWD/$dir ;;
esac
dir=${dir%/}

# 0 or a number that find misunderstands could delete every backup.
keep=${BACKUP_KEEP_DAYS:-14}
case $keep in
*[!0-9]* | 0* | ?????*) invalid "BACKUP_KEEP_DAYS must be a whole number from 1 to 9999" ;;
esac

# Without a host, scp would copy to this server. Whether a space needs quotes depends on the version of scp.
copy_to=${BACKUP_COPY_TO:-}
host=${copy_to%%:*}
folder=${copy_to#*:}
if [ -n "$copy_to" ]; then
    case $copy_to in
    *:?*) ;;
    *) invalid "BACKUP_COPY_TO must look like user@host:folder" ;;
    esac
    case $host in
    '' | -* | */*) invalid "BACKUP_COPY_TO must look like user@host:folder" ;;
    esac
    case $folder in
    *[!A-Za-z0-9._/~-]*) invalid "the folder in BACKUP_COPY_TO may only have letters, digits and . _ / ~ -" ;;
    esac
fi

step="preparing the folder $dir"
mkdir -p "$dir"
name=penny-$(date -u +%Y%m%d-%H%M%S).dump
# Fails if the file exists, so that two runs never write to the same one.
set -C
: >"$dir/$name.partial"
set +C
partial=$dir/$name.partial

step="writing the dump"
db pg_dump -U penny -d penny -Fc --lock-wait-timeout=60s </dev/null >"$partial"
sync "$partial"

# --list would read only the beginning.
step="checking the dump"
db pg_restore -f /dev/null <"$partial"

step="renaming the dump"
mv -f "$partial" "$dir/$name"
partial=

if [ -n "$copy_to" ]; then
    step="copying to $copy_to. The backup on this server is good: $dir/$name"
    # Cron cannot answer a question, and a lost connection must not keep the script waiting.
    set -- -o BatchMode=yes -o ConnectTimeout=30 -o ServerAliveInterval=30
    scp "$@" "$dir/$name" "$host:$folder/$name.partial" </dev/null
    # shellcheck disable=SC2029 # The names are meant to be filled in here.
    ssh "$@" "$host" "mv -f -- $folder/$name.partial $folder/$name" </dev/null
fi

# Only names that this script makes, so that a backup named by hand stays.
# "+13" means 14 days or more. The slash makes find follow a symbolic link to the folder itself.
step="deleting old backups in $dir"
two='[0-9][0-9]'
find "$dir/" -maxdepth 1 -type f -name "penny-$two$two$two$two-$two$two$two.dump" ! -name "$name" \
    -mtime "+$((keep - 1))" -exec rm -f {} +

step="reporting the result"
if [ -n "$copy_to" ]; then
    printf 'Backup: %s, copied to %s\n' "$dir/$name" "$copy_to"
else
    printf 'Backup: %s, only on this server. Set BACKUP_COPY_TO to copy it to another machine.\n' "$dir/$name"
fi
