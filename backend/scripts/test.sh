#!/bin/sh
# The test suite, exactly as CI runs it. Locally: development/dev test.
set -eu
cd "$(dirname -- "$0")/.."

# The dev build (katalog-dev): its own key set and name (cli-self-update design.md Decisions 6, 21).
# The tag selects files only in internal/cli (keys_dev.go instead of keys_live.go: trusted keys,
# progName, buildKind, which reach usage texts, the config directory, the git helper and the update
# checks), so that package runs again under it, in full; packages that do not import it build the
# same either way. It runs alongside the main run: the CLI tests mostly wait on git and test servers.
dev_log=$(mktemp)
trap 'rm -f "$dev_log"' EXIT
go test -race -count=1 -tags katalogdev ./internal/cli/... >"$dev_log" 2>&1 &
dev_pid=$!

status=0
go test -race -count=1 ./... "$@" || status=$?
dev_status=0
wait "$dev_pid" || dev_status=$?
echo "--- go test -tags katalogdev ./internal/cli/... (katalog-dev):"
cat "$dev_log"
[ "$dev_status" = 0 ] || status=$dev_status
exit "$status"
