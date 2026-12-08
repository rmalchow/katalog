#!/bin/sh
# vm/apk-layer.sh TREE LAYER BRANCH PACKAGE...: a layer from Alpine packages (vm/Dockerfile).
#
# Installs PACKAGE... for aarch64 onto TREE (an unpacked copy of the base, so packages the
# base already has are not repeated) with apk --arch, no emulation, and copies the files
# they add (outside apk's own database and caches) to LAYER/root/; katalog-layers links
# them into / at boot. Fails on packages with install scripts (not run here). The files
# keep the packages' times; directories and links get 1970 (apk gives them the install
# time); relative links to base files become absolute. The caller writes LAYER/.katalog-layer and tars LAYER.
# APK_LAYER_ALLOW_SCRIPTS: packages whose install scripts the caller has replaced (names,
# space separated).
set -eu
tree=$1 layer=$2 branch=$3; shift 3
repo=https://dl-cdn.alpinelinux.org/alpine/$branch
files() { (cd "$tree" && find . ! -type d | LC_ALL=C sort); }
scripts() { tar -tzf "$tree/lib/apk/db/scripts.tar.gz" | LC_ALL=C sort; }
files >/tmp/apk-layer.before
scripts >/tmp/apk-layer.scripts
apk --root "$tree" --arch aarch64 --no-scripts --no-cache -X "$repo/main" -X "$repo/community" add "$@"
allowed() { for a in ${APK_LAYER_ALLOW_SCRIPTS:-}; do case $1 in "$a"-[0-9]*) return 0 ;; esac; done; return 1; }
bad=$(scripts | LC_ALL=C comm -13 /tmp/apk-layer.scripts - | while read -r s; do allowed "$s" || echo "$s"; done)
if [ -n "$bad" ]; then
	echo "$bad"
	echo "apk-layer: packages with install scripts, not handled here (above)" >&2
	exit 1
fi
files | LC_ALL=C comm -13 /tmp/apk-layer.before - |
	grep -v -e '^\./lib/apk/' -e '^\./etc/apk/' -e '^\./var/cache/' -e '^\./var/log/' >/tmp/apk-layer.new
mkdir -p "$layer/root"
(cd "$tree" && tar --numeric-owner --no-recursion -cf - -T /tmp/apk-layer.new) | tar -C "$layer/root" --numeric-owner -xpf -
# A relative link to a file the base has (musl-dev's /usr/lib/libc.so ->
# ../../lib/ld-musl-aarch64.so.1) would resolve inside /opt/katalog/NAME/root, where that
# file is not: such links become absolute (without libc.so, ld quietly links libc.a).
(cd "$layer/root" && find . -type l) | while read -r l; do
	t=$(readlink "$layer/root/$l")
	case $t in /*) continue ;; esac
	abs=$(realpath -m "/${l#./}/../$t")
	[ -e "$layer/root$abs" ] || [ -L "$layer/root$abs" ] || ln -sfn "$abs" "$layer/root/$l"
done
find "$layer" \( -type d -o -type l \) -exec touch -h -d "1970-01-01 00:00:00" {} +
echo "apk-layer: $(wc -l </tmp/apk-layer.new) files for $*"
