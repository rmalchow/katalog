#!/bin/sh
# The structural checks, exactly as CI runs them. Locally: development/dev check.
set -eu
cd "$(dirname -- "$0")/.."
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt: these files need formatting:"; echo "$unformatted"; exit 1
fi
go vet ./...
go mod tidy -diff
