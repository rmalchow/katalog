#!/bin/sh
# The test suite, exactly as CI runs it. Locally: development/dev test.
set -eu
cd "$(dirname -- "$0")/.."
exec go test -race -count=1 ./... "$@"
