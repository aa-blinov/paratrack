#!/bin/sh
# Run the Go tests against a throwaway Postgres in docker (port 15432).
# Extra args go to `go test`, e.g. scripts/test.sh -run TestPreferences ./internal/web
set -eu
cd "$(dirname "$0")/.."
go_bin=${GO:-go}
NAME=pt-pgtest
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -e POSTGRES_USER=t -e POSTGRES_PASSWORD=t -e POSTGRES_DB=t \
	-p 127.0.0.1:15432:5432 postgres:17-alpine >/dev/null
trap 'docker rm -f "$NAME" >/dev/null' EXIT
until docker exec "$NAME" pg_isready -U t -h 127.0.0.1 >/dev/null 2>&1; do sleep 0.5; done
if [ $# -eq 0 ]; then
	set -- $(GO="$go_bin" scripts/go-packages.sh)
fi
# CI runs the same tests under -race. Without it here a data race passes on the
# developer's machine and fails there, which is how the cli status test got
# through. RACE=0 skips it when the faster loop matters more than the parity.
race=-race
if [ "${RACE:-1}" = 0 ]; then
	race=
fi
PARATRACK_TEST_PG='postgres://t:t@127.0.0.1:15432/t?sslmode=disable' "$go_bin" test $race -timeout 40m "$@"
