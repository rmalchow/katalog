#!/bin/sh
# Check the built VM images (vm/out/latest, or vm/out/VERSION) against the
# workbench-images spec: the unkernel pin, the index, and the guest contract,
# by booting them twice with unkernel's CLI (the pinned npm version, in a
# node container) on one fresh data disk. No network in the guest.
#
#   vm/test.sh [VERSION | DIR]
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
case ${1:-latest} in */*) dir=$1 ;; *) dir=vm/out/${1:-latest} ;; esac
[ -f "$dir/index.json" ] || { echo "vm/test.sh: no images in $dir (run vm/build.sh)" >&2; exit 1; }
dir=$(cd "$dir" && pwd -P)
grep -q "\"unkernel\": \"$UNKERNEL_VERSION\"" "$dir/index.json" || fail "index.json names another unkernel than vm/pins.sh"
[ "$(grep -c '"role":"distro"' "$dir/index.json")" = 1 ] || fail "index.json does not list exactly one distro"
checks=$(grep '"file":' "$dir/index.json" | while IFS= read -r e; do
	f=$(echo "$e" | sed 's/.*"file":"\([^"]*\)".*/\1/')
	size=$(echo "$e" | sed 's/.*"size":\([0-9]*\).*/\1/')
	sha=$(echo "$e" | sed 's/.*"sha256":"\([0-9a-f]*\)".*/\1/')
	[ -f "$dir/$f" ] || { echo "FAIL: $f missing"; continue; }
	[ "$(stat -c %s "$dir/$f")" = "$size" ] || echo "FAIL: $f: size differs from index.json"
	[ "$(sha256sum "$dir/$f" | cut -d' ' -f1)" = "$sha" ] || echo "FAIL: $f: sha256 differs from index.json"
	echo "index: $f $size bytes"
done)
echo "$checks"
case $checks in *FAIL*) failed=1 ;; esac

# 3. The guest contract: two boots on one new data disk, in one node container. Files go
# in and out with docker cp, not bind mounts, so this works against a remote or the
# host's docker daemon too (CI mounts the host's socket; its paths are not ours).
img() { (cd "$dir" && ls katalog-$1-*.erofs); }
work=$(mktemp -d)
cid=
trap 'rm -rf "$work"; [ -z "$cid" ] || docker rm -f "$cid" >/dev/null' EXIT
mkdir -p "$work/t" "$work/work"
cp vm/test-guest.sh "$work/t/"
cp -r examples/katas/go-worker-pool "$work/work/kata"
cp -r vm/layers/python/warm "$work/work/py"
cp -r vm/layers/java/warm/pinned "$work/work/java"
cp -r vm/layers/rust/sample "$work/work/rust"
cp -r vm/layers/sql/sample "$work/work/sql"
cp -r vm/layers/kotlin/sample "$work/work/kotlin"
cat >"$work/run.sh" <<RUN
#!/bin/sh
up() { cut -d' ' -f1 /proc/uptime; }
for phase in first second; do
	echo "=== \$phase boot"
	s=\$(up)
	npx -y "unkernel@$UNKERNEL_VERSION" \\
		--distro "/img/$(img base)" --disk "/img/$(img go):ro" --disk "/img/$(img node):ro" \\
		--disk "/img/$(img python):ro" --disk "/img/$(img java):ro" \\
		--disk "/img/$(img rust):ro" --disk "/img/$(img sql):ro" --disk "/img/$(img kotlin):ro" \\
		--data /s/data.img --mount /s/t:/t:ro --mount /s/work:/work \\
		--no-net --mem 2048 --size 120x40 --timeout ${VM_TEST_TIMEOUT:-600} \\
		--input "{2}sh /t/test-guest.sh \$phase 2>&1; sudo poweroff\\n" 2>&1 | tr -d '\\r' | grep -v '^\\[ *[0-9]'
	echo "host: \$(awk -v a="\$s" -v b="\$(up)" 'BEGIN { printf "%.1f", b - a }') s from unkernel start to poweroff"
done
RUN
cid=$(docker create -v katalog-vm-test-npm:/root/.npm node:26-alpine sh /s/run.sh)
docker cp "$dir/." "$cid:/img"
docker cp "$work/." "$cid:/s"
docker start -a "$cid" >"$work/log" 2>&1 || true
cat "$work/log"
# VM_SOFT_TIMING=1 (CI, whose shared runners are several times slower than a desktop): the
# time limits only warn; every functional check still fails the run.
if [ "${VM_SOFT_TIMING:-0}" = 1 ]; then
	grep '^FAIL: .* took .* or more' "$work/log" | sed 's/^FAIL/WARNING (VM_SOFT_TIMING)/'
	grep '^FAIL' "$work/log" | grep -qv ' took .* or more' && failed=1
else
	grep -q '^FAIL' "$work/log" && failed=1
fi
[ "$(grep -c '^== done' "$work/log")" = 2 ] || fail "a boot did not finish the guest script"
[ $failed = 0 ] && echo "vm/test.sh: ok" || { echo "vm/test.sh: FAILED"; exit 1; }
