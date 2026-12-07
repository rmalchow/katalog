#!/bin/sh
# Entrypoint of the VM image server (dev service `vm`, production image `katalog-vm`):
# link the current build's index.json and the images of the current and the previous
# build into /srv/vm, then run nginx (vm/serve/nginx.conf).
#
#   SRC (default /vm-out): vm/build.sh's output directory, holding VERSION directories
#       and `latest` -> the current one. The previous build is the newest other
#       VERSION directory with an index.json.
#   WATCH=1: link again every 5 s, so a new `vm-build` is served without a restart (dev).
set -eu
src=${SRC:-/vm-out}
dst=/srv/vm

link() {
	cur=$(readlink "$src/latest" 2>/dev/null) || { echo "vm: no $src/latest (run development/dev vm-build)"; return 0; }
	[ -f "$src/$cur/index.json" ] || { echo "vm: $src/$cur has no index.json"; return 0; }
	[ "$cur" = "$(cat "$dst/.current" 2>/dev/null)" ] && return 0
	prev=
	for d in $(ls -1dt "$src"/*/ 2>/dev/null); do
		d=${d%/}; d=${d##*/}
		[ "$d" != "$cur" ] && [ -f "$src/$d/index.json" ] && [ ! -L "$src/$d" ] && { prev=$d; break; }
	done
	tmp=$dst/.new
	rm -rf "$tmp"; mkdir -p "$tmp"
	for v in $prev $cur; do
		for f in "$src/$v"/katalog-*.erofs; do [ -e "$f" ] && ln -sf "$f" "$tmp/${f##*/}"; done
	done
	ln -sf "$src/$cur/index.json" "$tmp/index.json"
	# Replace the links one by one: each stays valid until it is replaced.
	for f in "$tmp"/* ; do mv -f "$f" "$dst/"; done
	keep=" "
	for v in $prev $cur; do
		for f in "$src/$v"/katalog-*.erofs; do keep="$keep${f##*/} "; done
	done
	for f in "$dst"/katalog-*.erofs; do
		case $keep in *" ${f##*/} "*) ;; *) rm -f "$f" ;; esac
	done
	rmdir "$tmp"
	echo "$cur" >"$dst/.current"
	echo "vm: serving $cur${prev:+ (and $prev's images)}"
}

mkdir -p "$dst"
link
if [ "${WATCH:-0}" = 1 ]; then
	(while sleep 5; do link; done) &
fi
exec nginx -g 'daemon off;'
