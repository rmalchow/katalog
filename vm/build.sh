#!/bin/sh
# Build the workbench VM images (erofs disks for unkernel) into vm/out/VERSION/.
# Layout, contents and the page's interface: vm/README.md.
#
#   vm/build.sh                 build base, go and node; print sizes
#   WARM=0 vm/build.sh          without the go layer's pre-warmed caches (no QEMU needed)
#   VERSION=x vm/build.sh       another version string (default: UTC date + git short sha)
#   NO_CACHE=1 OUT=dir vm/build.sh   rebuild every stage into dir (to check that the
#                               same inputs give the same bytes: compare index.json)
#
# Needs docker with BuildKit. Every stage runs natively except go-warm, which
# runs linux/arm64 binaries: the host needs QEMU user emulation registered with
# binfmt_misc (Fedora: qemu-user-static; elsewhere once, as root:
# docker run --privileged --rm tonistiigi/binfmt --install arm64).
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
. vm/pins.sh

if [ -z "${VERSION:-}" ]; then
	VERSION="$(date -u +%Y%m%d)-$(git rev-parse --short HEAD)"
	[ -z "$(git status --porcelain -- vm backend examples)" ] || VERSION="$VERSION-dirty"
fi
out=${OUT:-vm/out/$VERSION}
nocache=
[ "${NO_CACHE:-0}" = 1 ] && nocache=--no-cache
WARM=${WARM:-1}

if [ "$WARM" = 1 ] && ! docker run --rm --platform linux/arm64 alpine:3.24 true >/dev/null 2>&1; then
	echo "vm/build.sh: cannot run linux/arm64 containers (no QEMU binfmt); install it or set WARM=0" >&2
	exit 1
fi

set --
for v in UNKERNEL_VERSION UNKERNEL_ALPINE_SHA256 ALPINE_BRANCH CLAUDE_VERSION CLAUDE_SHA256 \
	GO_VERSION GO_SHA256 GOPLS_VERSION NODE_VERSION NODE_SHA256 JDK_VERSION JDK_SHA256 \
	MAVEN_VERSION MAVEN_SHA512 KOTLIN_VERSION KOTLIN_SHA256; do
	eval "set -- \"\$@\" --build-arg $v=\$$v"
done
DOCKER_BUILDKIT=1 docker build -f vm/Dockerfile --target out --output "type=local,dest=$out" \
	--build-arg VERSION="$VERSION" --build-arg WARM="$WARM" $nocache "$@" .
[ -n "${OUT:-}" ] || ln -sfn "$VERSION" vm/out/latest
echo
cat "$out/index.json"
echo "built $out; check it with vm/test.sh"
