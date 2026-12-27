#!/bin/sh
# Tests backup.sh in a temporary folder, with stand-ins for docker, scp, ssh and timeout. Run it on Linux, because a
# Windows disk has no file rights:
#   docker run --rm -v "$PWD:/src" -w /src alpine:3.25 sh scripts/backup_test.sh
set -u
umask 022

script=$(cd "$(dirname "$0")" && pwd)/backup.sh
tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
failed=0
number=0
old="penny-20010101-000000.dump"
recent="penny-20010102-000000.dump"

# Starts a case with a Penny, another machine and stand-ins of its own. A file in bin/ named like
# "dump-fails" makes a stand-in fail.
begin() {
    title=$1
    number=$((number + 1))
    root="$tmp/$number"
    penny="$root/my penny"
    dir="$penny/backups"
    bin="$root/bin"
    remote="$root/remote"
    mkdir -p "$penny/scripts" "$bin" "$remote/copies"
    cp "$script" "$penny/scripts/backup.sh"
    : >"$bin/calls"

    # A complete dump ends with "end". The full read notices when that is missing.
    cat >"$bin/docker" <<'STANDIN'
#!/bin/sh
here=$(dirname "$0")
echo "docker $* (in $PWD)" >>"$here/calls"
[ "${HAS_TIME_LIMIT:-}" = yes ] || exit 64
case "$*" in
*" pg_dump -U penny -d penny -Fc --lock-wait-timeout=60s")
    echo start
    [ ! -e "$here/dump-hangs" ] || { trap '' TERM; exec sleep 20; }
    [ ! -e "$here/dump-fails" ] || exit 1
    [ ! -e "$here/dump-cut" ] || exit 0
    [ ! -e "$here/dump-slow" ] || sleep 2
    echo end
    ;;
*" pg_restore -f /dev/null")
    [ ! -e "$here/check-hangs" ] || exec sleep 20
    [ "$(tail -n 1)" = end ]
    ;;
*) exit 64 ;;
esac
STANDIN
    # The real timeout, but with seconds in place of the hour.
    cat >"$bin/timeout" <<'STANDIN'
#!/bin/sh
here=$(dirname "$0")
echo "timeout $*" >>"$here/calls"
[ "$1 $2 $3" = "-k 60 3600" ] || exit 64
shift 3
export HAS_TIME_LIMIT=yes
exec /usr/bin/timeout -k 1 3 "$@"
STANDIN
    # What scp and ssh need, so that they never ask or wait without end.
    cat >"$bin/options" <<'STANDIN'
#!/bin/sh
for option in BatchMode=yes ConnectTimeout=30 ServerAliveInterval=30; do
    case " $* " in *" -o $option "*) ;; *) exit 1 ;; esac
done
STANDIN
    cat >"$bin/scp" <<'STANDIN'
#!/bin/sh
here=$(dirname "$0")
echo "scp $*" >>"$here/calls"
"$here/options" "$@" || exit 64
while [ $# -gt 2 ]; do shift; done
[ ! -e "$here/scp-fails" ] || { echo start >"$here/../remote/${2#*:}"; exit 1; }
cp "$1" "$here/../remote/${2#*:}"
STANDIN
    cat >"$bin/ssh" <<'STANDIN'
#!/bin/sh
here=$(dirname "$0")
echo "ssh $*" >>"$here/calls"
"$here/options" "$@" || exit 64
[ ! -e "$here/ssh-fails" ] || exit 255
while [ $# -gt 1 ]; do shift; done
cd "$here/../remote" && sh -c "$1"
STANDIN
    chmod +x "$bin/docker" "$bin/timeout" "$bin/options" "$bin/scp" "$bin/ssh"
}

# Runs the script from another folder with as few settings as cron gives, plus those named here.
run() {
    (cd "$root" && env -i PATH="$bin:/usr/bin:/bin" "$@" sh "$penny/scripts/backup.sh") \
        </dev/null >"$root/out" 2>"$root/err"
    status=$?
}

check() {
    what=$1
    shift
    "$@" && return
    failed=1
    echo "FAILED: $title: $what"
    sed 's/^/    /' "$root/out" "$root/err"
}

not() { ! "$@"; }
says() { grep -q -e "$2" "$root/$1"; }
called() { grep -q -e "$1" "$bin/calls"; }
exists() { [ -e "$1" ] || [ -L "$1" ]; }
rights() { [ "$(stat -c %A "$1")" = "$2" ]; }
# The new ones, without those that a case puts there.
backups() { find "$1/" -name 'penny-[0-9]*-[0-9]*.dump' ! -name 'penny-2001*'; }
partials() { find "$1/" -name '*.partial'; }

# Puts a file into a folder: name, and age in hours.
aged() {
    mkdir -p "$(dirname "$1")"
    echo old >"$1"
    touch -d "@$(($(date +%s) - $2 * 3600))" "$1"
}

succeeds() {
    check "exit code 0" [ "$status" = 0 ]
    check "nothing on standard error" [ ! -s "$root/err" ]
    check "one new backup" [ "$(backups "$1" | wc -l)" = 1 ]
    check "the backup is complete" [ "$(tail -n 1 "$(backups "$1")")" = end ]
    check "no .partial file" [ -z "$(partials "$1")" ]
    check "one line with the file's name" [ "$(grep -c "$(basename "$(backups "$1")")" "$root/out")/$(wc -l <"$root/out")" = 1/1 ]
}

# Fails at a step, with the older backup still there.
fails() {
    check "an exit code other than 0" [ "$status" != 0 ]
    check "names the step '$1'" says err "$1"
    check "no success on standard output" [ ! -s "$root/out" ]
    check "no .partial file" [ -z "$(partials "$dir")" ]
    check "the older backup stays" exists "$dir/$old"
}

# Refuses a setting before it does anything.
refuses() {
    fails "$1"
    check "names the setting" says err "$2"
    check "does nothing" [ ! -s "$bin/calls" ]
}

begin "without a copy"
run
succeeds "$dir"
check "says that it is only on this server" says out "only on this server"
check "only the owner can read the backup" rights "$(backups "$dir")" -rw-------
check "only the owner can open the folder" rights "$dir" drwx------
check "asks Compose in Penny's folder" called "docker compose exec -T postgres pg_dump .*(in $penny)"
check "reads all of the backup" called "docker compose exec -T postgres pg_restore -f /dev/null"

begin "with the name of the container"
run DB_CONTAINER=panel-db
succeeds "$dir"
check "dumps there" called "docker exec -i panel-db pg_dump"
check "checks there" called "docker exec -i panel-db pg_restore"
check "does not ask Compose" not called compose

begin "with a copy"
run BACKUP_COPY_TO=me@example.com:copies
succeeds "$dir"
name=$(basename "$(backups "$dir")")
check "copies under a .partial name" called "scp .* me@example.com:copies/$name.partial"
check "the copy is complete" cmp "$dir/$name" "$remote/copies/$name"
check "no .partial file there" [ -z "$(partials "$remote")" ]
check "does not say that it is only here" not says out "only on this server"

begin "the dump fails"
aged "$dir/$old" 999
touch "$bin/dump-fails"
run
fails "writing the dump"
check "no new backup" [ -z "$(backups "$dir")" ]

for panel in "" panel-db; do
    begin "the dump hangs, container '$panel'"
    aged "$dir/$old" 999
    touch "$bin/dump-hangs"
    run "DB_CONTAINER=$panel"
    fails "writing the dump"
    check "no new backup" [ -z "$(backups "$dir")" ]

    begin "the check hangs, container '$panel'"
    aged "$dir/$old" 999
    touch "$bin/check-hangs"
    run "DB_CONTAINER=$panel"
    fails "checking the dump"
    check "no new backup" [ -z "$(backups "$dir")" ]
done

begin "the dump is damaged"
aged "$dir/$old" 999
touch "$bin/dump-cut"
run BACKUP_COPY_TO=me@example.com:copies
fails "checking the dump"
check "no new backup" [ -z "$(backups "$dir")" ]
check "copies nothing" not called scp

for broken in scp ssh; do
    begin "the copy fails in $broken"
    aged "$dir/$old" 999
    touch "$bin/$broken-fails"
    run BACKUP_COPY_TO=me@example.com:copies
    fails "copying"
    check "the backup on the server stays" [ "$(backups "$dir" | wc -l)" = 1 ]
    check "no finished copy" [ -z "$(backups "$remote")" ]
done

begin "the folder cannot be made"
echo "a file" >"$dir"
run
check "an exit code other than 0" [ "$status" != 0 ]
check "names the step" says err "preparing the folder"

begin "deleting old backups"
aged "$dir/$old" $((14 * 24 + 1))
aged "$dir/$recent" $((14 * 24 - 1))
# Names that the script did not make stay, however old they are.
others="$recent.partial other.dump penny-before-print.dump penny-.dump penny-20010103.dump penny-20010103-000000-a.dump
penny-20010103-00000.dump penny-20010103-0000000.dump penny-2001010x-000000.dump penny-20010103-000000.dump.gz
my-penny-20010103-000000.dump"
for other in $others; do aged "$dir/$other" 999; done
aged "$dir/folder/penny-20010104-000000.dump" 999
aged "$root/elsewhere.dump" 999
ln -s "$root/elsewhere.dump" "$dir/penny-20010105-000000.dump"
mkdir "$dir/penny-20010106-000000.dump"
touch -h -d "@1000000000" "$dir/penny-20010105-000000.dump" "$dir/penny-20010106-000000.dump"
run
check "exit code 0" [ "$status" = 0 ]
check "the old one goes" not exists "$dir/$old"
check "the new one stays" [ "$(backups "$dir" | wc -l)" = 1 ]
for kept in "$recent" $others folder/penny-20010104-000000.dump penny-20010105-000000.dump \
    penny-20010106-000000.dump ../../elsewhere.dump; do
    check "$kept stays" exists "$dir/$kept"
done

begin "the clock jumps during the backup"
cat >"$bin/sync" <<'STANDIN'
#!/bin/sh
touch -d @1000000000 "$1"
STANDIN
chmod +x "$bin/sync"
run
succeeds "$dir"

begin "other days"
aged "$dir/$old" 49
aged "$dir/$recent" 47
run BACKUP_KEEP_DAYS=2
succeeds "$dir"
check "the old one goes" not exists "$dir/$old"
check "the recent one stays" exists "$dir/$recent"

begin "days left empty"
aged "$dir/$old" $((14 * 24 + 1))
aged "$dir/$recent" $((14 * 24 - 1))
run BACKUP_KEEP_DAYS=
succeeds "$dir"
check "the old one goes" not exists "$dir/$old"
check "the recent one stays" exists "$dir/$recent"

for days in 0 00 -1 +1 08 1.5 "1 4" two 99999999999999999999; do
    begin "days set to '$days'"
    aged "$dir/$old" 999
    run "BACKUP_KEEP_DAYS=$days"
    refuses "reading the settings" BACKUP_KEEP_DAYS
done

for to in example.com me@example.com: :copies /mnt/disk:copies -oUser=me:copies "me@example.com:my copies" \
    "me@example.com:copies;true"; do
    begin "copy to '$to'"
    aged "$dir/$old" 999
    run "BACKUP_COPY_TO=$to"
    refuses "reading the settings" BACKUP_COPY_TO
done

for folder in "a folder" folder/ -folder - "$tmp/absolute folder/new"; do
    begin "backups in '$folder'"
    case $folder in /*) dir=$folder ;; *) dir=$root/$folder ;; esac
    aged "$dir/$old" 999
    run "BACKUP_DIR=$folder" BACKUP_COPY_TO=example.com:copies
    succeeds "$dir"
    check "the old one goes" not exists "$dir/$old"
    check "a copy is there" [ -n "$(backups "$remote")" ]
    check "nothing in the usual folder" not exists "$penny/backups"
done

begin "backups behind a symbolic link"
aged "$root/disk/$old" 999
ln -s "$root/disk" "$dir"
run
succeeds "$dir"
check "the old one goes" not exists "$dir/$old"

begin "stopped halfway"
aged "$dir/$old" 999
touch "$bin/dump-slow"
(cd "$root" && exec env -i PATH="$bin:/usr/bin:/bin" sh "$penny/scripts/backup.sh") >"$root/out" 2>"$root/err" &
sleep 1
check "a .partial file while it runs" [ -n "$(partials "$dir")" ]
check "only the owner can read it" rights "$(partials "$dir")" -rw-------
kill -TERM $!
wait $!
status=$?
fails "writing the dump"
check "no new backup" [ -z "$(backups "$dir")" ]

begin "another run in the same second"
printf '#!/bin/sh\necho 20260102-030405\n' >"$bin/date"
chmod +x "$bin/date"
mkdir "$dir"
echo "the other run" >"$dir/penny-20260102-030405.dump.partial"
run
check "an exit code other than 0" [ "$status" != 0 ]
check "leaves the other run's file alone" [ "$(cat "$dir/penny-20260102-030405.dump.partial")" = "the other run" ]

[ "$failed" = 0 ] || exit 1
echo "backup.sh: all $number cases passed"
