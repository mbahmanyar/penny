#!/bin/sh
# The load test: starts a Penny of its own with the size of a small server, fills it, sends visitors to it, stops and
# starts it under the same load, and removes it again. It exits with 0 only if every target is met. See README.md,
# "Load test". LOAD_SECONDS is the length of the measurement.
set -eu

cd "$(dirname "$0")/.."

# Git Bash would change the paths that Docker gets.
export MSYS_NO_PATHCONV=1

# The settings come from loadtest/test.env alone. A variable of this shell would win over the file.
unset API_RATE_LIMIT BASE_URL BRAND_ACCENT_COLOR BRAND_DIR BRAND_LOGO_PATH CLIENT_IP_HEADER COUNTRY_HEADER \
    NETWORK_RANGE POSTGRES_PASSWORD PROXY_PROVIDER PUBLISH_ADDR ROOT_REDIRECT_URL TIMEZONE TRUSTED_PROXIES

compose() {
    docker compose -p penny-load -f compose.yaml -f loadtest/compose.yaml --env-file loadtest/test.env "$@"
}

# Only what belongs to the project penny-load.
remove() {
    compose down -v --remove-orphans
}

clean_up() {
    status=$?
    trap - EXIT
    # Another Ctrl+C must not stop the removal halfway.
    trap '' INT TERM HUP
    if ! remove; then
        echo "load test: could not remove everything of penny-load, see above" >&2
        status=1
    fi
    exit "$status"
}
trap clean_up EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

# begin starts one step of the program in a container of its own and prints the container's ID. It runs detached, so
# that Ctrl+C ends this script, which then removes it.
begin() {
    compose run -d --no-deps load "$@"
}

# follow shows what a step says until it ends, removes its container and returns its exit code.
follow() {
    docker logs -f "$1" || return 1
    code=$(docker wait "$1") || return 1
    docker rm "$1" >/dev/null || return 1
    return "$code"
}

# What an earlier run left, if it was killed.
remove

compose up -d --wait --build app postgres

id=$(begin fill)
follow "$id"

measured=passed
id=$(begin measure)
follow "$id" || measured=failed

id=$(begin stop "$measured")
# Penny is stopped 10 seconds after the requests started, which the program says. Not earlier: see stopAfter there.
until docker logs "$id" 2>&1 | grep -q '^stop phase'; do
    [ "$(docker inspect -f '{{.State.Running}}' "$id")" = true ] || break
    sleep 1
done
sleep 10
compose stop app
compose start app
follow "$id"
