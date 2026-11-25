#!/bin/sh
# What CI will run for the frontend. Run through development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/ng build www
node_modules/.bin/ng build admin
node_modules/.bin/ng test www --watch=false
node_modules/.bin/ng test admin --watch=false
