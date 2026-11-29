#!/bin/sh
# The test suite, exactly as CI runs it. Locally: development/dev test.
set -eu
cd "$(dirname -- "$0")/.."
go test -race -count=1 ./... "$@"
# The dev build (katalog-dev): its own key set and name (cli-self-update design.md Decisions 6, 21).
go test -race -count=1 -tags katalogdev ./internal/cli/... ./internal/release/... ./cmd/katalog-dist/...
