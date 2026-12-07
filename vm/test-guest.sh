#!/bin/sh
# Runs inside the VM, as the console's user (vm/test.sh mounts this directory
# at /t and a scratch directory with a copy of the example kata at /work).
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
for l in go node; do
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
for p in xdg-open; do command -v $p >/dev/null && [ "$(command -v $p)" != /run/kw/bin/$p ] && fail "$p is in the image"; done

echo "== go"
cd /work/kata || fail "no /work/kata"
must git init -q
must git status --short
s=$(up)
must go test ./...
awk -v a="$s" -v b="$(up)" 'BEGIN { exit !(b - a < 30) }' || fail "go test took 30 s or more"
must go vet ./...
must go vet ./...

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
