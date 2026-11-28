#!/bin/sh
# Build (and optionally push) the production images. One build definition: CI
# (.gitlab-ci.yml, job "images") calls this script, and so do you.
#
#   deployment/build.sh                 # build every image, tag :<TAG> + :latest
#   deployment/build.sh api web         # only these
#   PUSH=1 deployment/build.sh          # build + push (refused on a dirty tree)
#   DRY_RUN=1 deployment/build.sh       # print the tag and image refs, build nothing
#
# Knobs (env):
#   REGISTRY    image namespace       (default harbor.rand0m.me/public)
#   TAG         primary tag           (default: $CI_COMMIT_SHORT_SHA in CI, else the git
#                                      short sha; "-dirty-<UTC time>" appended when the
#                                      working tree has uncommitted or untracked changes)
#   PUSH        1 = docker push       (default 0)
#   LATEST      1 = also tag :latest  (default 1)
#   EXTRA_TAGS  further tags, space-separated (CI: the release tag, e.g. v1.2.0)
#   ALLOW_DIRTY_PUSH  1 = push even though the working tree is dirty (or git cannot
#                     tell). Without it PUSH=1 on a dirty tree stops before building:
#                     production runs CI-built images of committed source only.
#   DRY_RUN     1 = print what would be built and pushed, then exit
#
# Targets: api mcp git web ("all", the default, = every one).
#
# The Go binaries are compiled ONCE into deployment/out/ (static, CGO off) and the
# api/mcp/git images only COPY them in. The api image also carries the CLI build of
# this same commit (four platforms + SHA256SUMS) as its KATALOG_DOWNLOADS_DIR, so a
# deployment serves /install.sh with no extra volume. The web image builds both
# Angular apps in its own node stage and serves them with nginx.
# Compilation uses the local go toolchain when present, otherwise a golang
# container bind-mounting the source, so a machine with only docker works.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$repo_root"

REGISTRY=${REGISTRY:-harbor.rand0m.me/public}
PUSH=${PUSH:-0}
LATEST=${LATEST:-1}
EXTRA_TAGS=${EXTRA_TAGS:-}
DRY_RUN=${DRY_RUN:-0}

# dirty: "" when the tree matches HEAD, otherwise the porcelain status (or a note
# when git cannot tell, e.g. no git or not a checkout).
if changes=$(git status --porcelain 2>/dev/null); then
	dirty=$changes
else
	dirty="(git status failed: cannot tell whether the tree is clean)"
fi

if [ -z "${TAG:-}" ]; then
	TAG=${CI_COMMIT_SHORT_SHA:-$(git rev-parse --short HEAD 2>/dev/null || echo latest)}
	if [ -n "$dirty" ]; then
		TAG="$TAG-dirty-$(date -u +%Y%m%d%H%M)"
	fi
fi

if [ "$PUSH" = 1 ] && [ -n "$dirty" ]; then
	if [ "${ALLOW_DIRTY_PUSH:-0}" = 1 ]; then
		echo "WARNING: pushing $TAG from a dirty working tree (ALLOW_DIRTY_PUSH=1)." >&2
	else
		{
			echo "refusing to push from a dirty working tree:"
			echo "$dirty" | head -n 20
			echo "Commit (or stash) first and let CI publish, or set ALLOW_DIRTY_PUSH=1"
			echo "for a deliberate one-off. Production deploys CI-built images only."
		} >&2
		exit 1
	fi
fi

targets=${*:-all}
case " $targets " in
*" all "*) targets="api mcp git web" ;;
esac

needs_go=0
for t in $targets; do
	case $t in
	api | mcp | git) needs_go=1 ;;
	web) ;;
	*)
		echo "unknown target: $t" >&2
		exit 2
		;;
	esac
done

# Every tag each image gets: TAG first, then latest, then EXTRA_TAGS.
all_tags=$TAG
if [ "$LATEST" = 1 ]; then all_tags="$all_tags latest"; fi
for t in $EXTRA_TAGS; do all_tags="$all_tags $t"; done

if [ "$DRY_RUN" = 1 ]; then
	echo "dry run: TAG=$TAG push=$PUSH dirty=$([ -n "$dirty" ] && echo yes || echo no)"
	for t in $targets; do
		for tag in $all_tags; do echo "  $REGISTRY/katalog-$t:$tag"; done
	done
	exit 0
fi

out=deployment/out
if [ "$needs_go" = 1 ]; then
	rm -rf "$out/bin" "$out/downloads"
	mkdir -p "$out/bin" "$out/downloads/katalog/$TAG"
	# The server binaries for linux/amd64, then the CLI for the four platforms the
	# installer supports, stamped with TAG as its version.
	build_go='
		set -eu
		for c in api mcp git; do
			GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT/bin/$c" "./cmd/$c"
		done
		for os in linux darwin; do
			for arch in amd64 arm64; do
				GOOS=$os GOARCH=$arch go build -trimpath \
					-ldflags="-s -w -X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=$TAG" \
					-o "$OUT/downloads/katalog/$TAG/katalog-$os-$arch" ./cmd/katalog
			done
		done
	'
	if command -v go >/dev/null 2>&1; then
		echo "==> compiling Go binaries (local toolchain)"
		(cd backend && OUT="$repo_root/$out" TAG="$TAG" CGO_ENABLED=0 GOFLAGS=-buildvcs=false sh -c "$build_go")
	else
		echo "==> compiling Go binaries (golang container)"
		mkdir -p "$out/.gocache"
		docker run --rm --user "$(id -u):$(id -g)" \
			-v "$repo_root/backend:/backend" -v "$repo_root/$out:/out" -v "$repo_root/$out/.gocache:/cache" \
			-w /backend -e HOME=/tmp -e OUT=/out -e TAG="$TAG" -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false \
			-e GOCACHE=/cache/go-build -e GOMODCACHE=/cache/go-mod -e GOPATH=/cache/gopath \
			golang:1.26-alpine sh -c "$build_go"
	fi
	(cd "$out/downloads/katalog/$TAG" && sha256sum katalog-* >SHA256SUMS)
	echo "$TAG" >"$out/downloads/katalog/current"
fi

# build_image <name> <dockerfile> <context>
build_image() {
	img="$REGISTRY/katalog-$1"
	tags=""
	for t in $all_tags; do tags="$tags -t $img:$t"; done
	echo "==> $img:$TAG"
	# shellcheck disable=SC2086 # tags is an intentional word list
	docker build --pull -f "$2" $tags "$3"
	if [ "$PUSH" = 1 ]; then
		for t in $all_tags; do docker push "$img:$t"; done
	fi
}

for t in $targets; do
	case $t in
	# Context deployment/out: only the compiled binaries (and the CLI builds).
	api | mcp | git) build_image "$t" "deployment/$t.Dockerfile" "$out" ;;
	# Context the repository root, narrowed by web.Dockerfile.dockerignore.
	web) build_image web deployment/web.Dockerfile . ;;
	esac
done

echo "done: [$targets] @ $all_tags (push=$PUSH)"
