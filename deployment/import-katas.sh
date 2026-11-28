#!/bin/sh
# Copy katas from the local development stack to an instance through the product's
# own paths: create the kata with the api, push `main`, then push each version tag
# (v*) in ascending order. Every tag push goes through the instance's publish rule
# (manifest validation), and the publish sync creates the version rows, the search
# text and flips the kata from draft to published. No database is copied.
#
#   deployment/import-katas.sh <list-file>              # dry run: prints the plan
#   APPLY=1 deployment/import-katas.sh <list-file>      # does it
#
# <list-file>: one "<source owner>/<name>" per line (`katalog/<name>` for platform
# katas); blank lines and #-comments are ignored. A kata without version tags is
# pushed as a draft (main only).
#
# Re-runnable: an existing kata is not created again, `main` is pushed without
# force (a diverged target stops that kata with git's message), and only tags the
# target lacks are pushed. A published version is immutable on the target, so a
# tag that moved locally is reported by the rejection, not overwritten.
#
# Env:
#   TARGET               instance URL               (default https://www.ktlg.dev)
#   TARGET_OWNER         owner on the target: `katalog` (platform; the token's user
#                        must be an admin) or the token user's own handle
#                                                   (default katalog)
#   KATALOG_IMPORT_PAT   personal access token on the target with scopes
#                        `katalog git:write`; never printed, handed to git through
#                        a credential helper reading this variable
#   SRC_PSQL             command running psql on the dev database
#                        (default: docker exec -i katalog-postgres-1 psql -U katalog -d katalog)
#   SRC_GIT_ROOT         the dev git server's repositories (default development/data/git)
#   APPLY                1 = change the target; anything else = dry run (default)
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
list=${1:?usage: import-katas.sh <list-file>}
TARGET=${TARGET:-https://www.ktlg.dev}
TARGET=${TARGET%/}
TARGET_OWNER=${TARGET_OWNER:-katalog}
SRC_PSQL=${SRC_PSQL:-docker exec -i katalog-postgres-1 psql -U katalog -d katalog}
SRC_GIT_ROOT=${SRC_GIT_ROOT:-$repo_root/development/data/git}
APPLY=${APPLY:-0}

if [ "$APPLY" = 1 ] && [ -z "${KATALOG_IMPORT_PAT:-}" ]; then
	echo "KATALOG_IMPORT_PAT is required with APPLY=1" >&2
	exit 2
fi
export KATALOG_IMPORT_PAT=${KATALOG_IMPORT_PAT:-}

name_re='^[a-z0-9]+(-[a-z0-9]+)*$'

# api <method> <path> [json] -> prints the HTTP status; body in $tmp/body
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
api() {
	# The header comes from a file so the token is not in curl's argv.
	printf 'Authorization: Bearer %s\n' "$KATALOG_IMPORT_PAT" >"$tmp/auth"
	if [ -n "${3:-}" ]; then
		curl -sS -o "$tmp/body" -w '%{http_code}' -X "$1" -H @"$tmp/auth" \
			-H 'Content-Type: application/json' --data "$3" "$TARGET$2"
	else
		curl -sS -o "$tmp/body" -w '%{http_code}' -X "$1" -H @"$tmp/auth" "$TARGET$2"
	fi
	rm -f "$tmp/auth"
}

# The loop runs in a pipeline subshell: failures are counted in a file.
fail() { echo x >>"$tmp/failed"; }

tgit() {
	git -c credential.helper= \
		-c 'credential.helper=!f() { echo username=import; echo "password=$KATALOG_IMPORT_PAT"; }; f' "$@" </dev/null
}

grep -v '^[[:space:]]*\(#\|$\)' "$list" | while IFS=/ read -r src_owner name; do
	name=$(echo "$name" | tr -d '[:space:]')
	if ! echo "$name" | grep -Eq "$name_re" || ! echo "$src_owner" | grep -Eq "$name_re"; then
		fail; echo "!! skip malformed line: $src_owner/$name"
		continue
	fi
	if [ "$src_owner" = katalog ]; then
		owner_sql="r.owner_id is null"
	else
		owner_sql="u.handle = '$src_owner'"
	fi
	id=$($SRC_PSQL -At -c "select r.id from repositories r left join users u on u.id = r.owner_id where r.kind = 'kata' and r.name = '$name' and $owner_sql" </dev/null | head -1)
	bare="$SRC_GIT_ROOT/$id.git"
	if [ -z "$id" ] || [ ! -d "$bare" ]; then
		fail; echo "!! $src_owner/$name: not found in the dev database or git root"
		continue
	fi
	tags=$(git --git-dir="$bare" tag -l 'v[0-9]*' | sort -V)
	echo "== $src_owner/$name -> $TARGET_OWNER/$name  tags: $(echo $tags)"
	url="$TARGET/git/$TARGET_OWNER/$name.git"

	if [ "$APPLY" != 1 ]; then
		continue
	fi

	st=$(api GET "/api/v1/katas/$TARGET_OWNER/$name")
	case $st in
	200) echo "   exists" ;;
	404)
		st=$(api POST /api/v1/katas "{\"name\":\"$name\",\"owner\":\"$TARGET_OWNER\"}")
		if [ "$st" != 201 ]; then
			fail; echo "!! create failed ($st): $(cat "$tmp/body")"
			continue
		fi
		echo "   created"
		;;
	*)
		fail; echo "!! lookup failed ($st): $(cat "$tmp/body")"
		continue
		;;
	esac

	if ! tgit --git-dir="$bare" push --quiet "$url" refs/heads/main:refs/heads/main; then
		fail; echo "!! push main failed"
		continue
	fi
	remote_tags=$(tgit ls-remote --tags "$url" 'v*' | awk '{print $2}' | sed 's|^refs/tags/||; /\^{}$/d')
	for t in $tags; do
		if echo "$remote_tags" | grep -qx "$t"; then
			continue
		fi
		if tgit --git-dir="$bare" push --quiet "$url" "refs/tags/$t:refs/tags/$t"; then
			echo "   published $t"
		else
			fail; echo "!! tag $t rejected"
		fi
	done
done

[ "$APPLY" = 1 ] || echo "(dry run: nothing changed; APPLY=1 to import)"
if [ -s "$tmp/failed" ]; then
	echo "$(wc -l <"$tmp/failed") problem(s); fix and re-run (existing katas and tags are skipped)" >&2
	exit 1
fi
