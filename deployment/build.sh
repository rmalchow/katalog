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
# Targets: api mcp git relay web vm ("all", the default, = every one).
#
# vm is not a target of deployment/Dockerfile: vm/build.sh builds the workbench VM images
# (version TAG) into deployment/out/vm/, vm/test.sh checks them, and vm/serve/Dockerfile
# packs them with nginx into katalog-vm, together with the images of the build in the
# previous katalog-vm:latest (pulled when there is one), so tabs still reading those keep
# working after a deploy. The go layer's cache is warmed under QEMU (aarch64): without
# QEMU binfmt on the docker host the build stops, unless
#   ALLOW_COLD=1    build a cold go layer (the learner's first go vet compiles the
#                   standard library) instead of failing
#   VM_BINFMT=1     register QEMU binfmt on the docker host first (a privileged
#                   tonistiigi/binfmt run; CI sets it)
#   VM_TEST=0       skip vm/test.sh
#   VM_TEST_TIMEOUT seconds per test boot (default 600); VM_SOFT_TIMING=1 makes vm/test.sh's
#                   time limits warnings (CI: slow shared runners)
#
# Every image is a target of deployment/Dockerfile (context: the repository root);
# the compiling happens in its build stages, so the only tools needed here are git
# (for the clean-tree check) and docker with BuildKit. The api, mcp, git and relay targets
# share one Go build stage, so BuildKit compiles once. The api image carries the CLI
# build of this same commit (four platforms + SHA256SUMS), stamped with TAG, as its
# KATALOG_DOWNLOADS_DIR, so a deployment serves /install.sh with no extra volume.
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
*" all "*) targets="api mcp git relay web vm" ;;
esac

for t in $targets; do
	case $t in
	api | mcp | git | relay | web | vm) ;;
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

# build_vm IMAGE TAGFLAGS...: the katalog-vm image (see Targets above).
build_vm() {
	vimg=$1; shift
	stage=deployment/out/vm
	rm -rf "$stage"
	mkdir -p "$stage/vm-out"
	warm=1
	if ! docker run --rm --platform linux/arm64 alpine:3.24 true >/dev/null 2>&1; then
		if [ "${VM_BINFMT:-0}" = 1 ]; then
			docker run --privileged --rm tonistiigi/binfmt --install arm64
		elif [ "${ALLOW_COLD:-0}" = 1 ]; then
			echo "WARNING: no QEMU binfmt for arm64: building a cold go layer (ALLOW_COLD=1)" >&2
			warm=0
		else
			echo "no QEMU binfmt for arm64 on the docker host: the go layer's cache cannot be warmed." >&2
			echo "Set VM_BINFMT=1 (registers it), or ALLOW_COLD=1 (publishes a cold go layer)." >&2
			exit 1
		fi
	fi
	VERSION=$TAG OUT="$stage/vm-out/$TAG" WARM=$warm vm/build.sh
	ln -s "$TAG" "$stage/vm-out/latest"
	[ "${VM_TEST:-1}" = 0 ] || vm/test.sh "$stage/vm-out/$TAG"
	# The previous build: the current one of the last katalog-vm:latest, if any.
	if docker pull -q "$vimg:latest" >/dev/null 2>&1 || docker image inspect "$vimg:latest" >/dev/null 2>&1; then
		cid=$(docker create "$vimg:latest")
		mkdir -p "$stage/prev"
		docker cp "$cid:/vm-out/." "$stage/prev/" || true
		docker rm "$cid" >/dev/null
		p=$(readlink "$stage/prev/latest" 2>/dev/null || true)
		if [ -n "$p" ] && [ "$p" != "$TAG" ] && [ -f "$stage/prev/$p/index.json" ]; then
			mv "$stage/prev/$p" "$stage/vm-out/$p"
			echo "katalog-vm: also serving the previous build $p"
		fi
		rm -rf "$stage/prev"
	fi
	cp vm/serve/Dockerfile vm/serve/serve.sh vm/serve/nginx.conf "$stage/"
	# BuildKit exports private (0700) directories; nginx runs as uid 101.
	chmod -R a+rX "$stage"
	DOCKER_BUILDKIT=1 docker build --pull "$@" "$stage"
}

for t in $targets; do
	img="$REGISTRY/katalog-$t"
	tags=""
	for tag in $all_tags; do tags="$tags -t $img:$tag"; done
	echo "==> $img:$TAG"
	if [ "$t" = vm ]; then
		# shellcheck disable=SC2086
		build_vm "$img" $tags
	else
		# shellcheck disable=SC2086 # tags is an intentional word list
		DOCKER_BUILDKIT=1 docker build --pull -f deployment/Dockerfile --target "$t" \
			--build-arg VERSION="$TAG" $tags .
	fi
	if [ "$PUSH" = 1 ]; then
		for tag in $all_tags; do docker push "$img:$tag"; done
	fi
done

echo "done: [$targets] @ $all_tags (push=$PUSH)"
