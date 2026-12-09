#!/bin/sh
# Turn an unpacked release folder into a package tree.
#
#	./scripts/tree-from-release.sh NAME SRC OUT [AS]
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
# AS renames the one program the archive holds (a cut of the multicall binary
# ships as "akmesh" but must install as its own name, e.g. akmesh-db).
#
# Executability is taken from the file mode when the platform has one; a file
# named *.exe counts as a program too, because a Windows archive carries no mode.
#
# ALIAS=all (5th argument) turns every name of commands.txt into a symlink beside
# the program, so a package answers under its own command names too (acmesh-ea6a).
# Only a package whose names cannot shadow a system tool may ask for it - the
# tools cut (sqlite3 and the converters); a cut that carries ls and cat must not,
# or installing it would replace the system's own names.

set -eu

NAME=${1:?package name} SRC=${2:?source directory} OUT=${3:?output directory}
AS=${4:-} ALIAS=${5:-}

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
	SHA256SUMS* | *.sha256 | *.sig | *.asc | commands.txt)
		# commands.txt is the name list of the release, not documentation;
		# ALIAS below reads it straight from the archive.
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

# A cut of a multicall binary carries the same program name as the full one
# ("akmesh" in akmesh-<tag>-linux-amd64-db). Installed as usr/bin/akmesh it would
# collide with the full package, so the package name is also the program name
# here: AS names the one program the archive holds. More than one program means
# the archive is not a cut, and renaming the wrong one would be a guess.
if [ -n "$AS" ]; then
	set -- "$OUT"/usr/bin/*
	[ -e "$1" ] || { echo "tree-from-release: nothing to rename in $OUT/usr/bin" >&2; exit 1; }
	if [ $# -ne 1 ] || [ -d "$1" ]; then
		echo "tree-from-release: AS expects exactly one program in usr/bin, found: $*" >&2
		exit 1
	fi
	case "$1" in
	*.exe) mv "$1" "$OUT/usr/bin/$AS.exe" ;;
	*) mv "$1" "$OUT/usr/bin/$AS" ;;
	esac
	echo "tree-from-release: program renamed to $AS"
fi

# The aliases: one symlink per name the release says it carries. The dispatcher
# honours argv[0], so "sqlite3" reaches the same program (measured 09.12.2026).
if [ "$ALIAS" = all ] && [ -n "$AS" ] && [ -s "$SRC/commands.txt" ]; then
	linked=0
	while read -r n; do
		[ -n "$n" ] || continue
		[ "$n" = "$AS" ] && continue
		[ -e "$OUT/usr/bin/$n" ] && continue
		ln -s "$AS" "$OUT/usr/bin/$n"
		linked=$((linked + 1))
	done < "$SRC/commands.txt"
	echo "tree-from-release: $linked command names linked to $AS"
fi

find "$OUT" -mindepth 1 -maxdepth 3 | sed "s|$OUT|  |"
