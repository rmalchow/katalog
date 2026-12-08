#!/bin/sh
# vm/pack.sh IN OUT: the erofs images from the root tarballs IN/{base,go,node,python,java,rust,sql,kotlin}.tar
# (stage "pack" of vm/Dockerfile; needs mkfs.erofs with zstd). Writes to OUT:
#   katalog-NAME-VERSION.erofs   one per tarball (base: label kwroot; a layer: kl-NAME)
#   index.json                   what the page needs to attach them (see vm/README.md)
# Environment: VERSION, SOURCE_DATE_EPOCH, UNKERNEL_VERSION; PROVIDES (default
# vm/provides next to this script): what each image provides, by kata language/tool names.
set -eu
in=$1 out=$2
: "${VERSION:?}" "${UNKERNEL_VERSION:?}"
epoch=${SOURCE_DATE_EPOCH:-0}
provides=${PROVIDES:-$(dirname "$0")/provides}
[ -f "$provides" ] || { echo "pack: no $provides" >&2; exit 1; }
mkdir -p "$out"

# le N BYTES: N as BYTES little-endian bytes.
le() {
	n=$1 i=0
	while [ $i -lt "$2" ]; do
		printf "\\$(printf %03o $((n & 255)))"
		n=$((n >> 8)) i=$((i + 1))
	done
}
# field TEXT LEN: TEXT NUL-padded to LEN bytes.
field() { printf %s "$1" | head -c "$2"; head -c $(($2 - ${#1})) /dev/zero; }
# provides NAME: NAME's names in $provides as a JSON array.
provides_of() {
	awk -v n="$1" '!/^#/ && $1 == n { k = split($2, a, ","); printf "["; for (i = 1; i <= k; i++) printf "%s\"%s\"", (i > 1 ? "," : ""), a[i]; printf "]" }' "$provides"
}
# requires NAME: ',"requires":[...]' when NAME's line has requires=LAYER,... (else nothing).
requires_of() {
	awk -v n="$1" '!/^#/ && $1 == n { for (f = 3; f <= NF; f++) if ($f ~ /^requires=/) {
		k = split(substr($f, 10), a, ","); printf ",\"requires\":["; for (i = 1; i <= k; i++) printf "%s\"%s\"", (i > 1 ? "," : ""), a[i]; printf "]" } }' "$provides"
}

# header FILE DISTRO IMAGE: unkernel's distro header in the first 128 bytes
# (KWDISTRO, version 1, length 128, image size, prefetch 0 = no hint, distro
# name, image id); erofs keeps its superblock at 1024, so bytes 0-1023 are free.
header() {
	size=$(stat -c %s "$1")
	{ printf KWDISTRO; le 1 4; le 128 4; le "$size" 8; le 0 8; field "$2" 32; field "$3" 64; } >"$1.hdr"
	[ "$(stat -c %s "$1.hdr")" = 128 ] || { echo "pack: bad header for $1" >&2; exit 1; }
	dd if="$1.hdr" of="$1" bs=128 count=1 conv=notrunc status=none
	rm "$1.hdr"
}

entries=
for name in base go node python java rust sql kotlin; do
	[ -f "$in/$name.tar" ] || continue
	f=katalog-$name-$VERSION.erofs
	if [ $name = base ]; then label=kwroot; else label=kl-$name; fi
	# A fixed UUID per name and version: rebuilding the same inputs gives the same bytes.
	u=$(printf '%s' "katalog-$name-$VERSION" | sha256sum | cut -c1-32)
	uuid=$(echo "$u" | sed 's/^\(.\{8\}\)\(.\{4\}\)\(.\{4\}\)\(.\{4\}\)\(.\{12\}\)$/\1-\2-\3-\4-\5/')
	# zstd, 64 KiB physical clusters: about the ratio of larger clusters at a
	# fraction of the bytes a random read over HTTP has to fetch and inflate.
	# --mkfs-time keeps each file's own time (the go layer's caches rely on
	# future times; everything else is the tarball's).
	mkfs.erofs --quiet --tar=f -L "$label" -T "$epoch" --mkfs-time -U "$uuid" \
		-zzstd -C65536 -Ededupe "$out/$f" "$in/$name.tar"
	header "$out/$f" "katalog-$name" "katalog-$name-$VERSION"
	size=$(stat -c %s "$out/$f")
	sha=$(sha256sum "$out/$f" | cut -d' ' -f1)
	unpacked=$(tar -tvf "$in/$name.tar" | awk '{s += $3} END {print s}')
	echo "$f  $size bytes  (unpacked $unpacked)  sha256 $sha"
	if [ $name = base ]; then role=distro; else role=layer; fi
	grep -q "^$name[[:space:]]" "$provides" || { echo "pack: $name is not in $provides" >&2; exit 1; }
	e=$(printf '{"name":"%s","role":"%s","label":"%s","file":"%s","size":%s,"unpacked":%s,"sha256":"%s","provides":%s%s}' \
		"$name" "$role" "$label" "$f" "$size" "$unpacked" "$sha" "$(provides_of $name)" "$(requires_of $name)")
	entries="$entries${entries:+,
    }$e"
done
cat >"$out/index.json" <<EOF
{
  "format": 1,
  "version": "$VERSION",
  "unkernel": "$UNKERNEL_VERSION",
  "images": [
    $entries
  ]
}
EOF
