#!/bin/sh
# Turn an unpacked release folder into a package tree.
#
#	./scripts/tree-from-release.sh NAME SRC OUT
#
# Two shapes are accepted, because both exist in the wild:
#
#   the convention  SRC already holds usr/bin, usr/share/doc, usr/lib ...
#                   -> copied as it is, nothing is guessed
#   flat            SRC holds the binaries, a README, a LICENSE, maybe a .so
#                   -> sorted: executables to usr/bin, *.so* to usr/lib/NAME,
#                      DLLs next to the .exe (Windows looks there), everything
#                      that reads like documentation to usr/share/doc/NAME
#
# Executability is taken from the file mode when the platform has one; a file
# named *.exe counts as a program too, because a Windows archive carries no mode.

set -eu

NAME=${1:?package name} SRC=${2:?source directory} OUT=${3:?output directory}

[ -d "$SRC" ] || { echo "tree-from-release: no such directory: $SRC" >&2; exit 1; }
rm -rf "$OUT"
mkdir -p "$OUT"

if [ -d "$SRC/usr" ]; then
	mkdir -p "$OUT"
	cp -a "$SRC/." "$OUT/"
	echo "tree-from-release: $NAME already follows the convention"
	exit 0
fi

mkdir -p "$OUT/usr/bin" "$OUT/usr/share/doc/$NAME"

for f in "$SRC"/*; do
	[ -e "$f" ] || continue
	base=$(basename "$f")
	case "$base" in
	SHA256SUMS* | *.sha256 | *.sig | *.asc)
		continue
		;;
	esac
	if [ -d "$f" ]; then
		# A directory in a flat archive is documentation material (assets,
		# example config); it has no place in bin.
		cp -a "$f" "$OUT/usr/share/doc/$NAME/"
		continue
	fi
	case "$base" in
	LICENSE* | LICENCE* | COPYING* | NOTICE* | README* | CHANGELOG* | *.md | *.txt)
		cp -a "$f" "$OUT/usr/share/doc/$NAME/"
		;;
	*.so | *.so.* | *.dylib)
		mkdir -p "$OUT/usr/lib/$NAME"
		cp -a "$f" "$OUT/usr/lib/$NAME/"
		;;
	*.dll)
		# Windows resolves a DLL beside the executable, not in a library path.
		cp -a "$f" "$OUT/usr/bin/"
		;;
	*)
		if [ -x "$f" ] || [ "${base##*.}" = exe ]; then
			cp -a "$f" "$OUT/usr/bin/"
			chmod 755 "$OUT/usr/bin/$base"
		else
			cp -a "$f" "$OUT/usr/share/doc/$NAME/"
		fi
		;;
	esac
done

echo "tree-from-release: $NAME sorted from a flat archive"
find "$OUT" -mindepth 1 -maxdepth 3 | sed "s|$OUT|  |"
