#!/bin/sh
# Applies the akmesh fork of mvdan.cc/sh to the module cache.
#
# Why patches and not a copy: AGENTS.md forbids a copy of a foreign project's
# source in this repo. The changes live in docs/design/patches/, the untouched
# source comes from the module cache, and this script joins the two.
#
# The patches, in order:
#   sh-dollar-zero.patch  $0 is the name the shell was called with, not "gosh"
#                         (acmesh-51b): it is read from the environment "0".
#   sh-bg-pid.patch       $! is the process id of the last background command,
#                         not a job number "g1", so `cmd & p=$!; kill $p` works
#                         (acmesh-tms).
#   sh-cd-errors.patch    a failing cd names the folder without Go quotes, as
#                         bash and ash do (acmesh-u1ad).
#   sh-jobcontrol.patch   each external program starts in its own process group
#                         and the shell is told, so it can hand over the
#                         terminal (acmesh-1255).
#   sh-printf.patch       printf precision, star width and float formats.
#   sh-fds.patch          file descriptors above 2 (exec 3>&1, exec 9>lock).
#   sh-exec.patch         exec replaces the process instead of starting a child.
#   sh-traps.patch        trap on real signals, and "0" for EXIT.
#   sh-lazy-word.patch    ${x:+$(cmd)} runs cmd only when the word is used.
#   sh-errexit.patch      set -e and compound commands; return without a number.
#   sh-fields.patch       empty fields with IFS=:, quotes in ${x:-"a b"}.
#   sh-test.patch         test and [: precedence of -a, -o and !.
#   sh-output.patch       a builtin that cannot write fails, or gets SIGPIPE.
#   sh-umask.patch        umask is the process's own, per subshell.
#   sh-negate.patch       set -e below "!" and in a subshell in a condition.
#   sh-builtins.patch     printf --, cd --, >|, 126, wait, a crash of exec.
#   sh-read.patch         read keeps bytes that are not UTF-8.
#   sh-bytes.patch        a script may hold bytes that are not UTF-8.
#   sh-noclobber.patch    set -C.
#
# The script is idempotent: the patched module carries a stamp naming the
# patches in it, so a fresh module cache cannot quietly ship the old behaviour
# and a second run changes nothing. (Asking whether each patch applies in reverse
# is not enough once a later patch touches the same lines.)
#
# Go indexes the packages of the module cache once and takes them as immutable, so
# a patch that adds a file or an import is not seen in a cache that was used
# before: "could not import bytes". GODEBUG=goindex=0 turns the index off; the
# build scripts set it, a `go test` by hand needs it too.
#
# Run by scripts/build-bb.sh and scripts/check-all.sh, or by hand:
#   ./scripts/apply-sh-fork.sh

set -eu
cd "$(dirname "$0")/.."

MOD="mvdan.cc/sh/v3"
PATCHES="docs/design/patches/sh-dollar-zero.patch docs/design/patches/sh-bg-pid.patch docs/design/patches/sh-cd-errors.patch docs/design/patches/sh-jobcontrol.patch docs/design/patches/sh-printf.patch docs/design/patches/sh-fds.patch docs/design/patches/sh-exec.patch docs/design/patches/sh-traps.patch docs/design/patches/sh-lazy-word.patch docs/design/patches/sh-errexit.patch docs/design/patches/sh-fields.patch docs/design/patches/sh-test.patch docs/design/patches/sh-output.patch docs/design/patches/sh-umask.patch docs/design/patches/sh-negate.patch docs/design/patches/sh-builtins.patch docs/design/patches/sh-read.patch docs/design/patches/sh-bytes.patch docs/design/patches/sh-noclobber.patch"
MARK=".build/sh-fork.applied"

export GOTOOLCHAIN=auto
export GOCACHE="${GOCACHE:-$PWD/.cache}"
export GOFLAGS="${GOFLAGS:--mod=mod}"

if ! grep -q "$MOD" go.mod 2>/dev/null; then
	exit 0
fi

VER=$(go list -m -f '{{.Version}}' "$MOD" 2>/dev/null | head -n 1)
[ -n "$VER" ] || { echo "fork: $MOD not resolved (run go mod download)" >&2; exit 1; }

DIR=$(go list -m -f '{{.Dir}}' "$MOD" 2>/dev/null | head -n 1)
if [ -z "$DIR" ] || [ ! -d "$DIR" ]; then
	# A version bump means the build's own module cache (.gopath) has not seen
	# the new version yet; fetch it instead of failing the build (acmesh-21i6).
	go mod download "$MOD" >/dev/null 2>&1 || true
	DIR=$(go list -m -f '{{.Dir}}' "$MOD" 2>/dev/null | head -n 1)
fi
[ -n "$DIR" ] && [ -d "$DIR" ] || { echo "fork: $MOD@$VER not in the module cache" >&2; exit 1; }

# A patch can fail when the module in the cache still carries an older version
# of it (a rebase): start from a clean copy once instead of stopping the build.
reset_module() {
	chmod -R u+w "$DIR" 2>/dev/null || true
	rm -rf "$DIR"
	go mod download "$MOD" >/dev/null 2>&1 || true
	DIR=$(go list -m -f '{{.Dir}}' "$MOD" 2>/dev/null | head -n 1)
	[ -n "$DIR" ] && [ -d "$DIR" ] || { echo "fork: $MOD@$VER not in the module cache" >&2; exit 1; }
}

WANT="$VER $(cat $PATCHES | sha256sum | cut -d' ' -f1)"
STAMP=.akmesh-fork
if [ "$(cat "$DIR/$STAMP" 2>/dev/null)" = "$WANT" ]; then
	exit 0
fi

apply_all() {
	SUM=""
	for PATCH in $PATCHES; do
		[ -f "$PATCH" ] || { echo "fork: patch $PATCH missing" >&2; exit 1; }
		if patch -p1 --dry-run --silent -R -d "$DIR" < "$PATCH" >/dev/null 2>&1; then
			# Already in the module: the reverse patch applies.
			SUM="$SUM $(sha256sum "$PATCH" | cut -d' ' -f1)"
			continue
		fi
		if ! patch -p1 --dry-run --silent -d "$DIR" < "$PATCH" >/dev/null 2>&1; then
			return 1
		fi
		chmod -R u+w "$DIR"
		patch -p1 --silent -d "$DIR" < "$PATCH"
		SUM="$SUM $(sha256sum "$PATCH" | cut -d' ' -f1)"
		echo "fork: applied $PATCH to $MOD@$VER"
	done
	return 0
}

if ! apply_all; then
	echo "fork: a patch does not apply - resetting $MOD@$VER and retrying once" >&2
	reset_module
	apply_all || {
		echo "fork: the fork does not apply even to a clean $MOD@$VER - it has to be rebased" >&2
		exit 1
	}
fi

echo "$WANT" > "$DIR/$STAMP"
mkdir -p .build
printf '%s %s\n' "$VER" "$SUM" > "$MARK"
