#!/bin/sh
# Runs the recorded reference cases of internal/sqlite3/testdata/cases against
# one akmesh binary and compares stdout, stderr and exit code.
#
# Every case directory holds cmd (a shell snippet using $SQLITE and $DB), out,
# err and code, recorded from sqlite3 3.50.2 by make-golden.sh. Only two things
# are normalised: the working path and the .timer line, both marked as
# machine-dependent in docs/measurements.md.
#
# Usage: ./test-sqlite3-golden.sh BINARY [CASEDIR]
set -u

BIN=${1:?usage: test-sqlite3-golden.sh BINARY [CASEDIR]}
case=${2:-}
here=$(cd "$(dirname "$0")" && pwd)
cases=${case:-$here/../internal/sqlite3/testdata/cases}
cases=$(cd "$cases" && pwd)
data=$here/../internal/sqlite3/testdata
BIN=$(cd "$(dirname "$BIN")" && pwd)/$(basename "$BIN")

want_exe=
case "$BIN" in
*.exe) want_exe=1 ;;
esac

# A database file opened by the Windows binary must live on a Windows path:
# locks over the WSL 9p mount fail ("database is locked"), see
# docs/measurements.md.
if [ -n "$want_exe" ]; then
	base=$(mktemp -d /mnt/c/Windows/Temp/sqlite3gold.XXXXXX)
	winbase=$(wslpath -w "$base" | tr '\\' '/')
	# Forward slashes: the Windows binary opens C:/... just as well, and one
	# path form keeps the normalisation simple.
else
	base=$(mktemp -d)
	winbase=
fi
if [ -z "${KEEP:-}" ]; then trap 'rm -rf "$base"' EXIT; else echo "work: $base"; fi

failures=0
total=0
failed_names=

# run_case NAME: runs one case inside a fresh work directory.
run_case() {
	dir=$1
	name=$(basename "$dir")
	work="$base/$name"
	mkdir -p "$work"
	if [ -n "$want_exe" ]; then
		db="$winbase/$name/db.sqlite"
	else
		db="$work/db.sqlite"
	fi
	cp "$base/fixture.db" "$work/db.sqlite"

	(
		cd "$work" || exit 1
		SQLITE="$BIN sqlite3"
		DB=$db
		export SQLITE DB
		cp "$data/read.sql" read.sql
		cp "$data/import.csv" import.csv
		sh -c "$(cat "$dir/cmd")" >"$work/.out" 2>"$work/.err"
		echo $? >"$work/.code"
	)

	# The recorded stdout keeps control characters in caret notation (^A),
	# so the same conversion is applied to the run before comparing.
	awk 'BEGIN { for (i = 1; i < 32; i++) if (i != 9 && i != 10 && i != 13) c[sprintf("%c", i)] = sprintf("^%c", i + 64); c[sprintf("%c", 127)] = "^?" }
	     { out = ""; for (j = 1; j <= length($0); j++) { ch = substr($0, j, 1); out = out (ch in c ? c[ch] : ch) } print out }' \
		"$work/.out" >"$work/.out.caret"
	# The database is passed by absolute path; the recorded cases hold
	# <work> for it on both targets. On Windows the per-case directory is
	# folded first, so "C:/Windows/Temp/<random>/<case>/db.sqlite" becomes
	# <work>/db.sqlite as well.
	if [ -n "$winbase" ]; then
		NORM_FIRST="s|$winbase/$name|<work>|g"
	else
		NORM_FIRST="s|$work|<work>|g"
	fi
	sed -e "$NORM_FIRST" -e "s|$work|<work>|g" -e "s|$winbase|C:/Windows/Temp|g" \
		-e 's|Run Time: real [0-9.]* user [0-9.]* sys [0-9.]*|Run Time: <timer>|' \
		"$work/.out.caret" >"$work/.out.norm"
	sed -e "$NORM_FIRST" -e "s|$work|<work>|g" -e "s|$winbase|C:/Windows/Temp|g" \
		"$work/.err" >"$work/.err.norm"

	# The engine version differs by design (3.54.1 against 3.50.2); the
	# version line is normalised on both sides, as documented. The same goes
	# for the SQLITE_VERSION_NUMBER that every write stamps into page 1 at
	# offset 96: it is the engine's number, not data, and .dbtotxt prints it
	# as hex.
	vsed='s/^3\.[0-9][0-9.]* [0-9][0-9-]* [0-9:]* [0-9a-f]* \(64-bit\)$/<version>/'
	# A write stamps the engine's SQLITE_VERSION_NUMBER into page 1 at
	# offset 96; .dbtotxt prints it as hex. It is the engine, not data, so
	# the first four byte pairs of that line are folded on both sides.
	vnumbersed='s/^(\| +96:) .. .. .. ../\1 <engine-version>/'
	sed -E -e "$vsed" -e "$vnumbersed" "$dir/out" >"$work/.out.exp"
	sed -E -e "$vsed" -e "$vnumbersed" "$work/.out.norm" >"$work/.out.norm2"
	sed -E "$vsed" "$dir/err" >"$work/.err.exp"
	sed -E "$vsed" "$work/.err.norm" >"$work/.err.norm2"
	mv "$work/.out.norm2" "$work/.out.norm"
	mv "$work/.err.norm2" "$work/.err.norm"

	# .databases prints the database name the way SQLite stores it, with
	# backslashes on Windows; the case db is always db.sqlite.
	if [ -n "$want_exe" ]; then
		sed -E 's|^main: [A-Za-z]:.*db\.sqlite|main: <work>/db.sqlite|' \
			"$work/.out.norm" >"$work/.out.norm2"
		mv "$work/.out.norm2" "$work/.out.norm"
	fi

	total=$((total + 1))
	bad=
	cmp -s "$work/.out.exp" "$work/.out.norm" || bad="$bad stdout"
	cmp -s "$work/.err.exp" "$work/.err.norm" || bad="$bad stderr"
	[ "$(cat "$dir/code")" = "$(cat "$work/.code")" ] || bad="$bad exit"
	if [ -n "$bad" ]; then
		failures=$((failures + 1))
		failed_names="$failed_names $name"
		echo "FAIL $name:$bad"
		case " $bad " in
		*stdout*) diff -u "$work/.out.exp" "$work/.out.norm" | head -12 ;;
		esac
		case " $bad " in
		*stderr*) diff -u "$work/.err.exp" "$work/.err.norm" | head -8 ;;
		esac
	fi
}

# One fixture database for every case; each case works on its own copy.
mkdir -p "$base/fixturedir"
if [ -n "$want_exe" ]; then
	"$BIN" sqlite3 "$winbase/fixturedir/fixture.db" <"$data/fixture.sql" || exit 1
	cp "$base/fixturedir/fixture.db" "$base/fixture.db"
else
	"$BIN" sqlite3 "$base/fixturedir/fixture.db" <"$data/fixture.sql" || exit 1
	cp "$base/fixturedir/fixture.db" "$base/fixture.db"
fi

if [ -f "$cases/cmd" ]; then
	run_case "$cases"
else
	for dir in "$cases"/*/; do
		[ -f "$dir/cmd" ] || continue
		run_case "$dir"
	done
fi

echo "cases: $total, failures: $failures"
[ "$failures" -eq 0 ]
