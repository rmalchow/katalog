#!/bin/sh
# The structural checks, exactly as CI runs them. Locally: development/dev check.
set -eu
cd "$(dirname -- "$0")/.."
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt: these files need formatting:"; echo "$unformatted"; exit 1
fi
go vet ./...
go vet -tags katalogdev ./...
# An official build must not contain the dev-key variable, even when the flag is passed
# (cli-self-update design.md Decisions 6 and 17).
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go build -o "$tmp/katalog" -ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.devKey=dev-00000000:AAAA" ./cmd/katalog
if go tool nm "$tmp/katalog" | grep -q 'internal/cli\.devKey'; then
	echo "official katalog build contains cli.devKey"; exit 1
fi
go mod tidy -diff
