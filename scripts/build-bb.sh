#!/bin/sh
# Build akmesh for one platform: one binary that carries the u-root commands,
# the ssh client and the tools from internal/tools.
#
#   ./scripts/build-bb.sh windows   -> akmesh.exe
#   ./scripts/build-bb.sh linux     -> akmesh
#
# A second argument picks a profile from scripts/profiles: full (default) or fs
# (no networking at all: the code is excluded, not switched off at runtime).
#
# Two things make the single binary possible:
#   - a go.work that lists both the pinned u-root checkout and this repository,
#     because makebb refuses packages from outside the main module;
#   - one small main package per tool under cmd/<name>.
#
# The u-root checkout is pinned, so a build is reproducible. This script never
# touches the akmesh repository's git.
set -eu

PLATFORM=${1:-linux}
PROFILE=${2:-full}
# The downloads are static on purpose: they run on a foreign system and inside a
# scratch image where no libc is guaranteed. A caller with CGO_ENABLED=1 (as this
# shell had, 07.12.2026) would otherwise link os/user and net against musl and
# silently produce a dynamic binary; the size report and test-tiers caught it
# (acmesh-x1zx). None of the commands needs cgo.
export CGO_ENABLED=0
# The name this build answers to. The sources stay akmesh; the binary, the
# messages and the issuer of a test certificate say whatever is set here:
#   AKMESH_NAME=bssdsh ./scripts/build-bb.sh linux
# It travels two ways: into internal/appname.Name through the linker (-X), and
# into the two dispatcher messages, which come from gobusybox and are renamed
# here because they are strings in a foreign file, not variables.
NAME=${AKMESH_NAME:-akmesh}
# The release number a build reports (docs/design/release.md). A local build
# says dev; the release workflow passes the tag, and package-release.sh hands it
# on, so a download can be traced back to the tree it came from.
VERSION=${AKMESH_VERSION:-dev}
# The architecture defaults to amd64, because that is what the targets are. CI
# builds the second one (arm64) through this variable instead of a second script:
# the command list is identical, only the GOARCH changes.
ARCH=${AKMESH_ARCH:-amd64}
# The build runs one helper of ours (cmdlisttool) while it decides the command
# list. That helper executes here, not on the target, so it is built for the host
# - otherwise a GOARCH=arm64 build dies with "exec format error".
HOST_OS=$(go env GOHOSTOS)
HOST_ARCH=$(go env GOHOSTARCH)
case "$PLATFORM" in
windows)
	export GOOS=windows GOARCH=$ARCH
	OUT="$NAME.exe"
	# ssh and scp come from internal/tools now, for both targets.
	UROOT_EXTRA=""
	;;
linux)
	export GOOS=linux GOARCH=$ARCH
	OUT="$NAME"
	# strace is Linux only. ssh and scp come from internal/tools now.
	UROOT_EXTRA="strace"
	;;
*)
	echo "usage: $0 [windows|linux]" >&2
	exit 2
	;;
esac

ROOT=$(cd "$(dirname "$0")/.." && pwd)

# One build at a time. Two runs share .build/gen and the pinned u-root checkout:
# the second run deletes the tree the first is still writing into, and makebb
# then fails on a random package with ENOENT in vendor/ (reproduced 07.12.2026,
# acmesh-pc7v). The lock turns that into one clear refusal.
LOCK_DIR="$ROOT/.build/build.lock"
mkdir -p "$ROOT/.build"
if ! mkdir "$LOCK_DIR" 2>/dev/null; then
	owner=$(cat "$LOCK_DIR/pid" 2>/dev/null || true)
	if [ -n "$owner" ] && ! kill -0 "$owner" 2>/dev/null; then
		# A killed run leaves its lock behind; take it over.
		rm -rf "$LOCK_DIR"
		mkdir "$LOCK_DIR" || { echo "build-bb: cannot take the build lock" >&2; exit 1; }
	else
		echo "build-bb: another build is running${owner:+ (pid $owner)}; one build at a time" >&2
		exit 1
	fi
fi
echo $$ > "$LOCK_DIR/pid"
trap 'rm -rf "$LOCK_DIR"' EXIT

# A profile other than full gets its own file name, so both builds can sit next
# to each other without one overwriting the other - and without colliding with
# the split binaries akmesh-docs, akmesh-net, akmesh-shell and akmesh-write,
# which a full build writes into the same directory. That collision made
# test-tiers read a split binary as a profile binary (acmesh-x1zx).
case "$PROFILE" in
full) ;;
*)
	case "$OUT" in
	*.exe) OUT="$NAME-profile-$PROFILE.exe" ;;
	*) OUT="$NAME-profile-$PROFILE" ;;
	esac
	;;
esac
UROOT_COMMIT=869f00f6b224ce02b1db51806159d6cd9c246f76
UROOT_DIR="$ROOT/.build/uroot"
# The script runtime is a module of its own and stays one: this build reads the
# same sources the kuhl repository builds its own binary from, nothing is copied
# into this tree. KUHL_DIR points at that checkout (default: next to this one).
KUHL_DIR=${KUHL_DIR:-$ROOT/../kuhl}
if [ ! -f "$KUHL_DIR/go.mod" ]; then
	echo "kuhl runtime not found: $KUHL_DIR has no go.mod (set KUHL_DIR)" >&2
	exit 1
fi
KUHL_DIR=$(cd "$KUHL_DIR" && pwd)
# narwal is a module of its own too: boxes are their own subject, with their own
# tests and their own commit history. The akmesh binary embeds the same package
# (its cmd/narwal imports it), nothing is copied. NARWAL_DIR points at that
# checkout (default: next to this one).
NARWAL_DIR=${NARWAL_DIR:-$ROOT/../narwal}

# The narwal module keeps its own number, and the embedded command has to say
# that number, not akmesh'. It comes from the newest tag of the checkout, plus
# "+N" when the checkout has moved on; a working copy with no tag is "dev".
NARWAL_VERSION=dev
if [ -d "$NARWAL_DIR/.git" ]; then
	narwal_tag=$(git -C "$NARWAL_DIR" describe --tags --abbrev=0 2>/dev/null || true)
	if [ -n "$narwal_tag" ]; then
		narwal_ahead=$(git -C "$NARWAL_DIR" rev-list --count "$narwal_tag..HEAD" 2>/dev/null || echo 0)
		NARWAL_VERSION=$narwal_tag
		[ "${narwal_ahead:-0}" -gt 0 ] && NARWAL_VERSION="$narwal_tag+$narwal_ahead"
	fi
fi
if [ ! -f "$NARWAL_DIR/go.mod" ]; then
	echo "narwal not found: $NARWAL_DIR has no go.mod (set NARWAL_DIR)" >&2
	exit 1
fi
NARWAL_DIR=$(cd "$NARWAL_DIR" && pwd)

export GOCACHE="$ROOT/.cache"
export GOPATH="$ROOT/.gopath"
export GOTOOLCHAIN=auto
export GOFLAGS=
# The patched modules must be read as they are, see scripts/apply-sh-fork.sh.
export GODEBUG=goindex=0
# A workspace file somewhere above the build would pull its own module set into
# this build; a stray /tmp/wk/go.work once failed it with a Go version that has
# nothing to do with this repository.
export GOWORK=off

if [ ! -d "$UROOT_DIR/.git" ]; then
	mkdir -p "$ROOT/.build"
	git clone -q https://github.com/u-root/u-root.git "$UROOT_DIR"
fi
git -C "$UROOT_DIR" fetch -q origin
git -C "$UROOT_DIR" checkout -q "$UROOT_COMMIT"

# makebb is pinned. The generator decides the shape of the whole binary, so an
# unreviewed newer version would change the build without a change here. The
# module path and version are read back from the installed tool.
MAKEBB_MODULE=github.com/u-root/gobusybox/src
MAKEBB_VERSION=v0.6.0
# The slimmed goldmark-pdf fork lives as a patch, not as a copy of the module:
# apply it to the module cache before the compiler reads the module (acmesh-y9r).
#
# A fork script can only patch what is in the cache, and a fresh machine has
# nothing there yet: the first CI run died on "not in the module cache". So fill
# it first, then patch.
GOTOOLCHAIN=auto go mod download
"$ROOT/scripts/apply-goldmark-pdf-fork.sh"
# Same shape for Go.Sed: sed has to read a regexp the way GNU sed does
# (acmesh-4ne), which the library's Go-flavoured engine does not.
"$ROOT/scripts/apply-go-sed-fork.sh"
"$ROOT/scripts/apply-sh-fork.sh"

# rg runs on gripgrep, pinned. Its GitHub mirror ended at v0.17.0 while the
# forge had v0.17.3, so the version is checked against the build list instead
# of being assumed from "@latest" (acmesh-55u). A different version is a
# decision, not an accident: change it here and in go.mod together.
GRIPGREP_VERSION=v0.17.3
GRIPGREP_HAVE=$(cd "$ROOT" && go list -m -f '{{.Version}}' git.site.quack-lab.dev/dave/gripgrep 2>/dev/null || true)
if [ "$GRIPGREP_HAVE" != "$GRIPGREP_VERSION" ]; then
	echo "gripgrep: build list has '${GRIPGREP_HAVE:-nothing}', pinned is $GRIPGREP_VERSION" >&2
	echo "the module comes from git.site.quack-lab.dev/dave/gripgrep; see acmesh-55u" >&2
	exit 1
fi

MAKEBB="$GOPATH/bin/makebb"
if [ ! -x "$MAKEBB" ]; then
	MAKEBB="$GOPATH/bin/makebb.exe"
fi
makebb_is_pinned() {
	go version -m "$1" 2>/dev/null |
		awk -v mod="$MAKEBB_MODULE" -v ver="$MAKEBB_VERSION" \
			'$1 == "mod" && $2 == mod && $3 == ver { ok = 1 } END { exit !ok }'
}
install_makebb() {
	# GOOS/GOARCH are set for the target above; the tool itself must be built
	# for this host, otherwise it lands in bin/<goos>_<goarch>/.
	env -u GOOS -u GOARCH GOBIN="$GOPATH/bin" go install "$MAKEBB_MODULE/cmd/makebb@$MAKEBB_VERSION"
	MAKEBB="$GOPATH/bin/makebb"
	if [ ! -x "$MAKEBB" ]; then
		MAKEBB="$GOPATH/bin/makebb.exe"
	fi
	if ! makebb_is_pinned "$MAKEBB"; then
		echo "makebb is not at $MAKEBB_VERSION: the build would use another generator" >&2
		exit 1
	fi
}
# The tool comes first: installing it extracts gobusybox into the module cache,
# and the rename below needs that copy to exist.
if [ ! -x "$MAKEBB" ] || ! makebb_is_pinned "$MAKEBB"; then
	install_makebb
fi

# The generated multicall source. It stays on disk, so a failed build can be
# read, and so the list checks below have something to look at.
GEN_DIR="${GEN_DIR:-$ROOT/.build/gen}"
LISTPATCH="$ROOT/docs/design/patches/gobusybox-grouped-list.patch"
# prepare_gen makes the generated tree ours: the command list is printed by
# internal/cmdlist (its table), not by gobusybox's template. Both steps are
# checked by a marker, because a generator that rewords its dispatcher must stop
# the build instead of shipping the flat list again.
prepare_gen() {
	gen="$1"
	[ -d "$gen" ] || { echo "no generated source in $gen" >&2; exit 1; }
	sed 's/^package cmdlist$/package main/' "$ROOT/internal/cmdlist/cmdlist.go" > "$gen/cmdlist.go" || exit 1
	if ! grep -q '^func Print(' "$gen/cmdlist.go"; then
		echo "cmdlist.go was not written into $gen" >&2
		exit 1
	fi
	cp "$ROOT/scripts/gen/print.go.txt" "$gen/print.go" || exit 1
	# -N applies a hunk only where it is not already there, so a rebuild in the
	# same tree (the generator leaves main.go alone) is not an error. The two
	# markers below are what the build actually needs; a reworded dispatcher
	# loses them and stops here.
	patch -N -p0 -d "$gen" -i "$LISTPATCH" >/dev/null 2>&1 || true
	if ! grep -q 'printSupported()' "$gen/main.go" || ! grep -q 'printSupportedTo(os.Stdout)' "$gen/main.go" ||
		! grep -q 'printVersion()' "$gen/main.go"; then
		echo "the generated dispatcher does not match $LISTPATCH: the command list cannot be grouped" >&2
		exit 1
	fi
	rm -f "$gen/main.go.orig"
}

# u-root's dispatcher calls itself "busybox" in the two messages a mistyped
# command produces. The binary is called akmesh, so those words are replaced in
# every copy of gobusybox the build can link: the vendored one inside the u-root
# checkout and the extracted module under GOPATH. A workspace build (GOWORK)
# ignores vendor/, a plain build does not, hence both. If u-root rewords the
# text, the build stops here instead of shipping the old name.
DISPATCHER_FILES="$UROOT_DIR/vendor/github.com/u-root/gobusybox/src/pkg/bb/bbmain/register.go
$(ls -d "$GOPATH"/pkg/mod/github.com/u-root/gobusybox/*/pkg/bb/bbmain/register.go 2>/dev/null || true)"
# The module cache is read-only by design: sed -i writes a temporary file next to
# the target, so the directory has to be writable, not only the file. The first
# runner builds died here with "couldn't open temporary file ... Permission
# denied" on all three targets.
for file in $DISPATCHER_FILES; do
	[ -f "$file" ] && chmod -R u+w "$(dirname "$file")" 2>/dev/null
done
# rename_in_dispatcher NEW OLD...: the first argument is what has to stand in
# the file, the rest are the wordings that may stand there now. A checkout
# patched by an earlier build already carries the binary name, so accepting only
# u-root's original text would stop the second build of a renamed project.
rename_in_dispatcher() {
	new=$1
	shift
	found=0
	for file in $DISPATCHER_FILES; do
		[ -f "$file" ] || continue
		found=1
		if grep -q "$new" "$file"; then
			continue
		fi
		done_rename=0
		for old in "$@"; do
			if grep -q "$old" "$file"; then
				# The module cache is read-only by design; sed -i writes a
				# temporary file next to the target and fails there without
				# write access (the runner's first arm64 build died exactly so).
				chmod u+w "$file" 2>/dev/null || true
				sed -i "s/$old/$new/" "$file"
				done_rename=1
				break
			fi
		done
		if [ "$done_rename" -eq 0 ]; then
			echo "u-root says neither \"$new\" nor $* in $file: the dispatcher text changed" >&2
			exit 1
		fi
	done
	if [ "$found" -eq 0 ]; then
		echo "no gobusybox register.go found: the dispatcher text cannot be renamed" >&2
		exit 1
	fi
}
# The word to replace is whatever a previous build left there, not a list of
# names: AKMESH_NAME=bssdsh followed by a plain build has to work in either
# order, and a blacklist of old spellings cannot know every name a build may
# have had.
# A name that merely begins with ours is a different name: "not present in
# akmesh" stands inside "not present in akmesh-kuhl", so a plain substring guard
# believed the rename was already done and shipped the old name (measured
# 08.12.2026, acmesh-8rhw: every build said "command is not present in
# akmesh-kuhl"). The lookahead after the name is what makes the check exact.
name_carried() {
	grep -qE "$2([^A-Za-z0-9_.-]|\$)" "$1"
}
rewrite_in_dispatcher() {
	new=$1
	pattern=$2
	found=0
	for file in $DISPATCHER_FILES; do
		[ -f "$file" ] || continue
		found=1
		if name_carried "$file" "$new"; then
			continue
		fi
		if ! grep -q "$pattern" "$file"; then
			echo "u-root no longer says \"$pattern\" in $file: the dispatcher text changed" >&2
			exit 1
		fi
		sed -i "s/$pattern [A-Za-z0-9_.-]*/$pattern $NAME/" "$file"
		if ! name_carried "$file" "$new"; then
			echo "could not put \"$new\" into $file" >&2
			exit 1
		fi
	done
	if [ "$found" -eq 0 ]; then
		echo "no gobusybox register.go found: the dispatcher text cannot be renamed" >&2
		exit 1
	fi
}
rewrite_in_dispatcher "not present in $NAME" "not present in"
# The second message reads "<name> dispatched %q", so the name stands before the
# word and needs its own expression; nothing after "dispatched" is the name.
for file in $DISPATCHER_FILES; do
	[ -f "$file" ] || continue
	grep -q "$NAME dispatched" "$file" && continue
	if ! grep -q ' dispatched ' "$file"; then
		echo "u-root no longer says \" dispatched \" in $file: the dispatcher text changed" >&2
		exit 1
	fi
	# Anchored on the quote and on " dispatched %q": the file also declares
	# `var dispatched atomic.Pointer[string]`, and an unanchored pattern turned
	# that declaration into a syntax error.
	sed -i 's/"\([A-Za-z0-9_.-]*\) dispatched %q/"'"$NAME"' dispatched %q/' "$file"
done

# A login shell is started with argv[0] = "-sh"; WSL does exactly that for the
# shell in /etc/passwd, and so does "su -". The dispatcher looked the name up
# verbatim and answered "command is not present in akmesh: -sh" (25.11.2026).
# The dash is stripped for the lookup only: os.Args[0] keeps it, so our sh still
# sees a login shell and reads /etc/profile.
# The dispatcher takes the name it was started as, so one binary can answer to
# many names. Two things go away from that name: the login dash WSL passes
# (-sh), and the .exe a Windows hardlink carries (sh.exe). Without the second,
# a hardlinked sh.exe looked for a command called "sh.exe" and then treated its
# first argument as the name (measured 26.11.2026).
LOGIN_FIX='name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(os.Args[0]), "-"), ".exe")'
LOGIN_FALLBACK='bbmain.Run(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(os.Args[0]), "-"), ".exe"))'
LOGIN_FIX_OLD='name := strings.TrimPrefix(filepath.Base(os.Args[0]), "-")'
LOGIN_FALLBACK_OLD='bbmain.Run(strings.TrimPrefix(filepath.Base(os.Args[0]), "-"))'
DISPATCH_MAIN_FILES="$UROOT_DIR/vendor/github.com/u-root/gobusybox/src/pkg/bb/bbmain/cmd/main.go
$(ls -d "$GOPATH"/pkg/mod/github.com/u-root/gobusybox/*/pkg/bb/bbmain/cmd/main.go 2>/dev/null || true)"
login_fix_applied=0
for file in $DISPATCH_MAIN_FILES; do
	[ -f "$file" ] || continue
	# Two places compute the name: the first try from argv[0], the fallback from
	# argv[1] when the binary was called as "akmesh <command>". Both need the
	# dash stripped; "akmesh -sh" takes the fallback and still failed with it.
	if grep -qF "$LOGIN_FIX_OLD" "$file" && ! grep -qF "$LOGIN_FIX" "$file"; then
		# An older build left the dash-only form behind; upgrade it in place.
		python3 - "$file" "$LOGIN_FIX_OLD" "$LOGIN_FIX" <<'PYEOF'
import sys
path, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
text = open(path, encoding="utf-8").read().replace(old, new)
open(path, "w", encoding="utf-8").write(text)
PYEOF
		login_fix_applied=1
	fi
	if ! grep -qF "$LOGIN_FIX" "$file"; then
		grep -qF 'name := filepath.Base(os.Args[0])' "$file" || {
			echo "u-root no longer writes \"name := filepath.Base(os.Args[0])\" in $file: the dispatcher changed" >&2
			exit 1
		}
		sed -i "s|name := filepath.Base(os.Args\[0\])|$LOGIN_FIX|" "$file"
		login_fix_applied=1
	fi
	if grep -qF "$LOGIN_FALLBACK_OLD" "$file" && ! grep -qF "$LOGIN_FALLBACK" "$file"; then
		python3 - "$file" "$LOGIN_FALLBACK_OLD" "$LOGIN_FALLBACK" <<'PYEOF'
import sys
path, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
text = open(path, encoding="utf-8").read().replace(old, new)
open(path, "w", encoding="utf-8").write(text)
PYEOF
		login_fix_applied=1
	fi
	if ! grep -qF "$LOGIN_FALLBACK" "$file"; then
		grep -qF 'bbmain.Run(filepath.Base(os.Args[0]))' "$file" || {
			echo "u-root no longer writes the argv[1] fallback in $file: the dispatcher changed" >&2
			exit 1
		}
		sed -i "s|bbmain.Run(filepath.Base(os.Args\[0\]))|$LOGIN_FALLBACK|" "$file"
		login_fix_applied=1
	fi
done
if [ "$login_fix_applied" -eq 1 ]; then
	install_makebb
fi
if ! tr -d '\000' < "$MAKEBB" | grep -qF 'TrimPrefix(filepath.Base'; then
	echo "makebb does not carry the login-shell fix: the dispatcher would refuse \"-sh\"" >&2
	exit 1
fi

# makebb embeds that source with //go:embed, so a tool installed before the
# rename still carries the old word. Rebuild it once now that the source is
# patched; if the word survives anyway, stop rather than ship it.
# The copied source must carry this build's name, not a previous one. Asking for
# the name instead of listing the old wordings keeps a renamed build (AKMESH_NAME)
# working: with a blacklist, makebb kept embedding "akmesh" and the message that
# reached the binary named the wrong tool.
if ! tr -d '\000' < "$MAKEBB" | grep -qE "not present in $NAME([^A-Za-z0-9_.-]|\$)"; then
	install_makebb
	if ! tr -d '\000' < "$MAKEBB" | grep -qE "not present in $NAME([^A-Za-z0-9_.-]|\$)"; then
		echo "makebb does not carry \"not present in $NAME\": the rename cannot reach the build" >&2
		exit 1
	fi
fi

# Bad command lines must not look like success. Two u-root commands print their
# usage and carry on; the patches and their guards live in patch-uroot.sh.
"$ROOT/scripts/patch-uroot.sh" "$UROOT_DIR"

# The workspace is what lets makebb see our own packages. Its Go version has to
# be the one our go.mod asks for: a workspace that names an older version stops
# the build with "module ../.. requires go >= 1.27.1, but go.work lists 1.27.0".
GOVER=$(awk '$1 == "go" { print $2; exit }' "$ROOT/go.mod")
[ -n "$GOVER" ] || GOVER=1.27.1
WORKFILE="$ROOT/.build/go.work"
cat > "$WORKFILE" <<EOF
go $GOVER

use (
	$UROOT_DIR
	$ROOT
	$KUHL_DIR
	$NARWAL_DIR
)
EOF
export GOWORK="$WORKFILE"

# Every name our own tools provide. Where u-root also builds the same name for
# the target, u-root wins: it is already in the list and needs no extra bytes.
OURS_ALL="apk apkbuild apkreport apkguard adduser addgroup deluser delgroup rmdir id awk basename blkid init crond getty syslogd logger logread certinfo ls head find grep chmod cp echo false curl cut df diff dirname du env file free hostname ln narwal gosh iconv jq iconv kill killall pgrep pkill chown clear unzip od setsid sum su passwd mkpasswd login mkcert keycrypt sign md5sum nl seq patch ps sed sendmail rg sha1sum sha256sum sha512sum shuf sort split stat sync uniq comm tac timeout truncate uname verify wget sh policy ssh scp pwd true xargs tar hexdump base64 wc tr touch tracedeps any2md html2md httpd docx2md rtf2md pdf2md md2txt-l md2pdf md2docx md2epub epub2md pdf2html html2docx html2epub epub2html kuhl kpm sqlite3 tree envsubst zstd yq ss"
# mount is ours and Linux only (acmesh-2p6w): WSL starts a distribution with
# "/bin/mount --internal-only -t drvfs C: /mnt/c", and that filesystem type has
# to be handed to WSL's own /init. On Windows the command does not exist, as
# before.
[ "$GOOS" = linux ] && OURS_ALL="$OURS_ALL mount mountwin sshd"
# narwal is on both: Linux runs the boxes, Windows hands the call to the WSL
# distribution (acmesh-4uu2). mount stays Linux only for now.

PROFILE_FILE="$ROOT/scripts/profiles/$PROFILE.txt"
if [ ! -f "$PROFILE_FILE" ]; then
	echo "unknown profile $PROFILE; available:" >&2
	ls "$ROOT/scripts/profiles" | sed 's/\.txt$//' >&2
	exit 2
fi
TAGS=""
PROFILE_EXCLUDE=""
PROFILE_KEEP=""
PROFILE_EXCLUDE_GROUPS=""
PROFILE_KEEP_CAPS=""
PROFILE_EXCLUDE_CAPS=""
while read -r key value; do
	case "$key" in
	''|'#'*) continue ;;
	tags) TAGS="$value" ;;
	exclude) PROFILE_EXCLUDE="$PROFILE_EXCLUDE $value" ;;
	keep) PROFILE_KEEP="$PROFILE_KEEP $value" ;;
	exclude-group) PROFILE_EXCLUDE_GROUPS="$PROFILE_EXCLUDE_GROUPS $value" ;;
	# Downloads are cut by capability, not by group: "keep-cap files shell
	# inspect" is the allowlist that makes core (docs/design/download-tiers.md).
	keep-cap) PROFILE_KEEP_CAPS="$PROFILE_KEEP_CAPS $value" ;;
	exclude-cap) PROFILE_EXCLUDE_CAPS="$PROFILE_EXCLUDE_CAPS $value" ;;
	*) echo "profile $PROFILE: unknown line '$key'" >&2; exit 2 ;;
	esac
done < "$PROFILE_FILE"

# A whole block can be dropped by name (acmesh-17s): "exclude-group services"
# takes the names from the one table in internal/cmdlist, so the daemons do not
# leave a stale list behind here. The tool exits 2 on an unknown id, which fails
# the build instead of excluding nothing.
GROUP_EXCLUDES=""
if [ -n "$PROFILE_EXCLUDE_GROUPS" ]; then
	GROUP_EXCLUDES=$(cd "$ROOT" && GOWORK=off GOOS=$HOST_OS GOARCH=$HOST_ARCH go run ./internal/cmdlist/cmdlisttool $PROFILE_EXCLUDE_GROUPS) || {
		echo "profile $PROFILE: unknown exclude-group in '$PROFILE_EXCLUDE_GROUPS'" >&2
		exit 2
	}
	echo "profile $PROFILE: excluding groups$PROFILE_EXCLUDE_GROUPS"
fi

# The same subtraction by capability ("exclude-cap privileged fetch"), for a
# build that wants everything except one risk class.
CAP_DROPS=""
if [ -n "$PROFILE_EXCLUDE_CAPS" ]; then
	CAP_ARGS=""
	for c in $PROFILE_EXCLUDE_CAPS; do CAP_ARGS="$CAP_ARGS cap:$c"; done
	CAP_DROPS=$(cd "$ROOT" && GOWORK=off GOOS=$HOST_OS GOARCH=$HOST_ARCH go run ./internal/cmdlist/cmdlisttool $CAP_ARGS) || {
		echo "profile $PROFILE: unknown exclude-cap in '$PROFILE_EXCLUDE_CAPS'" >&2
		exit 2
	}
	echo "profile $PROFILE: excluding capabilities$PROFILE_EXCLUDE_CAPS"
fi
EXCLUDE_NAMES=$(echo $PROFILE_EXCLUDE $GROUP_EXCLUDES $CAP_DROPS)

# A capability allowlist is the mechanism the downloads use: "keep-cap files
# shell inspect" means everything else is out, ours and u-root's alike. The names
# come from the one table in internal/cmdlist, so a download cannot drift from it,
# and it cannot be combined with a subtraction - one or the other, not both.
if [ -n "$PROFILE_KEEP_CAPS" ]; then
	if [ -n "$EXCLUDE_NAMES" ] || [ -n "$PROFILE_KEEP" ]; then
		echo "profile $PROFILE: keep-cap is an allowlist; keep, exclude, exclude-group or exclude-cap beside it are ambiguous" >&2
		exit 2
	fi
	CAP_ARGS=""
	for c in $PROFILE_KEEP_CAPS; do CAP_ARGS="$CAP_ARGS cap:$c"; done
	CAP_ALLOWS=$(cd "$ROOT" && GOWORK=off GOOS=$HOST_OS GOARCH=$HOST_ARCH go run ./internal/cmdlist/cmdlisttool $CAP_ARGS) || {
		echo "profile $PROFILE: unknown keep-cap in '$PROFILE_KEEP_CAPS'" >&2
		exit 2
	}
	PROFILE_KEEP=$(echo $CAP_ALLOWS)
	echo "profile $PROFILE: keeping capabilities$PROFILE_KEEP_CAPS ($(echo $CAP_ALLOWS | wc -w) names)"
fi

# "keep" is the short way to a small binary: everything that is not named is
# excluded, ours and u-root's alike (acmesh-94e.11).
if [ -n "$PROFILE_KEEP" ]; then
	KEPT=" $PROFILE_KEEP "
	if [ -n "$PROFILE_EXCLUDE" ]; then
		echo "profile $PROFILE: keep and exclude together are ambiguous" >&2
		exit 2
	fi
fi

# One name per line: cmds.txt groups names on a line, and the profile excludes
# compare whole lines. Without this, "exclude ping" never matched "ping netcat".
# A line may start with "linux:", which marks u-root commands that only build
# for Linux (mount, ip, mknod): they are left out of the Windows build instead
# of breaking it.
NAMES=$(awk -v goos="$GOOS" '
	/^[[:space:]]*#/ { next }
	{
		line = $0
		only = ""
		if (line ~ /^linux:([[:space:]]|$)/) { only = "linux"; sub(/^linux:[[:space:]]*/, "", line) }
		if (only != "" && goos != only) next
		n = split(line, a, /[[:space:]]+/)
		for (i = 1; i <= n; i++) if (a[i] != "") print a[i]
	}' "$ROOT/scripts/cmds.txt")
for c in $EXCLUDE_NAMES; do
	NAMES=$(echo "$NAMES" | grep -v "^$c$" || true)
	OURS_ALL=$(echo $OURS_ALL | tr ' ' '\n' | grep -v "^$c$" | tr '\n' ' ' || true)
done
if [ -n "$PROFILE_KEEP" ]; then
	KEPTNAMES=""
	for c in $NAMES; do
		case "$KEPT" in *" $c "*) KEPTNAMES="$KEPTNAMES $c" ;; esac
	done
	NAMES=$(echo $KEPTNAMES | tr ' ' '\n' | sed '/^$/d')
fi
PKGS=""
for c in $NAMES; do
	# u-root keeps a command either in cmds/core or in cmds/exp; ip is core,
	# dhclient is experimental. Both are built the same way.
	if [ -d "$UROOT_DIR/cmds/core/$c" ]; then
		PKGS="$PKGS ./cmds/core/$c"
	elif [ -d "$UROOT_DIR/cmds/exp/$c" ]; then
		PKGS="$PKGS ./cmds/exp/$c"
	else
		echo "unknown command '$c' in scripts/cmds.txt" >&2
		exit 2
	fi
done
for c in $UROOT_EXTRA; do
	if [ -d "$UROOT_DIR/cmds/core/$c" ]; then
		PKGS="$PKGS ./cmds/core/$c"
	else
		PKGS="$PKGS ./cmds/exp/$c"
	fi
done
# Names back on one line for the membership test below.
NAMES_SPACED=$(echo $NAMES)
UROOT_NAMES=" $NAMES_SPACED $UROOT_EXTRA "
OURS=""
for c in $OURS_ALL; do
	for x in $EXCLUDE_NAMES; do
		[ "$c" = "$x" ] && continue 2
	done
	if [ -n "$PROFILE_KEEP" ]; then
		case "$KEPT" in *" $c "*) ;; *) continue ;; esac
	fi
	case "$UROOT_NAMES" in
	*" $c "*) ;;
	*) OURS="$OURS $c" ;;
	esac
done
echo "own commands in this build:$OURS"
for c in $OURS; do
	PKGS="$PKGS $ROOT/cmd/$c"
done

# The narwal_distro tag makes the Windows binary carry narwal's rootfs, so
# `akmesh narwal wsl-init` works without a file next to the exe. The tar comes
# from narwal's own script - no copy of the contents lives here.
if [ "$GOOS" = "windows" ]; then
	case " $TAGS " in
	*" narwal_distro "*)
		"$NARWAL_DIR/scripts/make-narwal-distro.sh" --arch "$ARCH" \
			--out "$ROOT/cmd/narwal/distro/narwal-wsl.tgz"
		;;
	esac
fi

cd "$UROOT_DIR"
# shellcheck disable=SC2086
# makebb has no -tags flag; the go tool it calls does read GOFLAGS.
if [ -n "$TAGS" ]; then
	export GOFLAGS="-tags=$TAGS"
# GOWORK stays as line 277 set it (this build's own workspace). Switching it off
# here made makebb read ./cmd/<name> as "outside main module" - the workspace is
# what joins u-root and our packages (measured 24.11.2026).
	export GOWORK="$WORKFILE"
	echo "build tags: $TAGS"
fi
# A generator-only run is what a non-Go compiler needs: makebb writes the
# multicall source and the build is done by the caller.
if [ -n "${AKMESH_GEN_DIR:-}" ]; then
	"$MAKEBB" -g -gen-dir "$AKMESH_GEN_DIR" -o "$ROOT/$OUT" $PKGS
	prepare_gen "$AKMESH_GEN_DIR"
	echo "generated: $AKMESH_GEN_DIR"
	exit 0
fi
# makebb generates the multicall main.go, then we build it ourselves: that is
# how the command list becomes ours. The flags below are the ones makebb would
# have used (-a, stripped, trimpath) with the same toolchain, so the size stays
# comparable; the size budget further down would notice a difference of a
# megabyte. Inlining stays on: turning it off was measured on 24.11.2026 to save
# 2.4 MiB but cost 22 percent on a recursive grep and 37 percent on an awk
# aggregation - too dear for tools that run in loops (acmesh-5gkk).
rm -rf "$GEN_DIR"
"$MAKEBB" -g -gen-dir "$GEN_DIR" -o "$ROOT/$OUT" $PKGS
prepare_gen "$GEN_DIR"
(
	cd "$GEN_DIR" &&
		GOWORK=off GOTOOLCHAIN=auto \
			go build -o "$ROOT/$OUT" -mod=vendor -a \
			-ldflags "-s -w -buildid= -X github.com/gurucoyote/akmesh/internal/appname.Name=$NAME -X main.buildName=$NAME -X main.buildVersion=$VERSION -X github.com/gurucoyote/narwal/internal/version.Version=$NARWAL_VERSION -X 'github.com/gurucoyote/narwal/internal/version.Host=akmesh $VERSION'" -trimpath .
)
# The rename above must reach the binary. A vendor/module mismatch would build
# fine and still ship u-root's wording, so the build checks its own output.
if ! tr -d '\000' < "$ROOT/$OUT" | grep -q "not present in $NAME"; then
	echo "$OUT does not say \"not present in $NAME\": the dispatcher rename did not reach the build" >&2
	exit 1
fi
# And the list has to be ours. The marker is a group title only internal/cmdlist
# has, so a build that ignored the patch cannot pass as a grouped list.
if ! tr -d '\000' < "$ROOT/$OUT" | grep -q 'Files and text:'; then
	echo "$OUT has no grouped command list: the list patch did not reach the build" >&2
	exit 1
fi
ls -l "$ROOT/$OUT"

# Size budget (acmesh-94e.15): a warning above 12 MB, a hard stop above 16 MB,
# and a growth of more than 1 MB against the previous build of the same target
# named in the build report. The last size is kept per target, not per profile,
# because the profile name already says which binary this is.
SIZE=$(stat -c %s "$ROOT/$OUT" 2>/dev/null || stat -f %z "$ROOT/$OUT")
STATE="$ROOT/.build/last-size-$GOOS-$PROFILE"
if [ -f "$STATE" ]; then
	LAST=$(cat "$STATE")
	GROWTH=$((SIZE - LAST))
	if [ "$GROWTH" -gt 1048576 ]; then
		echo "size: $OUT grew by $GROWTH bytes since the last build of this target ($LAST -> $SIZE)" >&2
	fi
fi
echo "$SIZE" > "$STATE"
# The warning line was 12 MB, then 13 MB for httpd. It is 25 MB since
# 19.11.2026 (Martin): the document writers need goldmark with its renderers,
# measured in acmesh-54s.1 as goldmark+GFM 1.1 MB, a chroma-free goldmark-pdf
# fork 6.4 to 7.5 MB, go-epub 2.5 MB and a docx writer 0.4 MB. With all of them
# the binary lands near 23 MB, so 13 MB would cry wolf on every build. The hard
# stop moves with it to 30 MB: a limit of 25 on a binary that is expected to
# reach 23 leaves no room to notice a regression.
if [ "$SIZE" -gt 30000000 ]; then
	echo "size: $OUT is $SIZE bytes, over the hard limit of 30000000 (acmesh-94e.15)" >&2
	exit 1
fi
if [ "$SIZE" -gt 25000000 ]; then
	echo "size: $OUT is $SIZE bytes, over the warning line of 25000000 (acmesh-94e.15, acmesh-m5j, acmesh-54s.1)" >&2
fi

# The size report a person reads (Martin, 23.11.2026): bytes are what the size
# budget compares, but every report also says the size in MiB and whether the
# binary is stripped, because a number without those two says little.
# Stripped is measured, not assumed: `readelf`/`objdump` count the debug
# sections, and the loader interpreter tells static from dynamic.
human_size() {
	awk -v b="$1" 'BEGIN {
		if (b < 1024) { printf "%d B", b; exit }
		split("KiB MiB GiB", u, " ")
		v = b; i = 0
		while (v >= 1024 && i < 3) { v /= 1024; i++ }
		printf "%.1f %s", v, u[i]
	}'
}
debug_sections() {
	if readelf -S "$1" >/dev/null 2>&1; then
		readelf -S "$1" | grep -c '\.debug_' || true
	else
		objdump -h "$1" 2>/dev/null | grep -c '\.debug_' || true
	fi
}
report_size() {
	name="${1:-$OUT}"
	f="$ROOT/$name"
	[ -f "$f" ] || return 0
	b=$(stat -c %s "$f" 2>/dev/null || stat -f %z "$f")
	dbg=$(debug_sections "$f")
	case "$dbg" in ''|*[!0-9]*) dbg=0 ;; esac
	if [ "$dbg" -eq 0 ]; then
		strip_word="stripped"
	else
		strip_word="not stripped ($dbg debug sections)"
	fi
	case "$GOOS" in
	windows) kind="Windows PE" ;;
	*)
		if readelf -l "$f" 2>/dev/null | grep -q 'INTERP'; then
			kind="dynamically linked"
		else
			kind="statically linked"
		fi
		;;
	esac
	echo "report: $name is $(human_size "$b") ($b bytes), $kind, $strip_word"
}
report_size

# The split binaries: their own dispatchers and their own tables, built from the
# repository instead of through makebb - they do not use u-root's dispatcher at
# all. A profile build skips them: a profile asks what the full binary weighs
# without a block, not what a second binary weighs.
SPLIT="akmesh-docs akmesh-write akmesh-net akmesh-shell"
case "$PROFILE" in
full | "")
	for pkg in $SPLIT; do
		out="$pkg"
		case "$GOOS" in windows) out="$pkg.exe" ;; esac
		( cd "$ROOT" && GOTOOLCHAIN=auto GOOS="$GOOS" GOARCH="$GOARCH" \
			go build -trimpath -ldflags "-s -w -buildid= -X github.com/gurucoyote/akmesh/internal/version.Version=$VERSION" -o "$ROOT/$out" "./cmd/$pkg" ) || {
			echo "$pkg did not build" >&2
			exit 1
		}
		report_size "$out"
	done
	;;
esac
