#!/bin/sh
# Build one signed .apk from a released binary.
#
#   ./scripts/make-apk.sh NAME VERSION ARCH BINARY OUTDIR [--key KEY]
#
# NAME is the package name, VERSION the release tag without "v", ARCH x86_64
# (what the apk clients report on both targets). The binary is installed as
# usr/bin/NAME (plus .exe when it ends in .exe). OUTDIR gets the .apk; the index
# is built separately with apkbuild index, because a directory usually holds
# more than one package.
#
# The package carries the binary only. Licence and notices stay beside the
# download, not inside the package: apk has no place for a per-package file that
# a client would read.

set -eu

if [ $# -lt 5 ]; then
	echo "usage: $0 NAME VERSION ARCH BINARY OUTDIR [--key KEY]" >&2
	exit 2
fi

NAME=$1 VERSION=$2 ARCH=$3 BINARY=$4
OUT=$5
shift 5
KEY=
while [ $# -gt 0 ]; do
	case "$1" in
	--key) KEY=$2; shift 2 ;;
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

[ -f "$BINARY" ] || { echo "no such binary: $BINARY" >&2; exit 1; }
mkdir -p "$OUT"

WORK=$(mktemp -d "${TMPDIR:-/tmp}/make-apk.XXXXXX")
trap 'rm -rf "$WORK"' EXIT INT TERM
mkdir -p "$WORK/src/usr/bin"
BASE=$(basename "$BINARY")
cp "$BINARY" "$WORK/src/usr/bin/$BASE"
chmod 755 "$WORK/src/usr/bin/$BASE"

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

set -- build --manifest "$WORK/manifest" --source "$WORK/src" -o "$OUT"
[ -n "$KEY" ] && set -- "$@" --key "$KEY"
"$APK" apkbuild "$@"
