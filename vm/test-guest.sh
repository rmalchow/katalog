#!/bin/sh
# Runs inside the VM, as the console's user (vm/test.sh mounts this directory
# at /t and a scratch directory at /work with copies of the example kata (kata),
# the python layer's sample project (py) and the java layer's (java)).
#
#   sh /t/test-guest.sh first|second
#
# Prints "T <seconds> <rc> :: <command>" per timed command and "FAIL: ..." per
# broken contract item (workbench-images spec, Guest contract); vm/test.sh
# fails the run on any FAIL or a missing "== done".
phase=$1
up() { cut -d' ' -f1 /proc/uptime; }
fail() { echo "FAIL: $*"; }
t() {
	s=$(up); "$@" >/tmp/t.out 2>&1; rc=$?
	echo "T $(awk -v a="$s" -v b="$(up)" 'BEGIN { printf "%.2f", b - a }') $rc :: $*"
	head -n 2 /tmp/t.out | sed 's/^/    /'
	return $rc
}
must() { t "$@" || fail "$* exited $?"; }

echo "== $phase boot: shell at $(up) s uptime"
katalog-diagnostics

echo "== account"
[ "$(id -u)" = 1000 ] && [ "$(id -un)" = user ] || fail "not user/1000: $(id)"
[ "$HOME" = /home/user ] || fail "HOME=$HOME"
sudo -n true || fail "sudo -n true"

echo "== layers"
for l in go node python java rust sql kotlin; do
	grep -q "^name=$l$" /opt/katalog/$l/.katalog-layer 2>/dev/null || fail "layer $l not mounted"
done

echo "== tools"
must git --version
must curl --version
must bash --version
command -v vi >/dev/null || fail "no vi"
must nano --version
must katalog version
must claude --version
must claude --version
must go version
must gofmt -l /work/kata
must gopls version
must node --version
must npm --version
must python3 --version
must python --version
must pip --version
must java -version
must javac -version
must mvn -v
for p in xdg-open; do command -v $p >/dev/null && [ "$(command -v $p)" != /run/kw/bin/$p ] && fail "$p is in the image"; done

# Build output is ignored in every repository, even without a .gitignore (UAT round 2, finding 5).
( d=$(mktemp -d) && cd "$d" && git init -q && for f in target/x __pycache__/m.pyc .venv/x node_modules/x .pytest_cache/x; do
	git check-ignore -q "$f" || fail "git does not ignore $f by default"; done; git check-ignore -q main.go && fail "git ignores main.go"; rm -rf "$d" )
[ "$(git config --system gc.autoDetach)" = false ] && [ "$(git config --system maintenance.autoDetach)" = false ] || fail "git housekeeping may detach (gc/maintenance.autoDetach)"

echo "== go"
cd /work/kata || fail "no /work/kata"
must git init -q
must git status --short
s=$(up)
must go test ./...
awk -v a="$s" -v b="$(up)" 'BEGIN { exit !(b - a < 30) }' || fail "go test took 30 s or more"
must go vet ./...
must go vet ./...

echo "== python"
cd /work/py || fail "no /work/py"
must python3 -m pytest -q
must pytest -q
rm -rf .venv
s=$(up)
must python3 -m venv .venv
awk -v a="$s" -v b="$(up)" 'BEGIN { exit !(b - a < 15) }' || fail "python3 -m venv took 15 s or more"
must .venv/bin/python -m pip --version
must .venv/bin/pip --version
must .venv/bin/python -m pip list
# The packages' own bytecode ships with them (python3-pyc, py3-pytest-pyc).
ls /usr/lib/python3*/site-packages/_pytest/__pycache__/*.pyc >/dev/null 2>&1 || fail "no bytecode for pytest"

echo "== java"
cd /work/java || fail "no /work/java"
# Offline (no network in the test): the layer's Maven repository must hold it all.
# Twice: the first run reads the layer cold.
must mvn -B -q test
must mvn -B -q test

echo "== rust"
cd /work/rust || fail "no /work/rust"
must rustc --version
must cargo --version
must cargo fmt --version
must cargo clippy --version
# Cold (the first build of the crate), then warm (nothing to rebuild).
rm -rf target
must cargo test -q
must cargo test -q

echo "== sql"
must sqlite3 :memory: 'select sqlite_version()'
must katalog-pg
must psql -c 'select version()'
must psql -v ON_ERROR_STOP=1 -f /work/sql/check.sql
must katalog-pg status
must katalog-pg stop

echo "== kotlin"
cd /work/kotlin || fail "no /work/kotlin"
must kotlinc Courier.kt -include-runtime -d /tmp/courier.jar
must java -jar /tmp/courier.jar

echo "== persistence"
case $phase in
first)
	mountpoint -q /home/user || fail "/home/user is not on the data disk"
	mkdir -p ~/.claude && echo x > ~/.claude/x || fail "cannot write ~/.claude/x"
	sudo -n touch /usr/local/bin/y || fail "cannot write /usr/local/bin/y"
	;;
second)
	[ -f ~/.claude/x ] && echo "home kept" || fail "/home/user/.claude/x did not survive the reboot"
	[ -e /usr/local/bin/y ] && fail "/usr/local/bin/y survived the reboot (the root must not persist)" || echo "root reset"
	;;
esac
echo "== done"
