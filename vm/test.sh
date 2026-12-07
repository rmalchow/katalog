#!/bin/sh
# Check the built VM images (vm/out/latest, or vm/out/VERSION) against the
# workbench-images spec: the unkernel pin, the index, and the guest contract,
# by booting them twice with unkernel's CLI (the pinned npm version, in a
# node container) on one fresh data disk. No network in the guest.
#
#   vm/test.sh [VERSION]
#
# Prints per-command timings; exits non-zero on any failure.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
. vm/pins.sh
failed=0
fail() { echo "FAIL: $*"; failed=1; }

# 1. One unkernel pin (workbench-images design.md Decision 6). Until the page's
# package depends on unkernel, vm/pins.sh UNKERNEL_VERSION is the only pin.
front=$(sed -n 's/^[[:space:]]*"unkernel":[[:space:]]*"[~^]\{0,1\}\([^"]*\)".*/\1/p' frontend/package.json 2>/dev/null | head -n 1)
if [ -z "$front" ]; then
	echo "note: frontend/package.json has no unkernel dependency yet; the pin is vm/pins.sh ($UNKERNEL_VERSION)"
elif [ "$front" != "$UNKERNEL_VERSION" ]; then
	echo "FAIL: unkernel pins differ: vm/pins.sh $UNKERNEL_VERSION, frontend/package.json $front" >&2
	exit 1
fi

# 2. The index against the files.
dir=vm/out/${1:-latest}
[ -f "$dir/index.json" ] || { echo "vm/test.sh: no images in $dir (run vm/build.sh)" >&2; exit 1; }
dir=$(cd "$dir" && pwd -P)
grep -q "\"unkernel\": \"$UNKERNEL_VERSION\"" "$dir/index.json" || fail "index.json names another unkernel than vm/pins.sh"
[ "$(grep -c '"role":"distro"' "$dir/index.json")" = 1 ] || fail "index.json does not list exactly one distro"
grep '"file":' "$dir/index.json" | while IFS= read -r e; do
	f=$(echo "$e" | sed 's/.*"file":"\([^"]*\)".*/\1/')
	size=$(echo "$e" | sed 's/.*"size":\([0-9]*\).*/\1/')
	sha=$(echo "$e" | sed 's/.*"sha256":"\([0-9a-f]*\)".*/\1/')
	[ -f "$dir/$f" ] || { echo "FAIL: $f missing"; continue; }
	[ "$(stat -c %s "$dir/$f")" = "$size" ] || echo "FAIL: $f: size differs from index.json"
	[ "$(sha256sum "$dir/$f" | cut -d' ' -f1)" = "$sha" ] || echo "FAIL: $f: sha256 differs from index.json"
	echo "index: $f $size bytes ok"
done | tee /dev/stderr | grep -q '^FAIL' && failed=1

# 3. The guest contract: two boots on one new data disk.
img() { (cd "$dir" && ls katalog-$1-*.erofs); }
work=$(mktemp -d)
# The guest's files are written by the container's root: hand them back first.
trap 'docker run --rm -v "$work:/s" alpine:3.24 chown -R "$(id -u):$(id -g)" /s; rm -rf "$work"' EXIT
mkdir -p "$work/t" "$work/work"
cp vm/test-guest.sh "$work/t/"
cp -r examples/katas/go-worker-pool "$work/work/kata"
for phase in first second; do
	echo "=== $phase boot"
	s=$(date +%s.%N)
	docker run --rm -v "$dir:/img:ro" -v "$work:/s" -v katalog-vm-test-npm:/root/.npm \
		node:26-alpine npx -y "unkernel@$UNKERNEL_VERSION" \
		--distro "/img/$(img base)" --disk "/img/$(img go):ro" --disk "/img/$(img node):ro" \
		--data /s/data.img --mount /s/t:/t:ro --mount /s/work:/work \
		--no-net --mem 2048 --size 120x40 --timeout 600 \
		--input "{2}sh /t/test-guest.sh $phase 2>&1; sudo poweroff\n" 2>&1 |
		tr -d '\r' | grep -v '^\[ *[0-9]' >"$work/$phase.log" || true
	cat "$work/$phase.log"
	echo "host: $(awk -v a="$s" -v b="$(date +%s.%N)" 'BEGIN { printf "%.1f", b - a }') s from docker run to poweroff"
	grep -q '^FAIL' "$work/$phase.log" && failed=1
	grep -q '^== done' "$work/$phase.log" || fail "$phase boot did not finish the guest script"
done
[ $failed = 0 ] && echo "vm/test.sh: ok" || { echo "vm/test.sh: FAILED"; exit 1; }
