#!/bin/sh
# Build one signed .apk from a released artefact.
#
#   ./scripts/make-apk.sh NAME VERSION ARCH BINARY OUTDIR [--key KEY]
#   ./scripts/make-apk.sh NAME VERSION ARCH - OUTDIR --tree DIR [--key KEY]
#   ./scripts/make-apk.sh NAME VERSION ARCH - OUTDIR --bin P --doc P [--key KEY]
#
# NAME is the package name, VERSION the release tag without "v", ARCH x86_64
# (what the apk clients report on both targets). OUTDIR gets the .apk; the index
# is built separately with apkbuild index, because a directory usually holds
# more than one package.
#
# What goes into the package, in three shapes that may be combined:
#
#   BINARY          one file, installed as usr/bin/<basename> at 0755 - the
#                   shape every existing call and every existing release has
#   --tree DIR      a finished root tree (usr/bin, usr/share/doc, usr/lib); the
#                   package carries exactly that, modes and symlinks included
#   --install SRC:DEST
#                   one file or directory at an explicit place; repeatable
#   --bin P         shortcut for that file at usr/bin/<basename>
#   --doc P         shortcut for usr/share/doc/NAME/<basename>
#   --lib P         shortcut for usr/lib/NAME/<basename>
#
# Modes come from the source, so a .so stays 0644 and a program 0755. Only the
# single BINARY is forced to 0755, as it always was: it arrives from a release
# archive, which carries no usable mode.
#
# "--" as BINARY means the content comes from --tree or --install alone.

set -eu

if [ $# -lt 5 ]; then
	sed -n '2,30p' "$0" | sed 's/^# \{0,1\}//' >&2
	exit 2
fi

NAME=$1 VERSION=$2 ARCH=$3 BINARY=$4
OUT=$5
shift 5
KEY=
TREE=
INSTALLS=

# Repeated --install values are stored one per line; a path cannot contain a
# newline, so this needs no quoting tricks.
add_install() { INSTALLS="${INSTALLS}${INSTALLS:+
}$1"; }

while [ $# -gt 0 ]; do
	case "$1" in
	--key) KEY=$2; shift 2 ;;
	--tree) TREE=$2; shift 2 ;;
	--install) add_install "$2"; shift 2 ;;
	--bin) add_install "$2:usr/bin/$(basename "$2")"; shift 2 ;;
	--doc) add_install "$2:usr/share/doc/$NAME/$(basename "$2")"; shift 2 ;;
	--lib) add_install "$2:usr/lib/$NAME/$(basename "$2")"; shift 2 ;;
	*) echo "unknown argument: $1" >&2; exit 2 ;;
	esac
done

# The tool may be named explicitly; otherwise a built binary beside us. A
# directory called "akmesh" is not a tool (that cost a CI run).
APK=${AKMESH_TOOL:-.build/akmesh}
[ -f "$APK" ] && [ -x "$APK" ] || APK=./akmesh
if [ ! -f "$APK" ] || [ ! -x "$APK" ]; then
	echo "no akmesh binary to run apkbuild: build it or put ./akmesh here" >&2
	exit 1
fi

case "$ARCH" in
x86_64|aarch64) ;;
*) echo "arch must be x86_64 or aarch64, not $ARCH" >&2; exit 2 ;;
esac

if [ "$BINARY" != - ] && [ -n "$BINARY" ]; then
	[ -f "$BINARY" ] || { echo "no such binary: $BINARY" >&2; exit 1; }
fi
if [ "$BINARY" = - ] && [ -z "$TREE" ] && [ -z "$INSTALLS" ]; then
	echo "nothing to package: give a BINARY, --tree or --install" >&2
	exit 2
fi
if [ -n "$TREE" ] && [ ! -d "$TREE" ]; then
	echo "no such tree: $TREE" >&2
	exit 1
fi

mkdir -p "$OUT"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/make-apk.XXXXXX")
trap 'rm -rf "$WORK"' EXIT INT TERM
mkdir -p "$WORK/src"

if [ -n "$TREE" ]; then
	cp -a "$TREE/." "$WORK/src/"
fi

if [ "$BINARY" != - ] && [ -n "$BINARY" ]; then
	mkdir -p "$WORK/src/usr/bin"
	BASE=$(basename "$BINARY")
	cp "$BINARY" "$WORK/src/usr/bin/$BASE"
	chmod 755 "$WORK/src/usr/bin/$BASE"
fi

if [ -n "$INSTALLS" ]; then
	printf '%s\n' "$INSTALLS" >"$WORK/installs"
	while IFS= read -r entry; do
		[ -n "$entry" ] || continue
		src=${entry%:*}
		dest=${entry##*:}
		[ -e "$src" ] || { echo "no such file: $src" >&2; exit 1; }
		case "$dest" in
		/*) echo "--install wants a relative destination: $dest" >&2; exit 2 ;;
		esac
		mkdir -p "$WORK/src/$(dirname "$dest")"
		cp -a "$src" "$WORK/src/$dest"
	done <"$WORK/installs"
fi

# A tree must look like a root; a package that installs nothing is a bug, not a
# small package.
if [ -z "$(find "$WORK/src" -mindepth 1 -maxdepth 4 -print -quit)" ]; then
	echo "the package would be empty" >&2
	exit 1
fi

EPOCH=${SOURCE_DATE_EPOCH:-$(date +%s)}
cat >"$WORK/manifest" <<EOF
pkgname = $NAME
pkgver = $VERSION
pkgrel = ${PKGREL:-0}
pkgdesc = ${PKGDESC:-$NAME}
url = ${PKGURL:-https://github.com/gurucoyote/$NAME}
license = ${PKGLICENSE:-BSD-3-Clause}
maintainer = ${PKGMAINTAINER:-Martin <gurucoyote@users.noreply.github.com>}
arch = $ARCH
source_date_epoch = $EPOCH
EOF
[ -n "${PKGDEPENDS:-}" ] && echo "depends = $PKGDEPENDS" >>"$WORK/manifest"
[ -n "${PKGPROVIDES:-}" ] && echo "provides = $PKGPROVIDES" >>"$WORK/manifest"

set -- build --manifest "$WORK/manifest" --source "$WORK/src" -o "$OUT"
[ -n "$KEY" ] && set -- "$@" --key "$KEY"
"$APK" apkbuild "$@"
