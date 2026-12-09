#!/bin/sh
# Package one download for a release: build, name it, add what belongs beside it,
# wrap it as tar.gz (unix) or zip (windows), and write the checksum.
#
#	./scripts/package-release.sh VERSION PROFILE TARGET [OUTDIR]
#
#	VERSION  the tag, v0.1.0
#	PROFILE  harness, base, tools or full (scripts/profiles/<name>.txt)
#	TARGET   linux/amd64, linux/arm64, windows/amd64
#	OUTDIR   where the archives and SHA256SUMS land, default dist
#
# The binary inside the package is always called akmesh (akmesh.exe on Windows),
# so the Dockerfile, the README and every command line in the documentation read
# the same whatever the package is called. The profile is in the package name.
#
# The script exists so that the release workflow and a local test run the same
# steps; the workflow must not own a second copy of this logic.
set -eu

if [ $# -lt 3 ]; then
	sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//' >&2
	exit 2
fi

VERSION=$1
PROFILE=$2
TARGET=$3
OUTDIR=${4:-dist}

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

case "$TARGET" in
linux/*) GOOS=linux; GOARCH=${TARGET#*/} ;;
windows/*) GOOS=windows; GOARCH=${TARGET#*/} ;;
*) echo "unknown target $TARGET" >&2; exit 2 ;;
esac

NAME="akmesh-${VERSION}-${GOOS}-${GOARCH}"
[ "$PROFILE" = base ] || NAME="akmesh-${VERSION}-${GOOS}-${GOARCH}-${PROFILE}"

# The build names the binary after the profile; the package does not, see above.
BIN=akmesh
[ "$PROFILE" = full ] || BIN="akmesh-profile-$PROFILE"
[ "$GOOS" = windows ] && BIN="$BIN.exe"

AKMESH_ARCH=$GOARCH AKMESH_VERSION=$VERSION ./scripts/build-bb.sh "$GOOS" "$PROFILE"

DIR="$OUTDIR/$NAME"
rm -rf "$DIR"
mkdir -p "$DIR"
cp "$BIN" "$DIR/"
if [ "$GOOS" != windows ]; then chmod 0755 "$DIR/$BIN"; fi
DEST=akmesh
[ "$GOOS" = windows ] && DEST=akmesh.exe
[ "$BIN" = "$DEST" ] || mv "$DIR/$BIN" "$DIR/$DEST"
cp LICENSE "$DIR/"
cp README.md "$DIR/"
# The names this build carries, so a package can also offer them under their own
# names (acmesh-ea6a). The binary answers; nothing here keeps a second list that
# could drift. A binary this host cannot start (foreign architecture without
# qemu, or a Windows build) simply leaves the file out, and the package then has
# no aliases.
if [ "$GOOS" != windows ]; then
	# The list goes to stderr; stdout of that call is empty.
	"$DIR/$DEST" __akmesh_no_such_name__ 2>&1 >/dev/null | sed -n 's/^ - //p' > "$DIR/commands.txt" || true
	[ -s "$DIR/commands.txt" ] || rm -f "$DIR/commands.txt"
fi
if [ "$GOOS" = linux ]; then
	cp Dockerfile "$DIR/"
fi

if [ "$GOOS" = windows ]; then
	if command -v zip >/dev/null 2>&1; then
		(cd "$OUTDIR" && zip -q -r "$NAME.zip" "$NAME")
	else
		echo "package-release: zip missing, $DIR left unpacked" >&2
	fi
else
	if command -v tar >/dev/null 2>&1; then
		tar -czf "$OUTDIR/$NAME.tar.gz" -C "$OUTDIR" "$NAME"
	else
		echo "package-release: tar missing, $DIR left unpacked" >&2
	fi
fi

if command -v sha256sum >/dev/null 2>&1; then
	if [ "$GOOS" = windows ]; then target="$OUTDIR/$NAME.zip"; else target="$OUTDIR/$NAME.tar.gz"; fi
	if [ -f "$target" ]; then (cd "$OUTDIR" && sha256sum "$(basename "$target")" >> SHA256SUMS); fi
fi

echo "packaged: $NAME"
