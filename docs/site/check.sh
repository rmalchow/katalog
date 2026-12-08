#!/bin/sh
# What CI runs for the documentation site (job docs:check): install, then astro build, whose
# post-build step fails on a broken /docs/ link or an inline style or script (astro.config.mjs).
# Locally through development/dev ui-check.
set -eu
cd "$(dirname "$0")"
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
ASTRO_TELEMETRY_DISABLED=1 node_modules/.bin/astro build
