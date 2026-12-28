#!/bin/sh
BIN=${1:-./akmesh}
# -g/--group limits the run to one block of commands (documents, files, system,
# services, network, shell, other), so a change to one tool does not need the
# whole battery. The names come from the binary itself: the list it prints for
# an unknown command is the same table internal/cmdlist uses, so the filter
# cannot drift from the build (acmesh-58me).
GROUP=""
COMMANDS=""
shift || true
while [ $# -gt 0 ]; do
	case "$1" in
	-g | --group)
		GROUP=${2:-}
		[ -n "$GROUP" ] || { echo "-g needs a group name" >&2; exit 2; }
		shift 2
		;;
	# -c/--commands takes the command list as an argument instead of asking the
	# binary. A dispatcher of its own (akmesh-docs) has no group probe, and a
	# list written down here cannot drift: it is the table of that binary
	# (docs/design/split.md, step 3).
	-c | --commands)
		COMMANDS=${2:-}
		[ -n "$COMMANDS" ] || { echo "-c needs a command list" >&2; exit 2; }
		[ -n "$GROUP" ] || GROUP=list
		shift 2
		;;
	*)
		echo "unknown argument $1" >&2
		exit 2
		;;
	esac
done
# The checks run inside a scratch directory, so the binary path must be
# absolute before we change directory.
case "$BIN" in
/*) ;;
*) BIN=$(cd "$(dirname "$BIN")" 2>/dev/null && pwd)/$(basename "$BIN") ;;
esac
if [ ! -f "$BIN" ]; then
	echo "no binary at $BIN" >&2
	exit 2
fi

# The repository root, resolved before the script changes directory: checks that
# need a fixture from the repo (apk testdata) would otherwise look in $WORK.
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
REPO_DIR=$(cd "$SCRIPT_DIR/.." && pwd)

# The battery runs against the akmesh binary for the target it was built for:
# every check calls it as "akmesh <command> [args]".
run() {
	"$BIN" "$@"
}

# A writer binary cannot read its own output back: the checks that verify a PDF
# or a docx by converting it again need a reader. That is another package of the
# split (or the full binary) next to the one under test; for the full binary and
# for akmesh-docs it is the binary itself (acmesh-1zzk).
# A neighbour must be the same kind of program as the one under test: on Windows
# the lookalike Linux binary next to it is in PATH-style reach and answers, but
# its kill and its pids belong to another world (measured 25.11.2026).
case "${ORIG_BIN:-$BIN}" in
*.exe) NSUF=.exe ;;
*) NSUF= ;;
esac
NBR=$(dirname "${ORIG_BIN:-$BIN}")
READ=$BIN
if ! "$BIN" pdf2md -h >/dev/null 2>&1; then
	for cand in "$NBR/akmesh$NSUF" "$NBR/akmesh-docs$NSUF"; do
		if [ -x "$cand" ] && "$cand" pdf2md -h >/dev/null 2>&1; then
			READ=$cand
			break
		fi
	done
fi
read_doc() {
	"$READ" "$@"
}

# The same in the other direction: a reader binary cannot produce the PDF or the
# EPUB that a reader check wants to read, so the fixture comes from a writer
# next to it - for the full binary and for akmesh-write that is itself.
WRITE=$BIN
if ! "$BIN" md2epub -h >/dev/null 2>&1; then
	for cand in "$NBR/akmesh$NSUF" "$NBR/akmesh-write$NSUF"; do
		if [ -x "$cand" ] && "$cand" md2epub -h >/dev/null 2>&1; then
			WRITE=$cand
			break
		fi
	done
fi
write_doc() {
	"$WRITE" "$@"
}

# And once more for stopping a process: the pid a Windows .exe prints is a
# Windows pid, and only our own kill reaches it from WSL (measured: the server
# kept answering). A binary without kill takes the one next to it.
KILLBIN=$BIN
if "$BIN" kill 999999 2>&1 | grep -q 'unknown command'; then
	for cand in "$NBR/akmesh$NSUF"; do
		if [ -x "$cand" ] && ! "$cand" kill 999999 2>&1 | grep -q 'unknown command'; then
			KILLBIN=$cand
			break
		fi
	done
fi

# A profile without networking lacks curl, wget, ssh and scp; those checks are
# skipped rather than failed, so the same battery serves every build.
if "$BIN" curl -h >/dev/null 2>&1; then HAS_NET=1; else HAS_NET=0; fi

WORK=$(mktemp -d "${TMPDIR:-/tmp}/exttest.XXXXXX") || exit 2
trap 'rm -rf "$WORK"' EXIT
cd "$WORK" || exit 2

# Under WSL the .exe is started through /init, and that keeps the image of a
# path: after a build, running ./akmesh.exe again hands back the old one while a
# copy under another name is already the new one (measured 18.11.2026, same md5,
# different behaviour). So the battery runs on a copy with a fresh path, which
# is the same file.
case "$BIN" in
*.exe) ORIG_BIN=$BIN; cp "$BIN" "$WORK/acmesh-under-test.exe" && BIN="$WORK/acmesh-under-test.exe" && WINDOWS=1 ;;
esac

fails=0
checks=0
skipped=0

# The group filter: a check belongs to the command its name starts with
# (rg-pcre-lookahead -> rg, apk-replaces-file-kept -> apk). Everything else is
# counted as skipped, so a group run says what it did not cover instead of
# pretending the rest passed.
GROUP_NAMES=""
if [ -n "$COMMANDS" ]; then
	GROUP_NAMES=$COMMANDS
	echo "list $GROUP: $(echo $GROUP_NAMES | wc -w | tr -d " ") commands"
elif [ -n "$GROUP" ]; then
	GROUP_NAMES=$(
		"$BIN" __akmesh_group_probe__ 2>&1 | awk -v want="$GROUP" '
			/^ - / { if (cur == want) print $2; next }
			/:$/ { g = $0; sub(/:$/, "", g); split(g, w, " "); cur = tolower(w[1]) }
		'
	)
	if [ -z "$GROUP_NAMES" ]; then
		# A single command name works too: -g rg covers every check whose
		# name starts with rg, which is the unit work actually happens in.
		if "$BIN" __akmesh_group_probe__ 2>&1 | awk '/^ - / { print $2 }' | grep -qx "$GROUP"; then
			GROUP_NAMES=$GROUP
		else
			echo "unknown group or command '$GROUP'; groups: documents, files, system, services, network, shell, other" >&2
			exit 2
		fi
	fi
	echo "group $GROUP: $(echo $GROUP_NAMES | wc -w | tr -d ' ') commands"
fi

# in_group reports whether a check name belongs to the selected block. A case
# pattern list cannot come from a variable (spaces are not separators there), so
# this is a loop; 64 words times 500 checks cost nothing.
in_group() {
	[ -n "$GROUP" ] || return 0
	for want in $GROUP_NAMES; do
		case "$1" in
		"$want" | "$want"-*) return 0 ;;
		esac
		# A short name in the battery stands for the command with the suffix:
		# md2txt-covers md2txt-l, a check author's shorthand.
		case "$want" in
		*-l)
			short=${want%-l}
			case "$1" in "$short"-*) return 0 ;; esac
			;;
		esac
	done
	return 1
}

check() {
	name=$1
	if ! in_group "$name"; then
		skipped=$((skipped + 1))
		return 0
	fi
	want=$2
	got=$3
	checks=$((checks + 1))
	if [ "$want" != "$got" ]; then
		fails=$((fails + 1))
		printf 'FAIL %s\n  want: %s\n  got : %s\n' "$name" "$want" "$got"
	fi
}

checkcode() {
	name=$1
	if ! in_group "$name"; then
		skipped=$((skipped + 1))
		return 0
	fi
	want=$2
	got=$3
	checks=$((checks + 1))
	if [ "$want" != "$got" ]; then
		fails=$((fails + 1))
		printf 'FAIL %s\n  want exit %s, got %s\n' "$name" "$want" "$got"
	fi
}

# text tools
check basename "$(printf 'foo')" "$(run basename /usr/local/bin/foo.txt .txt | tr -d '\r')"
check dirname "/usr/local/bin" "$(run dirname /usr/local/bin/foo.txt | tr -d '\r')"
# cut behaviour lives in Go since acmesh-pfm (internal/cut):
#   -d/-f, -c          -> TestFieldsAndCharacters
#   Reihenfolge, Doppel-> TestSelectionComesOutSorted, TestOverlappingRangesAreOne
#   -f-2, -f2-         -> TestOpenEndedRanges
#   --complement, -s   -> TestComplementKeepsTheRest, TestOnlyDelimitedDropsTheRest
#   -b mit Umlauten    -> TestBytesAndOutputDelimiter
#   Fehlbedienung      -> TestRefusalsFollowGNU, TestFileArgumentAndBadList
check tac "3 2 1" "$(printf '1\n2\n3\n' | run tac | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
check nl-numbered "     1	a" "$(printf 'a\n' | run nl | tr -d '\r')"

# The golden battery replays the recorded reference invocations of the sqlite3
# shell in internal/sqlite3/testdata/cases: stdout, stderr and exit code of all
# 99 cases, compared byte for byte after the documented normalisation.
golden=$("$REPO_DIR/scripts/test-sqlite3-golden.sh" "$BIN" 2>&1 | tail -1)
check sqlite3-golden "cases: 99, failures: 0" "$golden"

# hashing against the system tool when there is one
printf 'hallo\n' > h.txt
if command -v sha256sum >/dev/null 2>&1; then
	ours=$(run sha256sum h.txt | tr -d '\r' | cut -d' ' -f1)
	sys=$(sha256sum h.txt | cut -d' ' -f1)
	check sha256 "$sys" "$ours"
fi

# sed and awk
check sed-sub "erde" "$(printf 'hallo\n' | run sed 's/hallo/erde/' | tr -d '\r')"
check sed-quiet "b" "$(printf 'a\nb\nc\n' | run sed -n '2p' | tr -d '\r')"
check awk-sum "summe 5" "$(printf 'x 2\ny 3\n' | run awk '{s+=$2} END {print "summe",s}' | tr -d '\r')"
check awk-fs "y" "$(printf 'x:y\n' | run awk -F: '{print $2}' | tr -d '\r')"

# silent success: a bad flag must never end with exit 0
# ls is our own command since acmesh-wx6: an unknown flag is an error, and -t
# sorts, which the old u-root command refused with exit 2.
checkcode ls-unknown-flag 2 "$(run ls -Z >/dev/null 2>&1; echo $?)"
check ls-sort-time "neu,alt" "$(lsd=$(mktemp -d); printf x > "$lsd/alt"; printf x > "$lsd/neu"; touch -d '2020-01-01' "$lsd/alt"; run ls -t "$lsd" | tr -d '\r' | tr '\n' ',' | sed 's/,$//')"
check ls-long-has-year "ja" "$(lsd=$(mktemp -d); printf x > "$lsd/alt"; touch -d '2020-01-01' "$lsd/alt"; run ls -l "$lsd" | grep -q ' 2020 ' && echo ja)"
touch xmode
checkcode chmod-plusx 0 "$(run chmod +x xmode >/dev/null 2>&1; echo $?)"
# Windows has no execute bit, so the mode itself is only checked where it exists.
case "$BIN" in
*.exe) ;;
*) check chmod-plusx-bit "yes" "$([ -x xmode ] && echo yes || echo no)" ;;
esac
checkcode chmod-bad-mode 1 "$(run chmod 999 xmode >/dev/null 2>&1; echo $?)"
# GNU says "invalid mode: '999'" plus the hint line; the fork follows GNU.
check chmod-bad-mode-message "ja" "$(run chmod 999 xmode 2>&1 | grep -q "invalid mode: '999'" && echo ja)"
check chmod-try-hint "ja" "$(run chmod 999 xmode 2>&1 | grep -q "Try 'chmod --help'" && echo ja)"
mkdir -p cdir/sub && printf 'z\n' > cdir/sub/f.txt
checkcode chmod-recursive 0 "$(run chmod -R 700 cdir >/dev/null 2>&1; echo $?)"
# Mode bits are only real on unix; Windows keeps its own ACLs behind them.
case "$BIN" in
*.exe) ;;
*) check chmod-recursive-mode "rwx------" "$(run ls -ld cdir/sub | awk '{print $1}' | cut -c2-10)" ;;
esac
case "$BIN" in
*.exe) ;;
*)
	chmod 644 cdir/sub/f.txt 2>/dev/null
	check chmod-verbose "ja" "$(run chmod -v 755 cdir/sub/f.txt 2>&1 | grep -q "changed from 0644 (rw-r--r--) to 0755 (rwxr-xr-x)" && echo ja)"
	;;
esac

# ln: -sf is the spelling every man page uses, and it was refused before
# (acmesh-kf91). Symlinks need a privilege on Windows, so the .exe proves the
# bundled flags with a hard link instead.
mkdir -p lndir && printf x > lndir/eins && printf x > lndir/zwei
case "$BIN" in
*.exe)
	# Real Windows behaviour through interop: the /tmp of this shell is a WSL
	# filesystem where no link can be made, so the .exe proves its flags on the
	# Windows temp directory (%TEMP%), which is NTFS (acmesh-kf91).
	WINTMP=$(/mnt/c/Windows/System32/cmd.exe /c "echo %TEMP%" 2>/dev/null | tr -d '\r')
	if [ -n "$WINTMP" ]; then
		WSLTMP=$(printf '%s' "$WINTMP" | sed 's|\\|/|g; s|^C:|/mnt/c|; s|^D:|/mnt/d|')
		WINLN="$WSLTMP/akmesh-ln-$$"
		CPATH="$(printf '%s' "$WINTMP" | tr '\\' '/')/akmesh-ln-$$"
		rm -rf "$WINLN"; mkdir -p "$WINLN" && printf x > "$WINLN/eins"
		checkcode ln-windows-hardlink 0 "$(run ln -fv "$CPATH/eins" "$CPATH/fest" >/dev/null 2>&1; echo $?)"
		check ln-windows-hardlink-message "ja" "$(run ln -fv "$CPATH/eins" "$CPATH/fest" 2>&1 | grep -q -- '->' && echo ja)"
		# A symlink needs a privilege the shell may not have; what must hold is
		# that the bundle reaches the call: status 0 or 1, never a parser's 2.
		LNST=$(run ln -sf "$CPATH/eins" "$CPATH/verknuepfung" >/dev/null 2>&1; echo $?)
		check ln-windows-symlink-parsed "ja" "$([ "$LNST" != 2 ] && echo ja)"
		rm -rf "$WINLN"
	else
		check ln-windows-symlink-parsed "kein %TEMP% erreichbar" "ja"
	fi
	;;
*)
	checkcode ln-bundled-flags 0 "$(run ln -sf lndir/eins lndir/verknuepfung >/dev/null 2>&1; echo $?)"
	check ln-bundled-target "lndir/eins" "$(run readlink lndir/verknuepfung 2>/dev/null | tr -d '\r')"
	checkcode ln-bundled-replace 0 "$(run ln -sf zwei lndir/verknuepfung >/dev/null 2>&1; echo $?)"
	check ln-bundled-replaced "zwei" "$(run readlink lndir/verknuepfung 2>/dev/null | tr -d '\r')"
	checkcode ln-separate-flags 0 "$(run ln -s -f eins lndir/verknuepfung >/dev/null 2>&1; echo $?)"
	check ln-verbose "lndir/verknuepfung -> lndir/eins" "$(run ln -sfv lndir/eins lndir/verknuepfung 2>&1 | tr -d '\r')"
	;;
esac
checkcode ln-missing-operand 2 "$(run ln >/dev/null 2>&1; echo $?)"
checkcode ln-unknown-flag 2 "$(run ln -Z a b >/dev/null 2>&1; echo $?)"

# wsl-*: the commands that manage the distribution narwal runs its boxes in.
# They live in the narwal module now, reachable as `akmesh narwal wsl-*`; on a
# machine without wsl.exe they must say so instead of failing obscurely.
if command -v wsl.exe >/dev/null 2>&1; then
	checkcode narwal-wsl-list 0 "$(run narwal wsl-list >/dev/null 2>&1; echo $?)"
	check narwal-wsl-list-names "ja" "$(run narwal wsl-list 2>/dev/null | grep -q '[A-Za-z]' && echo ja)"
else
	checkcode narwal-wsl-list-without-wsl 1 "$(run narwal wsl-list >/dev/null 2>&1; echo $?)"
	check narwal-wsl-list-message "ja" "$(run narwal wsl-list 2>&1 | grep -q 'not available' && echo ja)"
fi
checkcode narwal-wsl-init-help 0 "$(run narwal wsl-init --help >/dev/null 2>&1; echo $?)"
checkcode narwal-wsl-delete-help 0 "$(run narwal wsl-delete --help >/dev/null 2>&1; echo $?)"
checkcode narwal-wslconf-help 0 "$(run narwal wslconf --help >/dev/null 2>&1; echo $?)"
rm -rf cdir
# cp und tar laufen in Go seit acmesh-qiz (internal/tools/files_test.go):
#   -a, verschachtelt        -> TestCpArchiveCopiesTheTree
#   -t                       -> TestCpTargetDirectory
#   -n                       -> TestCpNoClobber
#   -czf, -tzf, -tf          -> TestTarCreateAndList
#   --exclude                -> TestTarExclude
#   -xzf -C --strip-components -> TestTarExtractStripComponents
#   -cf -C                   -> TestTarCreateFromDirectory
#   -cjf abgelehnt           -> TestTarRefusesBzip2
#   diff und patch           -> TestDiffAndPatchRoundTrip
# Was bleibt: die Rechte nach "cp -a" gelten nur auf dem echten Ziel.
mkdir -p cpsrc/sub && printf 'a\n' > cpsrc/a.txt && printf 'b\n' > cpsrc/sub/b.txt
chmod 640 cpsrc/a.txt 2>/dev/null
run cp -a cpsrc cpdst >/dev/null 2>&1
case "$BIN" in
*.exe) ;;
*) check cp-archive-mode "640" "$(run stat -c %a cpdst/a.txt 2>/dev/null | tr -d '\r')" ;;
esac
rm -rf cpsrc cpdst

# sha256sum -c: the check form scripts use to verify a download
printf 'hallo\n' > sumfile.txt
run sha256sum sumfile.txt > sums.txt
check sums-check-ok "sumfile.txt: OK" "$(run sha256sum -c sums.txt 2>/dev/null | tr -d '\r')"
checkcode sums-check-exit 0 "$(run sha256sum -c sums.txt >/dev/null 2>&1; echo $?)"
printf '%s  sumfile.txt\n' "0000000000000000000000000000000000000000000000000000000000000000" > sums-bad.txt
check sums-check-failed "sumfile.txt: FAILED" "$(run sha256sum -c sums-bad.txt 2>/dev/null | tr -d '\r')"
checkcode sums-check-failed-exit 1 "$(run sha256sum -c sums-bad.txt >/dev/null 2>&1; echo $?)"
rm -f sumfile.txt sums.txt sums-bad.txt

# hexdump -C, base64 -w, wc -m, tr -sc/-cd and touch -t are the individual
# switches; each check guards one spelling an agent writes.
printf 'AB' > small.bin
check hexdump-canonical "ja" "$(run hexdump -C small.bin | grep -q '41 42' && echo ja)"
check hexdump-ascii "|AB|" "$(run hexdump -C small.bin | sed -n 's/.*\(|AB|\).*/\1/p' | tr -d '\r')"
check hexdump-final-offset "00000002" "$(run hexdump -C small.bin | tail -1 | tr -d '\r')"
# base64 behaviour lives in Go since acmesh-pfm (internal/forked/base64):
#   -w0, -w4, --wrap=8      -> TestWrapWidth, TestWrapWidths, TestWrapArgumentErrors
#   -d mit kaputter Eingabe -> TestDecodeRejectsGarbage, TestDecodeWithoutPaddingKeepsTheLastBlock
#   -i                      -> TestIgnoreGarbage, TestIgnoreGarbageWithABadLength
#   Datei, "--", Fehlbedienung -> TestFileAndDashArguments, TestRefusalsFollowGNU
printf 'abc\n' > wct.txt
# wc behaviour lives in Go since acmesh-795 (internal/forked/wc):
#   -m gegen -c mit Umlauten -> TestUmlautsAreCharactersNotBytes
#   -l -w -c, Vorgabe         -> TestLinesWordsBytes, TestDefaultCountsLinesWordsBytes
#   Summenzeile               -> TestTotalLineForSeveralFiles
#   --files0-from             -> TestFiles0From, TestFiles0FromWithoutAValueAndAMissingList
#   fehlende Datei            -> TestMissingFileIsNamedAndOne
# tr behaviour lives in Go since acmesh-49y (internal/forked/tr):
#   a-z A-Z, Bereiche        -> TestRanges, TestUnequalSetsRepeatTheLast
#   -cd, -C                  -> TestComplement, TestDeleteAndComplement, TestComplementWithAClassTranslates
#   -s                       -> TestSqueeze, TestSqueezeWithTwoSets, TestSqueezeAloneAndClassErrors
#   Klassen                  -> TestClassesAreASCII (ASCII wie GNU, nicht Unicode)
#   Escapes, Operandenfehler -> TestEscapesInSets, TestOperandErrorsFollowGNU
printf 'x' > tstamp.txt
checkcode touch-stamp 0 "$(run touch -t 202001020304 tstamp.txt >/dev/null 2>&1; echo $?)"
case "$BIN" in
*.exe) ;;
*) check touch-stamp-year "2020" "$(run stat -c %y tstamp.txt 2>/dev/null | cut -c1-4)" ;;
esac
checkcode touch-date 0 "$(run touch -d '2020-01-02 03:04:05' tstamp.txt >/dev/null 2>&1; echo $?)"
rm -f small.bin wct.txt tstamp.txt long.txt

# xargs starts a real program, so the command is the binary itself: echo and
# false are builtins on Windows and cannot be started.
check xargs-replace "[a]" "$(printf 'a\n' | run xargs -I{} "$BIN" echo '[{}]' | tr -d '\r')"
check xargs-chunk "1 2" "$(printf '1\n2\n' | run xargs -n 2 "$BIN" echo | tr -d '\r')"
check xargs-no-run-empty "" "$(printf '' | run xargs -r "$BIN" echo | tr -d '\r\n')"
checkcode xargs-child-fails 123 "$(printf 'x\n' | run xargs "$BIN" false >/dev/null 2>&1; echo $?)"

# stat, sync, hostname, policy: the four that had no test at all (acmesh-nyu)
printf 'sechs\n' > statme.txt
chmod 644 statme.txt
# stat -c %s, -c %n, fehlende Datei und kein Operand sind Go-Tests seit
# acmesh-j4f (TestCountedFieldsAndOperandErrors). stat-mode bleibt: die Rechte
# gelten nur auf dem echten Ziel.
case "$BIN" in
*.exe) ;;
*) check stat-mode "644" "$(run stat -c '%a' statme.txt | tr -d '\r')" ;;
esac
checkcode sync-file 0 "$(run sync statme.txt >/dev/null 2>&1; echo $?)"
checkcode sync-missing 1 "$(run sync /nicht/vorhanden >/dev/null 2>&1; echo $?)"
check hostname-present "ja" "$(run hostname 2>/dev/null | grep -q . && echo ja)"
checkcode hostname-set-refused 2 "$(run hostname neuer-name >/dev/null 2>&1; echo $?)"
checkcode policy-unrestricted 1 "$(run policy >/dev/null 2>&1; echo $?)"
check policy-check-allowed "ja" "$(run policy --check statme.txt 2>/dev/null | grep -q '^allowed: ' && echo ja)"
checkcode policy-unknown 2 "$(run policy --quatsch >/dev/null 2>&1; echo $?)"

# narwal: the CLI surface of the container side. A real pull needs a registry,
# so the end-to-end part runs only with NARWAL_TEST_NET=1 and is recorded in
# docs/measurements.md; everything above it works offline.
case "$BIN" in
*.exe) ;;
*)
	NWROOT=$(mktemp -d)
	export NARWAL_ROOT="$NWROOT"
	check narwal-help "ja" "$(run narwal --help 2>/dev/null | grep -q 'narwal COMMAND' && echo ja)"
	checkcode narwal-version 0 "$(run narwal version >/dev/null 2>&1; echo $?)"
	checkcode narwal-pull-noarg 2 "$(run narwal pull >/dev/null 2>&1; echo $?)"
	checkcode narwal-run-noimage 2 "$(run narwal run >/dev/null 2>&1; echo $?)"
	checkcode narwal-unknown-sub 2 "$(run narwal quatsch >/dev/null 2>&1; echo $?)"
	# docker prints a header row even with no boxes, so emptiness is checked on
	# the JSON view, where an empty store really is empty output.
	check narwal-ps-empty "" "$(run narwal ps --format json 2>/dev/null | tr -d '\r\n')"
	checkcode narwal-stop-unknown 1 "$(run narwal stop gibtsnicht >/dev/null 2>&1; echo $?)"
	check narwal-union-refused "ja" "$(run narwal run -v /tmp:/x:rw alpine 2>&1 | grep -q 'ro or nothing' && echo ja)"
	# The embedded narwal names its own number and its host, instead of borrowing
	# akmesh' number or saying "dev" (acmesh-fcx7). Which tag that is changes
	# with the checkout, so the shape is checked, not a fixed string.
	narwal_json=$(run narwal version --format json 2>/dev/null)
	check narwal-version-own "vX.Y.Z" "$(printf '%s' "$narwal_json" | python3 -c '
import json, re, sys
v = json.load(sys.stdin)["Client"]["Version"]
print("vX.Y.Z" if re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(\+[0-9]+)?", v) else v)
' 2>/dev/null)"
	check narwal-version-host "akmesh" "$(printf '%s' "$narwal_json" | python3 -c '
import json, sys
h = json.load(sys.stdin)["Client"].get("Host", "")
print(h.split()[0] if h else "")
' 2>/dev/null)"
	check narwal-ps-json-empty "" "$(run narwal ps --format json 2>/dev/null | tr -d '\r\n')"
	# What the tool cannot do is refused, not silently downgraded. The net
	# modes are the live contract from acmesh-f6iy, which is still open:
	# until boxnet is built, anything but none/host is exit 2 with a sentence
	# naming what is allowed.
	check narwal-net-unsupported-msg "ja" "$(run narwal run --net quatsch alpine 2>&1 | grep -q 'none, host, boxnet or pasta' && echo ja)"
	checkcode narwal-net-unsupported 2 "$(run narwal run --net quatsch alpine >/dev/null 2>&1; echo $?)"
	# pasta publishes ports since it configures the guest itself (--config-net, the
	# way podman does it); the old refusal is gone and must not come back.
	check narwal-pasta-port-angenommen "ja" "$(run narwal run --net pasta -p 18140:80 alpine true 2>&1 | grep -q 'does not work with --net pasta' && echo nein || echo ja)"
	check narwal-help-nennt-pasta "ja" "$(run narwal run --help 2>&1 | grep -q 'boxnet|pasta' && echo ja)"
	check narwal-help-nennt-publish "ja" "$(run narwal run --help 2>&1 | grep -q 'publish a port' && echo ja)"
	# build: the parser refuses what it does not understand, and a Dockerfile
	# without FROM is not a Dockerfile. The real build needs the alpine image in
	# the store, so it only runs when that is there.
	check narwal-build-hilfe "ja" "$(run narwal build --help 2>&1 | grep -q 'build \[-t NAME\]' && echo ja)"
	checkcode narwal-build-ohne-from 1 "$(printf 'RUN true\n' >"$TMPDIR/akmesh-bat-no-from"; run narwal build -f "$TMPDIR/akmesh-bat-no-from" -t akmesh-bat:1 . >/dev/null 2>&1; echo $?)"
	check narwal-build-unbekannt "ja" "$(printf 'FROM alpine\nFOO bar\n' >"$TMPDIR/akmesh-bat-unknown"; run narwal build -f "$TMPDIR/akmesh-bat-unknown" -t akmesh-bat:1 . 2>&1 | grep -q 'unknown instruction FOO' && echo ja)"
	if run narwal images 2>/dev/null | grep -q '^alpine'; then
		BATCTX="$TMPDIR/akmesh-bat-ctx"
		rm -rf "$BATCTX"; mkdir -p "$BATCTX"
		printf 'FROM alpine\nRUN echo gebaut > /marke.txt\nCMD ["cat","/marke.txt"]\n' >"$BATCTX/Dockerfile"
		check narwal-build-baut "ja" "$( (cd "$BATCTX" && timeout 300 $BIN narwal build -t akmesh-bat:built . >/dev/null 2>&1) && echo ja || echo nein)"
		check narwal-build-laeuft "gebaut" "$(timeout 60 $BIN narwal run --rm akmesh-bat:built 2>/dev/null | tr -d '\r' | head -1)"
		check narwal-build-rmi "ja" "$($BIN narwal rmi akmesh-bat:built >/dev/null 2>&1 && echo ja || echo nein)"
		# Multi-stage: the build stage disappears, COPY --from brings its file over.
		printf 'FROM alpine AS bau\nRUN echo stufe > /marke.txt\nFROM alpine\nCOPY --from=bau /marke.txt /marke.txt\nCMD ["cat","/marke.txt"]\n' >"$BATCTX/Dockerfile.ms"
		check narwal-build-multistage-baut "ja" "$( (cd "$BATCTX" && timeout 300 $BIN narwal build -f Dockerfile.ms -t akmesh-bat:ms . >/dev/null 2>&1) && echo ja || echo nein)"
		check narwal-build-multistage-laeuft "stufe" "$(timeout 60 $BIN narwal run --rm akmesh-bat:ms 2>/dev/null | tr -d '\r' | head -1)"
		$BIN narwal rmi akmesh-bat:ms >/dev/null 2>&1
		# .dockerignore: what COPY * may see is decided before the copy. The
		# check writes a secret and a .git directory into the context and asks
		# the built image whether they are there - the point is the secret, not
		# the size.
		DI="$BATCTX/di"
		rm -rf "$DI"; mkdir -p "$DI/.git"
		echo GEHEIM=token >"$DI/.env"
		echo ref >"$DI/.git/HEAD"
		echo hallo >"$DI/app.txt"
		printf '.env\n.git\n' >"$DI/.dockerignore"
		printf 'FROM alpine\nCOPY * /app/\nCMD ["ls","-a","/app"]\n' >"$DI/Dockerfile"
		check narwal-build-dockerignore-baut "ja" "$( (cd "$DI" && timeout 300 $BIN narwal build -t akmesh-bat:di . >/dev/null 2>&1) && echo ja || echo nein)"
		check narwal-build-dockerignore-haelt-geheim "ja" "$(timeout 60 $BIN narwal run --rm akmesh-bat:di 2>/dev/null | tr -d '\r' | grep -qx 'app.txt' && echo ja)"
		check narwal-build-dockerignore-absage "ja" "$(printf 'FROM alpine\nCOPY .env /app/.env\n' >"$DI/Dockerfile.env"; (cd "$DI" && timeout 120 $BIN narwal build -f Dockerfile.env -t akmesh-bat:di2 . 2>&1) | grep -q 'excluded by .dockerignore' && echo ja)"
		# Build cache: the second build of the same Dockerfile must say CACHED,
		# and --no-cache must never. The RUN text carries the shell's PID, so the
		# first build is a miss even when the cache still holds older entries.
		printf 'FROM alpine\nRUN echo bat%s > /marke.txt\nCMD ["cat","/marke.txt"]\n' "$$" >"$BATCTX/Dockerfile.cache"
		( cd "$BATCTX" && timeout 300 $BIN narwal build -f Dockerfile.cache -t akmesh-bat:cache . >/dev/null 2>&1 )
		check narwal-build-cache-trifft "ja" "$( (cd "$BATCTX" && timeout 300 $BIN narwal build -f Dockerfile.cache -t akmesh-bat:cache2 . 2>&1) | grep -q -- '--> Using cache' && echo ja)"
		check narwal-build-cache-aus "ja" "$( (cd "$BATCTX" && timeout 300 $BIN narwal build --no-cache -f Dockerfile.cache -t akmesh-bat:cache3 . 2>&1) | grep -q -- '--> Using cache' || echo ja)"
		$BIN narwal rmi akmesh-bat:cache akmesh-bat:cache2 akmesh-bat:cache3 >/dev/null 2>&1
		# Dockerfile forms an agent writes: RUN in exec form, the old
		# "ENV NAME value" spelling, and --target naming a stage that is not there.
		printf 'FROM alpine\nENV GRUSS   hallo welt\nRUN ["/bin/sh","-c","echo $GRUSS > /g.txt"]\nCMD ["cat","/g.txt"]\n' >"$BATCTX/Dockerfile.forms"
		check narwal-build-exec-und-env "ja" "$( (cd "$BATCTX" && timeout 300 $BIN narwal build -f Dockerfile.forms -t akmesh-bat:forms . >/dev/null 2>&1 && timeout 60 $BIN narwal run --rm akmesh-bat:forms 2>/dev/null | grep -q 'hallo welt') && echo ja)"
		$BIN narwal rmi akmesh-bat:forms >/dev/null 2>&1
		printf 'FROM alpine AS a\nRUN true\n' >"$BATCTX/Dockerfile.tgt"
		check narwal-build-target-unbekannt "ja" "$( (cd "$BATCTX" && timeout 120 $BIN narwal build --target nix -f Dockerfile.tgt -t akmesh-bat:tgt . 2>&1) | grep -q 'no stage of that name' && echo ja)"
		# compose config: a good file is understood, an unknown key is refused.
		CP="$BATCTX/cp"
		rm -rf "$CP"; mkdir -p "$CP"
		printf 'services:\n  web:\n    image: alpine\n    command: [\"true\"]\n    ports: [\"18080:80\"]\n' >"$CP/compose.yaml"
		check narwal-compose-config "ja" "$( (cd "$CP" && $BIN narwal compose config 2>&1) | grep -q '18080:80' && echo ja)"
		printf 'services:\n  web:\n    image: alpine\n    irgendwas: 1\n' >"$CP/bad.yaml"
		check narwal-compose-unbekannt "ja" "$( (cd "$CP" && $BIN narwal compose -f bad.yaml config 2>&1) | grep -q 'irgendwas' && echo ja)"
		check narwal-compose-up-ohne-d "ja" "$( (cd "$CP" && $BIN narwal compose up 2>&1) | grep -q 'use -d' && echo ja)"

		$BIN narwal rmi akmesh-bat:di >/dev/null 2>&1
	fi
	# A detached run must return at once even when the caller pipes its output;
	# a forwarder that kept the caller's stderr open made the pipeline hang
	# (measured 04.12.2026).
	check narwal-detach-pipe-endet "ja" "$(timeout 25 sh -c "$BIN narwal run -d --rm --name akmesh-bat-pipe alpine true 2>&1 | cat >/dev/null" && echo ja || echo nein)"
	checkcode narwal-tag-noarg 2 "$(run narwal tag >/dev/null 2>&1; echo $?)"
	checkcode narwal-inspect-noarg 2 "$(run narwal inspect >/dev/null 2>&1; echo $?)"
	checkcode narwal-start-noarg 2 "$(run narwal start >/dev/null 2>&1; echo $?)"
	checkcode narwal-save-noarg 2 "$(run narwal save >/dev/null 2>&1; echo $?)"
	checkcode narwal-inspect-unknown-offline 1 "$(run narwal inspect gibtsnicht >/dev/null 2>&1; echo $?)"
	checkcode narwal-network-ls 0 "$(run narwal network ls >/dev/null 2>&1; echo $?)"
	checkcode narwal-network-bad-subnet 2 "$(run narwal network create batx --subnet quatsch >/dev/null 2>&1; echo $?)"
	checkcode narwal-netinit-badflag 2 "$(run narwal net-init --quatsch >/dev/null 2>&1; echo $?)"
	checkcode narwal-publish-needs-boxnet 2 "$(run narwal run -p 18099:80 alpine:3.20 >/dev/null 2>&1; echo $?)"
	check narwal-publish-needs-boxnet-msg "ja" "$(run narwal run -p 18099:80 alpine:3.20 2>&1 | grep -q 'needs --net boxnet' && echo ja)"
	if [ "${NARWAL_TEST_NET:-0}" = 1 ]; then
		check narwal-net-echo "hallo" "$(run narwal run --rm alpine:3.20 /bin/echo hallo 2>/dev/null | tr -d '\r')"
		check narwal-net-hostname "probe" "$(run narwal run --rm --hostname probe alpine:3.20 /bin/sh -c hostname 2>/dev/null | tr -d '\r')"
		run narwal run -d --name batnet alpine:3.20 /bin/sh -c 'sleep 5' >/dev/null 2>&1
		check narwal-net-ps "ja" "$(run narwal ps 2>/dev/null | grep -q 'batnet' && echo ja)"
		run narwal stop batnet >/dev/null 2>&1
		# cp in both directions and as a tar stream
		run narwal run -d --name batcp alpine:3.20 /bin/sh -c 'echo drin > /tmp/drin; sleep 5' >/dev/null 2>&1
		sleep 1
		check narwal-cp-out "drin" "$(run narwal cp batcp:/tmp/drin - 2>/dev/null | tar xO 2>/dev/null | tr -d '\r')"
		printf 'rein\n' > "$NWROOT/in.txt"
		run narwal cp "$NWROOT/in.txt" batcp:/tmp/rein.txt >/dev/null 2>&1
		check narwal-cp-in "rein" "$(run narwal cp batcp:/tmp/rein.txt - 2>/dev/null | tar xO 2>/dev/null | tr -d '\r')"
		check narwal-cp-list "ja" "$(run narwal cp batcp:/tmp - 2>/dev/null | tar t 2>/dev/null | grep -q 'drin' && echo ja)"
		# exec inside the running box
		check narwal-exec "drin" "$(run narwal exec batcp cat /tmp/drin 2>/dev/null | tr -d '\r\n')"
		checkcode narwal-exec-code 9 "$(run narwal exec batcp /bin/sh -c 'exit 9' >/dev/null 2>&1; echo $?)"
		checkcode narwal-exec-unknown 1 "$(run narwal exec gibtsnicht true >/dev/null 2>&1; echo $?)"
		# save and load round trip in a second store
		nw2=$(mktemp -d)
		run narwal save alpine:3.20 -o "$NWROOT/save.tar" >/dev/null 2>&1
		check narwal-save-size "ja" "$([ -s "$NWROOT/save.tar" ] && echo ja)"
		NARWAL_ROOT="$nw2" run narwal load -i "$NWROOT/save.tar" >/dev/null 2>&1
		check narwal-load-run "3.20" "$(NARWAL_ROOT="$nw2" run narwal run --rm alpine:3.20 cat /etc/alpine-release 2>/dev/null | tr -d '\r' | cut -d. -f1-2)"
		checkcode narwal-load-bad 1 "$(printf 'x\n' > "$NWROOT/bad.tar"; run narwal load -i "$NWROOT/bad.tar" >/dev/null 2>&1; echo $?)"
		rm -rf "$nw2"
		# tag, inspect, start
		run narwal tag alpine:3.20 bat/alias:1 >/dev/null 2>&1
		check narwal-tag-json "bat/alias" "$(run narwal images --format json 2>/dev/null | grep -o 'bat/alias' | head -1)"
		check narwal-tag-run "ok" "$(run narwal run --rm bat/alias:1 /bin/echo ok 2>/dev/null | tr -d '\r\n')"
		check narwal-inspect-json "running" "$(run narwal inspect batcp 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
		run narwal stop batcp >/dev/null 2>&1; sleep 1
		check narwal-inspect-exited "exited" "$(run narwal inspect batcp 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
		run narwal start batcp >/dev/null 2>&1; sleep 1
		check narwal-start "running" "$(run narwal inspect batcp 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
		checkcode narwal-start-running 1 "$(run narwal start batcp >/dev/null 2>&1; echo $?)"
		checkcode narwal-inspect-unknown 1 "$(run narwal inspect gibtsnicht >/dev/null 2>&1; echo $?)"
		# after a tag there are two names for one image, so look for the name
		# instead of assuming which line comes first
		check narwal-images-json "alpine" "$(run narwal images --format json 2>/dev/null | python3 -c 'import sys,json
for line in sys.stdin:
    line=line.strip()
    if line and json.loads(line)["Repository"]=="alpine": print("alpine")' 2>/dev/null)"
		check narwal-ps-all "ja" "$(run narwal ps --all --format json 2>/dev/null | python3 -c 'import sys,json;print("ja" if "batcp" in sys.stdin.read() else "nein")' 2>/dev/null)"
		run narwal stop batcp >/dev/null 2>&1
	fi
	unset NARWAL_ROOT
	rm -rf "$NWROOT"
	;;
esac

# echo, pwd, true, false: the GNU echo semantics, not u-root's
check echo-plain "a b" "$(run echo a b | tr -d '\r')"
check echo-backslash 'a\nb' "$(run echo 'a\nb' | tr -d '\r')"
check echo-escape-lines 2 "$(run echo -e 'a\nb' | tr -d '\r' | wc -l | tr -d ' ')"
check echo-no-newline "x" "$(run echo -n x | tr -d '\r')"
# pwd: the Windows binary prints a UNC path, so compare the last component.
check pwd-here "$(basename "$PWD")" "$(run pwd | tr -d '\r' | sed 's|.*[/\\]||')"
checkcode true-exit 0 "$(run true; echo $?)"
checkcode false-exit 1 "$(run false; echo $?)"

# sort and shuf: our own code since 2026-11-18, checked against GNU's order
check sort-default "a b c" "$(printf 'c\na\nb\n' | run sort | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
check sort-numeric "1 2 10" "$(printf '10\n2\n1\n' | run sort -n | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
check sort-key "c 1|b 2|a 10" "$(printf 'b 2\na 10\nc 1\n' | run sort -t' ' -k2,2n | tr -d '\r' | tr '\n' '|' | sed 's/ $//;s/|$//')"
check sort-version "v1.2.3 v1.9 v1.10" "$(printf 'v1.10\nv1.9\nv1.2.3\n' | run sort -V | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
# -h is the case the Go test could not fail on: without SI suffixes it equals -n
# (acmesh-k7t). Order checked against GNU coreutils 9.7.
check sort-human "500 1K 2M" "$(printf '2M\n1K\n500\n' | run sort -h | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
check sort-unique "1 2" "$(printf '2\n1\n2\n' | run sort -u | tr -d '\r' | tr '\n' ' ' | sed 's/ $//')"
checkcode sort-disorder 1 "$(printf 'b\na\n' | run sort -c >/dev/null 2>&1; echo $?)"
checkcode sort-unknown-flag 2 "$(run sort --bogus >/dev/null 2>&1; echo $?)"
check shuf-count 2 "$(printf 'a\nb\nc\nd\n' | run shuf -n 2 | tr -d '\r' | sed '/^$/d' | wc -l | tr -d ' ')"
check shuf-range "1 2 3" "$(run shuf -i 1-3 | tr -d '\r' | sort | tr '\n' ' ' | sed 's/ $//')"

# diff und patch: der Rundlauf ist TestDiffAndPatchRoundTrip (acmesh-qiz), samt
# Kopfzeile, Anwenden ueber stdin und Inhalt danach.

# find and grep are forked u-root commands: the agent spellings are the point.
# The behaviour checks live in Go since acmesh-qz2 (internal/forked/find):
#   optional start path, "./" prefix   -> TestStartPathIsOptional
#   -maxdepth, -mindepth               -> TestMaxDepthReportsTheBoundaryDirectory, TestMindepth
#   -name, -path, -regex, -type, -mode -> TestNameTakesAGlob, TestPathMatchesTheWholePath,
#                                         TestRegexMatchesTheWholePath, TestTypeDirectorySelectsDirectories
#   -not, -print, -print0              -> TestNotAndType, TestExplicitPrintIsTheDefault, TestPrint0EndsEveryNameWithNUL
#   symlink not followed               -> TestSymlinkIsListedButNotFollowed
#   parse errors, walk error           -> TestPredicateErrorsAreUsageErrors, TestWalkErrorIsNotSuccess
# What stays: -exec spawning the built binary itself, which is the per-target case.
mkdir -p fdir/sub && printf 'x\n' > fdir/a.txt && printf 'y\n' > fdir/sub/b.txt
check find-exec "a.txt" "$(cd fdir && run find . -maxdepth 1 -name 'a.txt' -exec "$BIN" echo {} \; | tr -d '\r' | sed 's|^\./||')"
# Ausdrucksbaum, Aktionen und Fehlerfaelle (acmesh-x7f, acmesh-kgi):
#   -o, Klammern, !              -> TestOrAndParentheses, TestNotAndEmpty
#   -printf, -delete             -> TestPrintfAndDelete
#   Exit 2 auf kaputten Ausdruck -> TestBrokenExpressionIsUsageError
# Nur der Aufruf am gebauten Binary bleibt hier: die Klammern sind Shell-Sache.
check find-or "$(cd fdir && run find . -maxdepth 1 -name 'a.txt' -o -name 'zzz' | tr -d '\r' | sort | tr '\n' ' ')" "./a.txt "
check find-not-dirs "$(cd fdir && run find . -maxdepth 1 ! -type d | tr -d '\r' | grep -c 'a.txt')" "1"
check find-delete "$(cd fdir && cp a.txt gone.txt && run find . -maxdepth 1 -name 'gone.txt' -delete; printf '%s' "$?")" "0"
check find-delete-gone "weg" "$(if [ -e fdir/gone.txt ]; then echo da; else echo weg; fi)"
check find-broken-expr "$(cd fdir && run find . -name 2>/dev/null; printf '%s' "$?")" "2"
check find-unknown-predicate "$(cd fdir && run find . -bogus x 2>/dev/null; printf '%s' "$?")" "2"
# df-Kopfzeile (acmesh-jag): GNU nennt die Spalte bei -h "Size", sonst nach der
# Einheit, und "Avail" nur bei -h; die Zahlen stehen rechtsbuendig.
# diff -u setzt den Zeitstempel hinter den Namen (acmesh-5ug), sonst findet
# patch -p0 die Datei nur mit -i.
printf 'a\n' > dgu1.txt && printf 'b\n' > dgu2.txt
check diff-u-header-stamp "$(run diff -u dgu1.txt dgu2.txt | tr -d '\r' | sed -n 1p | grep -c 'dgu1.txt	[0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\} [0-9]\{2\}:[0-9]\{2\}:[0-9]\{2\}\.[0-9]\{9\} [+-][0-9]\{4\}')" "1"
# sed -z (acmesh-d9e): NUL-getrennte Saetze rein und raus.
printf 'a.txt\000b c.txt\000d.txt\000' > z.nul
# tail -z und Fehlermeldungen ohne Zeitstempel (acmesh-bmr).
check tail-zero "$(printf 'a\000b\000c\000d\000' > t4.nul; run tail -z -n2 t4.nul | od -c | head -1 | tr -d '\r')" "0000000   c  \\0   d  \\0"
check tail-zero-in-head "$(printf 'a\000b\000c\000' > t4.nul; run tail -z -n1 t4.nul | od -c | head -1 | tr -d '\r')" "0000000   c  \\0"
check tail-bad-option "$(run tail -Y 2>&1 | tr -d '\r')" "tail: invalid option -- 'Y'"
# cat: GNU's sentence, and the file after a bad one is still copied (acmesh-2rl).
check cat-continues "$(printf 'hi\n' > cm.txt; run cat nofile cm.txt 2>/dev/null | tr -d '\r')" "hi"
check cat-status-after-error "$(printf 'hi\n' > cm.txt; run cat nofile cm.txt >/dev/null 2>&1; echo $?)" "1"
# The text after the colon is the system's own, German on this Windows, so the
# sentence is only compared where GNU's English is the reference.
if [ -z "$WINDOWS" ]; then
check cat-missing "$(run cat nofile 2>&1 | tr -d '\r')" "cat: nofile: No such file or directory"
check tail-missing-file "$(run tail nofile.txt 2>&1 | tr -d '\r')" "tail: cannot open 'nofile.txt' for reading: No such file or directory"
fi
# awk nennt eine unbekannte Funktion wie mawk (acmesh-3xs).
check awk-undefined-function "$(run awk 'BEGIN{x = xor(1,2)}' 2>&1 | tr -d '\r')" "awk: function xor never defined"
# nl, tac und seq gegen GNU (acmesh-efg). The two fixtures are made here because
# the head block further down creates them again.
printf 'a\nb\nc\nd\ne\n' > h1.txt
printf 'b:2:z\nA:1:y\na:3:x\nc:10:w\n' > c1.txt
check nl-default "$(run nl h1.txt | tr -d '\r' | tr '\t\n' '||')" "     1|a|     2|b|     3|c|     4|d|     5|e|"
check nl-all "$(printf 'x\n\ny\n' > h2b.txt; run nl -ba h2b.txt | tr -d '\r' | tr '\t\n' '||')" "     1|x|     2||     3|y|"
check nl-format "$(run nl -n rz -w 3 h1.txt | tr -d '\r' | sed -n 1p | tr '\t' '|')" "001|a"
check nl-sep "$(run nl -s = -w 4 h1.txt | tr -d '\r' | sed -n 1p)" "   1=a"
check nl-start "$(run nl -v 5 -i 2 h1.txt | tr -d '\r' | sed -n 1,2p | tr '\t\n' '||')" "     5|a|     7|b|"
check tac-lines "$(run tac h1.txt | tr -d '\r' | tr '\n' '|')" "e|d|c|b|a|"
# Own fixture: an earlier block writes c1.txt with other content, so a shared
# file would make this check depend on the order of the battery.
check tac-sep "$(printf 'a:b\nc:d\n' > tq.txt; run tac -s : tq.txt | tr -d '\r' | tr '\n' '|')" "d|b|c:a:"
check tac-before "$(printf 'a\nb\nc\n' | run tac -b | od -c | head -1 | tr -d '\r')" "0000000  \\n  \\n   c  \\n   b   a"
check seq-basic "$(run seq 3 | tr -d '\r' | tr '\n' ' ')" "1 2 3 "
check seq-step "$(run seq 1 2 7 | tr -d '\r' | tr '\n' ' ')" "1 3 5 7 "
check seq-decimals "$(run seq 1.0 3 | tr -d '\r' | tr '\n' ' ')" "1.0 2.0 3.0 "
check seq-width "$(run seq -w 8 10 | tr -d '\r' | tr '\n' ' ')" "08 09 10 "
check seq-sep "$(run seq -s, 3 | tr -d '\r')" "1,2,3"
check seq-format "$(run seq -f 'x%02g' 3 | tr -d '\r' | tr '\n' ' ')" "x01 x02 x03 "
# tr und od gegen GNU (acmesh-3qy, acmesh-bly, acmesh-4b7).
check tr-octal-nul "$(printf 'x\000y\n' | run tr '\0' '@' | od -c | head -1)" "0000000   x   @   y  \\n"
check tr-delete-nul "$(printf 'x\000y\n' | run tr -d '\0' | od -c | head -1)" "0000000   x   y  \\n"
check tr-octal-101 "$(printf 'A\n' | run tr '\101' 'Z')" "Z"
check tr-two-classes "$(printf 'A1b\n' | run tr '[:upper:][:digit:]' 'a')" "aab"
check tr-class-range "$(printf 'abc\n' | run tr 'a-c' 'x-z')" "xyz"
check od-c "$(printf 'a\n' > o1.bin; run od -c o1.bin | tr -d '\r' | tr '\n' '|')" "0000000   a  \\n|0000002|"
check od-b "$(printf 'a\n' > o1.bin; run od -b o1.bin | tr -d '\r' | sed -n 1p)" "0000000 141 012"
check od-x "$(printf 'a\n' > o1.bin; run od -x o1.bin | tr -d '\r' | sed -n 1p)" "0000000 0a61"
check od-u1 "$(printf 'a\n' > o1.bin; run od -t u1 o1.bin | tr -d '\r' | sed -n 1p)" "0000000  97  10"
check od-An "$(printf 'a\n' > o1.bin; run od -An -tc o1.bin | tr -d '\r' | sed -n 1p)" "   a  \\n"
check od-Ax "$(printf 'a\n' > o1.bin; run od -A x -c o1.bin | tr -d '\r' | tail -1)" "000002"
check od-N "$(printf 'abc\n' > o2.bin; run od -c -N 2 o2.bin | tr -d '\r' | sed -n 1p)" "0000000   a   b"
# head und tail, Grenzfaelle (acmesh-fqj).
printf 'a\nb\nc\nd\ne\n' > h1.txt
printf 'x\ny' > h2.txt
printf 'a.txt\000b c.txt\000d.txt\000' > h3.nul
check head-last-nonl "$(run head -n 2 h2.txt | od -c | head -1)" "0000000   x  \\n   y"
check head-minus-one "$(run head -n -1 h1.txt | tr -d '\r' | tr '\n' '|')" "a|b|c|d|"
check head-minus-bytes "$(run head -c -3 h1.txt | tr -d '\r' | tr '\n' '|')" "a|b|c|d"
check head-zero "$(run head -n0 h1.txt | wc -c | tr -d ' ')" "0"
check head-old-form "$(run head -2 h1.txt | tr -d '\r' | tr '\n' '|')" "a|b|"
check head-zero-term "$(run head -z -n1 h3.nul | tr '\0' '|')" "a.txt|"
check head-header "$(run head -q -n1 h1.txt h2.txt | tr -d '\r' | tr '\n' '|')" "a|x|"
check head-header-name "$(run head -n1 h1.txt h2.txt | head -1 | tr -d '\r')" "==> h1.txt <=="
check tail-plus-two "$(run tail -n +2 h1.txt | tr -d '\r' | tr '\n' '|')" "b|c|d|e|"
check tail-last-nonl "$(run tail -n 1 h2.txt | od -c | head -1)" "0000000   y"
check tail-minus-bytes "$(run tail -c +3 h1.txt | tr -d '\r' | head -c 2)" "b"
check tail-more-than-lines "$(run tail -n 99 h1.txt | tr -d '\r' | tr '\n' '|')" "a|b|c|d|e|"
# awk gegen mawk 1.3.4 (acmesh-722).
printf 'b:2:z\nA:1:y\na:3:x\nc:10:w\n' > c1.txt
check awk-print "$(run awk '{print $1}' c1.txt | tr -d '\r' | tr '\n' '|')" "b:2:z|A:1:y|a:3:x|c:10:w|"
check awk-field "$(run awk -F: '{print $2}' c1.txt | tr -d '\r' | tr '\n' '|')" "2|1|3|10|"
check awk-nr "$(run awk '{print NR": "$0}' c1.txt | head -2 | tr -d '\r' | tr '\n' '|')" "1: b:2:z|2: A:1:y|"
check awk-end "$(run awk 'END{print NR}' c1.txt | tr -d '\r')" "4"
check awk-gsub "$(printf 'aab\n' | run awk '{n=gsub(/a/, "X"); print n, $0}' | tr -d '\r')" "2 XXb"
check awk-printf "$(run awk 'BEGIN{printf "%05.2f|%s\n", 3.14159, "ok"}' | tr -d '\r')" "03.14|ok"
check awk-array "$(run awk 'BEGIN{a["x"]=1; a["y"]=2; n=0; for (k in a) n++; print n}' | tr -d '\r')" "2"
check awk-v "$(run awk -v n=2 'NR==n' c1.txt | tr -d '\r')" "A:1:y"
# xargs gegen GNU findutils (acmesh-ji5). Auf Windows gibt es kein echo
# als eigenes Programm, also laeuft die Gruppe nur auf dem Linux-Bau.
if [ -z "$WINDOWS" ]; then
check xargs-n1 "$(printf 'a\nb\n' | run xargs -n1 echo | tr '\n' '|')" "a|b|"
check xargs-replace "$(printf 'a\nb\n' | run xargs -I{} echo '[{}]' | tr '\n' '|')" "[a]|[b]|"
check xargs-quotes "$(printf "'a b'\n" | run xargs -n1 echo)" "a b"
check xargs-arg-file "$(printf 'a b\n' > xa.txt; run xargs -a xa.txt -n1 echo | tr '\n' '|')" "a|b|"
check xargs-command-options "$(printf 'a\n' | run xargs sh -c 'echo $0')" "a"
check xargs-exit-123 "$(printf 'a\n' | run xargs sh -c 'exit 5'; printf '%s' "$?")" "123"
check xargs-eof "$(printf 'a\nSTOP\nb\n' | run xargs -E STOP -n1 echo | tr '\n' '|')" "a|"
fi
# cut, comm, split, tee gegen GNU (acmesh-y16).
printf 'b:2:z\nA:1:y\na:3:x\nc:10:w\n' > c1.txt
check cut-field "$(run cut -d: -f2 c1.txt | tr '\n' '|')" "2|1|3|10|"
check cut-range "$(run cut -d: -f1,3 c1.txt | tr '\n' '|')" "b:z|A:y|a:x|c:w|"
check cut-open-range "$(run cut -d: -f2- c1.txt | tr '\n' '|')" "2:z|1:y|3:x|10:w|"
check cut-complement "$(run cut -d: -f2 --complement c1.txt | tr '\n' '|')" "b:z|A:y|a:x|c:w|"
check cut-chars "$(run cut -c1-3 c1.txt | tr '\n' '|')" "b:2|A:1|a:3|c:1|"
check cut-output-delimiter "$(run cut -d: -f2,3 --output-delimiter='|' c1.txt | tr '\n' '/')" "2|z/1|y/3|x/10|w/"
check comm-basic "$(printf 'a\nb\n' > m1.txt; printf 'b\nc\n' > m2.txt; run comm m1.txt m2.txt | cat -A | tr '\n' '/')" "a$/^I^Ib$/^Ic$/"
check comm-suppress "$(printf 'a\nb\n' > m1.txt; printf 'b\nc\n' > m2.txt; run comm -12 m1.txt m2.txt | tr '\n' '|')" "b|"
check comm-total "$(printf 'a\nb\n' > m1.txt; printf 'b\nc\n' > m2.txt; run comm --total m1.txt m2.txt | tail -1)" "1	1	1	total"
check comm-empty-lines "$(printf 'a\n\nb\n' > m1.txt; printf 'a\n\nb\n' > m2.txt; run comm m1.txt m2.txt | wc -l | tr -d ' ')" "3"
check split-lines "$(rm -f x*; run split -l 2 c1.txt && cat xaa xab | wc -l | tr -d ' ')" "4"
check split-suffix "$(rm -f x*; run split -l 2 -d c1.txt && ls x00 x01 | tr '\n' ' ')" "x00 x01 "
check tee-passthrough "$(printf 'a\nb\n' | run tee t9.txt | tr '\n' '|')" "a|b|"
check tee-append "$(printf 'a\n' | run tee t9.txt > /dev/null; printf 'b\n' | run tee -a t9.txt > /dev/null; cat t9.txt | tr '\n' '|')" "a|b|"
# uniq gegen GNU (acmesh-6bq): Zaehlbreite, -d, -u, -f, -s, -w, -z.
printf 'a\na\nb\n' > u1.txt
printf 'x one\ny one\nz two\n' > u2.txt
check uniq-count-width "$(run uniq -c u1.txt | tr -d '\r' | sed 's/$/|/' | tr -d '\n')" "      2 a|      1 b|"
check uniq-repeated "$(run uniq -d u1.txt | tr -d '\r' | tr '\n' '|')" "a|"
check uniq-unique "$(run uniq -u u1.txt | tr -d '\r' | tr '\n' '|')" "b|"
check uniq-skip-fields "$(run uniq -f 1 u2.txt | tr -d '\r' | tr '\n' '|')" "x one|z two|"
check uniq-skip-chars "$(run uniq -s 2 u1.txt | tr -d '\r' | tr '\n' '|')" "a|"
check uniq-check-chars "$(printf 'abcdef\nabcxyz\n' | run uniq -w 3 | tr -d '\r' | tr '\n' '|')" "abcdef|"
check uniq-zero "$(printf 'a\000a\000b\000' | run uniq -z | tr '\0' '|')" "a|b|"
check uniq-bad-option "$(run uniq -Q < u1.txt >/dev/null 2>&1; printf '%s' "$?")" "2"
# grep und Binaerdateien (acmesh-bde): Meldung auf stderr, kein Zeilenausdruck.
printf 'X\000ABC\n' > gbin.bin
check grep-binary-message "$(run grep ABC gbin.bin 2>&1 >/dev/null | tr -d '\r' | sed 's/.*: //')" "binary file matches"
check grep-binary-silent-stdout "$(run grep ABC gbin.bin 2>/dev/null | wc -c | tr -d ' ')" "0"
check grep-binary-rc "$(run grep ABC gbin.bin >/dev/null 2>&1; printf '%s' "$?")" "0"
check grep-binary-a "$(run grep -a ABC gbin.bin | tr '\0' '@')" "X@ABC"
check grep-binary-I "$(run grep -I ABC gbin.bin >/dev/null 2>&1; printf '%s' "$?")" "1"
check grep-binary-count "$(run grep -c ABC gbin.bin | tr -d '\r')" "1"
check grep-binary-L-rc "$(run grep -L ABC gbin.bin >/dev/null 2>&1; printf '%s' "$?")" "0"
check sed-z-prefix "$(run sed -z 's/^/X/' z.nul | tr '\0' '|')" "Xa.txt|Xb c.txt|Xd.txt|"
check sed-z-count "$(run sed -z 's/^/X/' z.nul | tr -cd '\0' | wc -c | tr -d ' ')" "3"
check sed-z-delete "$(run sed -z 2d z.nul | tr '\0' '|')" "a.txt|d.txt|"
check sed-z-glued "$(run sed -zn p z.nul | tr '\0' '|')" "a.txt|b c.txt|d.txt|"
check sed-z-last "$(run sed -z 's/txt$/END/' z.nul | tr '\0' '|')" "a.END|b c.END|d.END|"
check diff-u-header-stamp "$(run diff -u dgu1.txt dgu2.txt | tr -d '\r' | sed -n 1p | grep -c 'dgu1.txt	[0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\} [0-9]\{2\}:[0-9]\{2\}:[0-9]\{2\}\.[0-9]\{9\} [+-][0-9]\{4\}')" "1"
# sed -z (acmesh-d9e): NUL-getrennte Saetze rein und raus.
printf 'a.txt\000b c.txt\000d.txt\000' > z.nul
printf 'eins\nzwei\ndrei\n' > dnm1.txt && printf 'eins\nZWEI\ndrei\n' > dnm2.txt
check diff-normal-default "$(run diff dnm1.txt dnm2.txt | tr -d '\r' | sed -n 1p)" "2c2"
check diff-normal-lines "$(run diff dnm1.txt dnm2.txt | tr -d '\r' | tr '\n' '|')" "2c2|< zwei|---|> ZWEI|"
printf 'txt\0txt\0txt\n' > gbin.txt
check grep-count-binary "3" "$(run grep -c txt gbin.txt | tr -d '\r')"
check grep-count-binary-a "1" "$(run grep -a -c txt gbin.txt | tr -d '\r')"
printf 'a\tb\001c\177d\n' > lf.txt
check sed-l-escape "a\\tb\\001c\\177d$" "$(run sed -n l lf.txt | tr -d '\r')"
check sed-T-branch "no|b|c|" "$(printf 'a\nb\nc\n' > tb.txt; run sed 's/a/A/;T end;s/.*/no/;:end' tb.txt | tr -d '\r' | tr '\n' '|')"
check sed-Q-quit "a|" "$(printf 'a\nb\n' > tq2.txt; run sed '2Q' tq2.txt | tr -d '\r' | tr '\n' '|')"
check sed-z-zap "X|X|" "$(printf 'a\nb\n' > tz.txt; run sed 'z;s/^/X/' tz.txt | tr -d '\r' | tr '\n' '|')"
check sed-nul-not-separator "0000000   T   X   T  \\0   t   x   t  \\0   t   x   t  \\n" "$(run sed 's/txt/TXT/' gbin.txt | od -c | head -1 | tr -d '\r' | sed 's/ *$//')"
check tac-regex-sep "$(printf 'a1b22c' > tre.txt; run tac -r -s '[0-9]+' tre.txt | tr -d '\r')" "cb22a1"
check diff-u-plus-line "$(run diff -u dgu1.txt dgu2.txt | tr -d '\r' | sed -n 2p | grep -c '^+++ dgu2.txt	')" "1"
check df-h-size-header "$(run df -h | tr -d '\r' | head -1 | tr -s ' ' | cut -d' ' -f2)" "Size"
check df-blocks-header "$(run df | tr -d '\r' | head -1 | tr -s ' ' | cut -d' ' -f2)" "1K-blocks"
check df-posix-header "$(run df -P | tr -d '\r' | head -1 | tr -s ' ' | cut -d' ' -f2)" "1024-blocks"
check df-posix-capacity "$(run df -P | tr -d '\r' | head -1 | tr -s ' ' | cut -d' ' -f5)" "Capacity"
# Ein fester Pfad wie "/" gibt es auf Windows nicht; dort zaehlt die erste Zeile.
case "$BIN" in
*.exe) check df-fields-in-columns "$(run df -h | tr -d '\r' | sed -n 2p | awk '{print NF}')" "6" ;;
*) check df-fields-in-columns "$(run df -h / | tr -d '\r' | tail -1 | awk '{print NF}')" "6" ;;
esac
# ls -t mit Nanosekunden (acmesh-fgu): drei Dateien in derselben Sekunde, die
# Reihenfolge widerspricht dem Namen.
mkdir -p lstdir && (printf x > lstdir/x.tar; sleep 0.3; printf y > lstdir/x.tgz; sleep 0.3; printf z > lstdir/y.txt)
check ls-t-nanoseconds "$(run ls -t lstdir | tr -d '\r' | head -1)" "y.txt"
check ls-tr-nanoseconds "$(run ls -tr lstdir | tr -d '\r' | head -1)" "x.tar"
# rg mit PCRE2 (acmesh-4v0): -P, --engine=pcre2, --engine=auto, und der Fehler
# ohne -P. Die Engine selbst pruefen TestPCREEngine und TestPCREWordAndCase.
printf 'beta alpha\nalpha\n' > fdir/r.txt
check rg-pcre-lookahead "$(cd fdir && run rg -P 'beta(?= alpha)' r.txt | tr -d '\r')" "beta alpha"
check rg-pcre-lookbehind "$(cd fdir && run rg --engine=pcre2 '(?<=beta )alpha' r.txt | tr -d '\r')" "beta alpha"
check rg-pcre-auto "$(cd fdir && run rg --engine=auto 'alpha\K' r.txt | tr -d '\r' | head -1)" "beta alpha"
check rg-re2-rejects "$(cd fdir && run rg 'beta(?= alpha)' r.txt 2>/dev/null; printf '%s' "$?")" "2"
check rg-engine-default-rejects "$(cd fdir && run rg --engine=default 'beta(?= alpha)' r.txt 2>/dev/null; printf '%s' "$?")" "2"
check rg-bad-engine "$(cd fdir && run rg --engine=nope alpha r.txt 2>/dev/null; printf '%s' "$?")" "2"
check rg-pcre-word "$(cd fdir && run rg -Pw 'beta' r.txt | tr -d '\r')" "beta alpha"
# rg -z (acmesh-5nn): Archivmitglieder werden einzeln durchsucht und im Etikett
# genannt. Die Vorlage baut tar selbst; zip deckt der Go-Test ab, weil wir
# keinen zip-Schreiber haben.
ADIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-rgz)
mkdir -p "$ADIR/arc"
printf 'archiv treffer\n' > "$ADIR/arc/m1.txt"
printf 'kein wort\n' > "$ADIR/arc/m2.txt"
# The fixture is built with the binary's own tar when it has one; a partial
# binary (akmesh-docs) does not, and the host's tar makes the same file. The
# check is about rg -z, not about tar.
if ! ( cd "$ADIR/arc" && run tar -cf ../ra.tar m1.txt m2.txt >/dev/null 2>&1 ); then
	( cd "$ADIR/arc" && tar -cf ../ra.tar m1.txt m2.txt )
fi
check rg-z-tar-label "ra.tar{m1.txt}:archiv treffer" "$(cd "$ADIR" && run rg -z 'archiv treffer' ra.tar | tr -d '\r')"
check rg-z-tar-list "ra.tar{m1.txt}" "$(cd "$ADIR" && run rg -z -l 'archiv treffer' ra.tar | tr -d '\r')"
check rg-z-tar-no-hit "1" "$(cd "$ADIR" && run rg -z 'nichtvorhanden' ra.tar >/dev/null 2>&1; printf '%s' "$?")"
check rg-z-bad-zmax "2" "$(cd "$ADIR" && run rg -z --zmax=0 'archiv' ra.tar >/dev/null 2>&1; printf '%s' "$?")"
rm -rf "$ADIR"
# wc: -L und die Spaltenbreite (acmesh-j66, acmesh-154). Fuer die Breite sorgt
# eine Datei mit vielen Bytes und wenigen Zeilen: GNU richtet dann auch die
# Zeilenspalte an deren Breite aus.
printf 'a\nbb\nccc\n' > wdir_a.txt
head -c 5000 /dev/zero | tr '\0' 'z' > wdir_z.txt
check wc-max-line "$(run wc -L wdir_a.txt | tr -d '\r' | awk '{print $1}')" "3"
check wc-longest-from-stdin "$(printf 'abcde' | run wc -L | tr -d '\r')" "5"
check wc-columns "$(run wc -l wdir_a.txt wdir_z.txt | tr -d '\r' | head -1 | cut -c1-4)" "   3"
check wc-total-row "$(run wc -l wdir_a.txt wdir_z.txt | tr -d '\r' | tail -1 | awk '{print $1}')" "3"
check wc-single-no-pad "$(run wc -l wdir_a.txt | tr -d '\r' | cut -c1)" "3"
# base64: -w0 ohne Umbruch und -d ohne Auffuellung (acmesh-449).
check base64-w0-no-newline "$(printf 'hello world' | run base64 -w0 | od -c | head -1 | grep -c '\\n')" "0"
check base64-decode-unpadded "$(printf 'aGVsbG8' > b64_p.txt && run base64 -d b64_p.txt)" "hello"
check base64-decode-unpadded-status "$(printf 'aGVsbG8' > b64_p.txt && run base64 -d b64_p.txt >/dev/null; printf '%s' "$?")" "0"
check base64-decode-space-is-garbage "$(printf 'aGVs bG8' > b64_s.txt && run base64 -d b64_s.txt 2>/dev/null >/dev/null; printf '%s' "$?")" "1"
check base64-decode-ignore-space "$(printf 'aGVs bG8' | run base64 -di)" "hello"
# grep behaviour lives in Go since acmesh-4aj (internal/forked/grep):
#   -E, -w, -i            -> TestExtendedRegexpAndWordMatch, TestIgnoreCaseIsAbsolute
#   -A/-B/-C mit "--"     -> TestContextGroupsAreSeparatedByDashes, TestAdjacentWindowsAreOneGroup
#   -n mit Kontext        -> TestContextAndNumbersUseTheDashSeparator
#   -o, -q, -v, -c        -> TestOnlyMatchAndNumbers, TestQuietPrintsNothingAndKeepsTheStatus, TestInvertSelectsTheRest
#   0/1/2                 -> TestExitStatus, TestMissingFileIsTwoWithGNUsWording, TestBrokenPatternIsTwo
#   -r gegen -R (Symlink) -> TestDashRAndDashRDifferOnSymlinks
#   -l, -h, -F, Langformen-> TestFilesWithMatchesNamesOnly, TestFilesWithMatchesOnAStreamAndOnAMiss, TestFixedStringsAreNotPatterns, TestLongOptionNamesMatchTheirShortSpelling
rm -rf fdir g.txt

# head is a forked u-root command: the short form and -q are the reason
printf '1\n2\n3\n4\n5\n6\n7\n' > h.txt
# head behaviour lives in Go since acmesh-795 (internal/forked/head):
#   -5 Kurzform, -n -2, -c -3 -> TestShortFormAndQuiet, TestNegativeCountKeepsEverythingButTheEnd, TestNegativeBytesKeepTheHead
#   -n 0 / -c 0               -> TestZeroPrintsNothing
#   Kopfzeilen, -q, -v        -> TestHeadersFollowTheLastOption
#   kurze Datei, fehlende Datei, -n gegen -c -> TestShortFileIsNotAnError, TestErrorsAreNotSuccess
rm -f h.txt h1.txt h2.txt

# files
# truncate und split laufen ganz in Go seit acmesh-j4f: das Kuerzen ist
# TestShrinkAndGrow, Anzahl und Groesse der Teile TestLinesSplitIntoParts, der
# Verzicht auf einen dritten Buchstaben TestTooManyPartsIsRefused.

# file, iconv, env
printf 'hallo welt\n' > t.txt
check file-text "ASCII text" "$(run file -b t.txt | tr -d '\r')"
check file-dir "directory" "$(run file -b . | tr -d '\r')"
: > e.txt
check file-empty "empty" "$(run file -b e.txt | tr -d '\r')"
check iconv-latin1 "Grüße" "$(printf 'Gr\374\337e\n' | run iconv -f ISO-8859-1 -t UTF-8 | tr -d '\r')"
check iconv-cp1252 "€" "$(printf '\200' | run iconv -f CP1252 -t UTF-8 | tr -d '\r')"
check iconv-to-latin1 "$(printf 'Gr\374\337e' | od -An -tx1 | tr -d ' \n')" "$(printf 'Grüße' | run iconv -f UTF-8 -t ISO-8859-1 | od -An -tx1 | tr -d ' \n')"
check env-assign "1" "$(run env MARKER=ja "$BIN" env | grep -c '^MARKER=ja$' | tr -d '\r')"
check env-unset "0" "$(run env -u HOME "$BIN" env | grep -c '^HOME=' | tr -d '\r')"
rm -f t.txt e.txt

# jq
check jq-field "1" "$(echo '{"a":1}' | run jq -r .a | tr -d '\r')"
check jq-compact '{"x":1}' "$(echo '{"a":{"x":1}}' | run jq -c .a | tr -d '\r')"
check jq-raw '"nein"' "$(echo '{"a":"nein"}' | run jq '.a' | tr -d '\r')"
check jq-slurp "3" "$(echo '1 2 3' | run jq -s length | tr -d '\r')"
check jq-arg "Hallo Martin" "$(echo '{"x":"Hallo "}' | run jq -r --arg n Martin '.x + $n' | tr -d '\r')"
checkcode jq-bad-filter 3 "$(echo '{}' | run jq '.a |' >/dev/null 2>&1; echo $?)"
checkcode jq-bad-json 2 "$(echo '{"a":}' | run jq .a >/dev/null 2>&1; echo $?)"
checkcode jq-exit-false 1 "$(echo '{"a":false}' | run jq -e .a >/dev/null 2>&1; echo $?)"

if [ "$HAS_NET" = 1 ]; then
# curl and wget: the checks that need no network. The transfer itself is covered
# by the Go tests against a local server.
check curl-help "1" "$(run curl -h | grep -c 'Only http and https' | tr -d '\r')"
# -Z is a real flag since acmesh-730, so the unknown one is another letter.
checkcode curl-unknown-flag 2 "$(run curl -Y http://example.com >/dev/null 2>&1; echo $?)"
checkcode curl-file-scheme 3 "$(run curl -s file:///etc/passwd >/dev/null 2>&1; echo $?)"
check wget-help "1" "$(run wget -h | grep -c 'Not supported' | tr -d '\r')"
checkcode wget-recursive-refused 2 "$(run wget -r http://example.com >/dev/null 2>&1; echo $?)"
checkcode wget-unknown-flag 2 "$(run wget -N http://example.com >/dev/null 2>&1; echo $?)"
# sendmail: the interface flags, a refusal with exit 2, the help. The delivery
# itself is covered by the Go tests against a local server.
check sendmail-help "1" "$(run sendmail --help | grep -c 'AKMESH_SMTP_HOST' | tr -d '\r')"
checkcode sendmail-unknown-flag 2 "$(run sendmail -Z >/dev/null 2>&1; echo $?)"
checkcode sendmail-no-recipient 2 "$(printf 'Subject: x\n\nhi\n' | run sendmail >/dev/null 2>&1; echo $?)"
fi

# free, df, du
check free-mem-row "1" "$(run free | grep -c '^Mem:' | tr -d '\r')"
check free-human "ja" "$(run free -h | grep -qE '[0-9.]+[KMGT]' && echo ja)"
checkcode free-unknown 2 "$(run free -Z >/dev/null 2>&1; echo $?)"
check df-header "Mounted on" "$(run df -h | head -1 | tr -d '\r' | grep -o 'Mounted on')"
check df-human "ja" "$(run df -h | tail -n +2 | head -1 | grep -qE '[0-9.]+[KMGT]' && echo ja)"
# The path filter needs a real mount point: a Windows binary started from WSL
# sees a UNC working directory, which belongs to no drive.
case "$BIN" in
*.exe) DFPATH="C:/" ;;
*) DFPATH="." ;;
esac
check df-one-row "1" "$(run df -h "$DFPATH" | tail -n +2 | grep -c . | tr -d '\r')"
mkdir -p du1 && printf 'xxxx' > du1/f.txt && head -c 2048 /dev/zero >> du1/f.txt
check du-summary-lines "1" "$(run du -s du1 | wc -l | tr -d ' \r')"
check du-human "ja" "$(run du -h -s du1 | cut -f1 | tr -d '\r' | grep -qE '^[0-9.]+K$' && echo ja)"
check du-total "1" "$(run du -s -c du1 | grep -c total | tr -d '\r')"
checkcode du-unknown 2 "$(run du -Z >/dev/null 2>&1; echo $?)"
rm -rf du1

# tracedeps: only Linux has ptrace, and only amd64 has the register layout it reads.
case "$BIN" in
*.exe) ;;
*)
  printf '#!/bin/sh\ncat td-in.txt\n' > td.sh && printf 'hallo\n' > td-in.txt
  chmod +x td.sh
  check tracedeps-script "1" "$(run tracedeps ./td.sh 2>/dev/null | tr -d '\r' | grep -c 'td-in.txt' | tr -d ' ')"
  check tracedeps-program "1" "$(run tracedeps ./td.sh 2>/dev/null | tr -d '\r' | grep -c 'td.sh' | tr -d ' ')"
  checkcode tracedeps-usage 2 "$(run tracedeps >/dev/null 2>&1; echo $?)"
  rm -f td.sh td-in.txt
  ;;
esac
case "$BIN" in
*.exe)
  check tracedeps-says-no-windows "ja" "$(run tracedeps ls 2>&1 | grep -q 'linux/amd64 and linux/arm64 only' && echo ja)"
  ;;
esac

# httpd: serve a directory, ask for a file and for a missing one. The root is
# given as an absolute path: the .exe resolves a relative one against its own
# view of the working directory, and that is not what this check is about.
HD_DIR="$PWD/hd-test"
mkdir -p "$HD_DIR" && printf '<h1>hd</h1>' > "$HD_DIR/index.html"
# A port of this run: a fixed one collides with a server left over from an
# earlier run, and then the check answers for the wrong directory.
HTTPD_PORT=$((18100 + ($$ % 400)))
# A port that somebody else already answers on was the cause of false failures
# (acmesh-ert): step on until nothing answers, instead of hoping.
rent=0
while [ $rent -lt 20 ] && curl -s -m 1 -o /dev/null "http://127.0.0.1:$HTTPD_PORT/" 2>/dev/null; do
  HTTPD_PORT=$((HTTPD_PORT + 7))
  rent=$((rent + 1))
done
"$BIN" httpd -f -p 127.0.0.1:$HTTPD_PORT -h "$HD_DIR" >/dev/null 2>&1 &
HTTPD_PID=$!
# The .exe starts slower through the WSL interop than the Linux binary: wait
# for the port instead of guessing a second (acmesh-m5j).
tries=0
while [ $tries -lt 40 ]; do
  # Our own page, not just any answer: a foreign server would make this pass.
  curl -s -m 1 "http://127.0.0.1:$HTTPD_PORT/index.html" 2>/dev/null | grep -q hd && break
  sleep 0.5
  tries=$((tries+1))
done
if [ $tries -ge 40 ]; then
  printf 'httpd: port %d did not serve the test page in 20 s\n' "$HTTPD_PORT" >&2
fi
if command -v curl >/dev/null 2>&1; then
  check httpd-file "1" "$(curl -s -m 5 http://127.0.0.1:$HTTPD_PORT/index.html 2>/dev/null | grep -c hd)"
  check httpd-404 "404" "$(curl -s -m 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:$HTTPD_PORT/nix 2>/dev/null)"
fi

# -w and -i have to look like curl's, because agents parse them (acmesh-ly7).
# Checked against curl 8 in a Debian container during the same session.
U="http://127.0.0.1:$HTTPD_PORT/index.html"
check curl-writeout-code "200" "$(run curl -s -o /dev/null -w '%{http_code}' "$U" | tr -d '\r')"
check curl-writeout-size "11" "$(run curl -s -o /dev/null -w '%{size_download}' "$U" | tr -d '\r')"
check curl-include-status "HTTP/1.1 200 OK" "$(run curl -s -i "$U" | tr -d '\r' | head -1)"
check curl-include-no-prefix "0" "$(run curl -s -i "$U" | tr -d '\r' | grep -c '^< ')"
check curl-include-has-type "1" "$(run curl -s -i "$U" | tr -d '\r' | grep -c '^content-type:')"
# The default agent must not say Go (acmesh-ijz); -v shows the request headers.
# wget has no such output, its default agent is pinned by a Go test instead.
check curl-default-agent "1" "$(run curl -s -v "$U" 2>&1 | grep -c 'akmesh/0.1 (curl compatible)')"
# A wrong profile must fail loudly instead of quietly using Go's handshake.
checkcode curl-impersonate-unknown 2 "$(run curl -s --impersonate netscape "$U" >/dev/null 2>&1; echo $?)"
kill $HTTPD_PID 2>/dev/null
# The .exe is wrapped by /init, so the shell's $! is not the server: match the
# port as well, or the next run finds a server on a closed directory.
pkill -f "httpd -f -p 127.0.0.1:$HTTPD_PORT" 2>/dev/null

# Without -f the command has to go to the background, name its pid and leave the
# caller free; the page must be there afterwards (acmesh-rds). The pid comes from
# the message, not from $!, because the child detaches itself.
BG_PORT=$((HTTPD_PORT + 1))
# Same rule as above: a port somebody else answers on is not ours (acmesh-ert).
brt=0
while [ $brt -lt 20 ] && curl -s -m 1 -o /dev/null "http://127.0.0.1:$BG_PORT/" 2>/dev/null; do
  BG_PORT=$((BG_PORT + 7))
  brt=$((brt + 1))
done
BG_OUT=$($BIN httpd -p 127.0.0.1:$BG_PORT -h "$HD_DIR" 2>&1)
check httpd-detach-pid "1" "$(printf '%s' "$BG_OUT" | grep -c 'pid [0-9]')"
BG_PID=$(printf '%s' "$BG_OUT" | grep -o 'pid [0-9]*' | cut -d' ' -f2)
tries=0
while [ $tries -lt 20 ]; do
  curl -s -m 1 "http://127.0.0.1:$BG_PORT/index.html" 2>/dev/null | grep -q hd && break
  sleep 0.5
  tries=$((tries+1))
done
if [ $tries -ge 20 ]; then
  printf 'httpd detach: port %d did not serve the test page in 10 s (pid %s)\n' "$BG_PORT" "$BG_PID" >&2
fi
check httpd-detach-serves "1" "$(curl -s -m 5 http://127.0.0.1:$BG_PORT/index.html 2>/dev/null | grep -c hd)"
# A detached server that cannot be stopped is worse than one that never starts:
# it holds the port and the next run finds it. Kill it and prove it is gone.
# Stop it with our own kill: the pid printed by the .exe is a Windows pid, and
# the shell's kill does not reach that from WSL (measured: the server kept
# answering). Our kill knows both worlds.
"$KILLBIN" kill "$BG_PID" 2>/dev/null
kill "$BG_PID" 2>/dev/null
pkill -f "httpd -f -p 127.0.0.1:$BG_PORT" 2>/dev/null
# The .exe takes a moment to disappear through the interop layer, so poll
# instead of looking once (measured: 200 right after kill, 000 a second later).
stop_code=200
stops=0
while [ $stops -lt 20 ]; do
  stop_code=$(curl -s -m 2 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$BG_PORT/" 2>/dev/null)
  [ "$stop_code" = "000" ] && break
  sleep 0.5
  stops=$((stops+1))
done
check httpd-detach-stopped "000" "$stop_code"
rm -rf "$HD_DIR"

# rtf2md: a paragraph, a bold word and a code page byte.
if command -v python3 >/dev/null 2>&1; then
  python3 /root/akmesh/scripts/make-test-rtf.py r-test.rtf
  check rtf2md-paragraph "Eins" "$(read_doc rtf2md r-test.rtf | tr -d '\r' | head -1)"
  check rtf2md-bold "**Zwei**ä" "$(read_doc rtf2md r-test.rtf | tr -d '\r' | tail -1)"
  check rtf2md-not-rtf "1" "$(printf 'kein rtf' | run rtf2md >/dev/null 2>&1; echo $?)"
  rm -f r-test.rtf
  # Table, link and list levels in one document: before acmesh-crc9 the cells of
  # a row ran together, a hyperlink took its text with it, and list items were
  # swallowed whole.
  python3 /root/akmesh/scripts/make-test-rtf-table.py rt-test.rtf
  check rtf2md-table-header "| Name | Wert |" "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 'Name')"
  check rtf2md-table-rule "| --- | --- |" "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 -- '---')"
  check rtf2md-table-row "| Alpha | Eins |" "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 'Alpha')"
  check rtf2md-link-text "Ein [Verweis](https://example.com/x) im Satz." "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 'Verweis')"
  check rtf2md-list-numbered "1. Eins" "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 '^1\. Eins')"
  check rtf2md-list-nested "   - Zwei" "$(read_doc rtf2md rt-test.rtf | tr -d '\r' | grep -m1 -- '- Zwei')"
  # The same document through the search: rg --pre reads it with any2md, so a hit
  # proves the link text is searchable - before, the field swallowed it.
  check rg-pre-rtf-link "1" "$(run rg --pre any2md Verweis rt-test.rtf | tr -d '\r' | grep -c 'Verweis')"
  check rg-pre-rtf-list "1" "$(run rg --pre any2md Zwei rt-test.rtf | tr -d '\r' | grep -c 'Zwei')"
  rm -f rt-test.rtf
fi

# pdf2md: a PDF without compression is the smallest thing a reader has to
# handle; the text operator is the claim.
if command -v python3 >/dev/null 2>&1; then
  python3 /root/akmesh/scripts/make-test-pdf.py p-test.pdf
  check pdf2md-text "Hallo PDF" "$(read_doc pdf2md p-test.pdf | tr -d '\r' | head -1)"
  python3 /root/akmesh/scripts/make-test-pdf-table.py pt-test.pdf
  check pdf2md-table "| Name: | Anna Beispiel |" "$(read_doc pdf2md pt-test.pdf | tr -d '\r' | head -1)"
  python3 /root/akmesh/scripts/make-test-pdf-labels.py pl-test.pdf
  check pdf2md-labels "| Ort: | Pumpkin Mart |" "$(read_doc pdf2md pl-test.pdf | tr -d '\r' | head -1)"
  check pdf2md-labels-rows "7" "$(read_doc pdf2md pl-test.pdf | tr -d '\r' | grep -c '|')"
  python3 /root/akmesh/scripts/make-test-pdf-form.py pf-test.pdf
  check pdf2md-form-xobject "Feldtext" "$(read_doc pdf2md pf-test.pdf | tr -d '\r' | head -1)"
  check pdf2md-not-pdf "1" "$(printf 'kein pdf' | run pdf2md >/dev/null 2>&1; echo $?)"
  rm -f p-test.pdf pt-test.pdf pf-test.pdf pl-test.pdf
fi

# md2epub / epub2md: the book and its reader, both in the binary.
printf '# Erstes\n\nEin Absatz.\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n# Zweites\n\nEnde.\n' > b.md
write_doc md2epub -o b.epub --title "Probe" b.md >/dev/null 2>&1
check md2epub-is-zip "PK" "$(head -c 2 b.epub)"
# The first entry of an EPUB is the mimetype, stored, and a reader checks it
# before anything else.
check md2epub-mimetype "application/epub+zip" "$(unzip -p b.epub mimetype 2>/dev/null | tr -d '\r')"
check md2epub-mimetype-first "mimetype" "$(unzip -l b.epub 2>/dev/null | sed -n '4p' | awk '{print $4}')"
check md2epub-roundtrip "# Erstes" "$(read_doc epub2md b.epub | tr -d '\r' | grep -m1 '^#' )"
check epub2md-table "| A | B |" "$(read_doc epub2md b.epub | tr -d '\r' | grep -o '| A | B |' | head -1)"
check epub2md-chapter-count "2" "$(read_doc epub2md b.epub | tr -d '\r' | grep -c '^# ')"
check epub2md-refuses-zip "1" "$(printf 'kein epub' | run epub2md >/dev/null 2>&1; echo $?)"
rm -f b.md b.epub

# md2docx: Markdown to a Word document, written by our own package.
printf '# Titel\n\nEin **fetter** Satz mit Umlauten: \303\244\303\266\303\274\303\237.\n\n- eins\n- zwei\n\n| Name | Ort |\n| --- | --- |\n| Anna | Bremen |\n' > m.docx.md
write_doc md2docx -o m-out.docx m.docx.md >/dev/null 2>&1
check md2docx-is-zip "PK" "$(head -c 2 m-out.docx)"
# The round trip through our own reader: the document has to come back as the
# Markdown it was written from.
check md2docx-heading "# Titel" "$(read_doc docx2md m-out.docx | tr -d '\r' | head -1)"
check md2docx-bold "**fetter**" "$(read_doc docx2md m-out.docx | tr -d '\r' | grep -o '\*\*fetter\*\*' | head -1)"
check md2docx-list "- eins" "$(read_doc docx2md m-out.docx | tr -d '\r' | grep -o -- '- eins' | head -1)"
check md2docx-table "| Anna | Bremen |" "$(read_doc docx2md m-out.docx | tr -d '\r' | grep -o '| Anna | Bremen |' | head -1)"
check md2docx-unknown-option "2" "$(run md2docx --frobnicate >/dev/null 2>&1; echo $?)"
rm -f m.docx.md m-out.docx

# md2pdf: Markdown to PDF, written by the slimmed goldmark-pdf fork.
printf '# Titel\n\nEin Absatz mit Umlauten: äöüß.\n' > m.pdf.md
write_doc md2pdf -o m-out.pdf m.pdf.md >/dev/null 2>&1
check md2pdf-is-pdf "%PDF-1." "$(head -c 8 m-out.pdf | cut -c1-7)"
check md2pdf-has-eof "1" "$(grep -c '%%EOF' m-out.pdf | tr -d ' ')"
# The round trip is the real proof: our own reader must find the text again.
check md2pdf-roundtrip "Titel" "$(read_doc pdf2md m-out.pdf | tr -d '\r' | grep -o 'Titel' | head -1)"
check md2pdf-umlaut "äöüß" "$(read_doc pdf2md m-out.pdf | tr -d '\r' | grep -o 'äöüß' | head -1)"
check md2pdf-unknown-option "2" "$(run md2pdf --frobnicate >/dev/null 2>&1; echo $?)"
rm -f m.pdf.md m-out.pdf

# md2txt-l: the plain text of Markdown (the lightweight variant, the way pandoc -t plain writes it.
printf '# Titel\n\nEin **fetter** [Link](http://x/y).\n' > m-test.md
check md2txt-l-heading "Titel" "$(run md2txt-l m-test.md | tr -d '\r' | head -1)"
check md2txt-l-inline "Ein fetter Link." "$(run md2txt-l m-test.md | tr -d '\r' | sed -n '3p')"
printf '| a | b |\n| --- | --- |\n| 1 | 2 |\n' > m-tab.md
check md2txt-l-table "  a   b" "$(run md2txt-l m-tab.md | tr -d '\r' | head -1)"
printf '%s\n' "Ein Absatz, der bewusst viel laenger als zweiundsiebzig Zeichen ist, damit der Umbruch greift und die Zeile danach kuerzer bleibt als das Limit." > m-wrap.md
check md2txt-l-wrap "0" "$(run md2txt-l m-wrap.md | awk 'length($0)>72' | wc -l | tr -d ' ')"
rm -f m-test.md m-tab.md m-wrap.md

# docx2md: a minimal docx (a zip with word/document.xml) in, Markdown out.
if command -v python3 >/dev/null 2>&1; then
  python3 /root/akmesh/scripts/make-test-docx.py dx-test.docx
  check docx2md-heading "## Kapitel" "$(read_doc docx2md dx-test.docx | tr -d '\r' | head -1)"
  check docx2md-text "Text" "$(read_doc docx2md dx-test.docx | tr -d '\r' | tail -1)"
  check docx2md-not-a-docx "1" "$(printf 'kein zip' | run docx2md >/dev/null 2>&1; echo $?)"
  rm -f dx-test.docx
fi

# html2md: a fragment in, Markdown out, on both targets.
check html2md-heading "### Titel" "$(printf '<h3>Titel</h3>' | run html2md | tr -d '\r')"
check html2md-link "1" "$(printf '<p><a href="http://x/y">L</a></p>' | run html2md | tr -d '\r' | grep -c '(http://x/y)')"
check html2md-escape "5" "$(printf '<p>5*3</p>' | run html2md | wc -c | tr -d ' ')"
check html2md-stdin-empty "0" "$(printf '' | run html2md | wc -c | tr -d ' ')"

# ps, kill, killall
check ps-fields "PID COMM" "$(run ps -eo pid,comm | head -1 | tr -s ' ' | tr -d '\r' | sed 's/^ //;s/ $//')"
check ps-ef-ppid "PPID" "$(run ps -ef | head -1 | tr -d '\r' | grep -o PPID | head -1)"
check ps-has-rows "ja" "$([ "$(run ps -eo pid | wc -l)" -gt 1 ] && echo ja)"
check ps-unknown-field "2" "$(run ps -eo bogus >/dev/null 2>&1; echo $?)"
checkcode kill-bad-signal 2 "$(run kill -NOSUCHSIGNAL 1 >/dev/null 2>&1; echo $?)"
checkcode kill-bad-pid 2 "$(run kill keinpid >/dev/null 2>&1; echo $?)"
checkcode killall-no-match 1 "$(run killall gibtsnicht 2>/dev/null; echo $?)"
check killall-list-term "1" "$(run killall -l 2>&1 | grep -c '^TERM$')"
checkcode killall-list-exit 0 "$(run killall -l >/dev/null 2>&1; echo $?)"

# pgrep and pkill (acmesh-2qr): the pair every script uses to look before killing
checkcode pgrep-no-match 1 "$(run pgrep -x akmesh-gibtsnicht 2>/dev/null; echo $?)"
checkcode pgrep-no-pattern 2 "$(run pgrep >/dev/null 2>&1; echo $?)"
check pgrep-help-exit "0" "$(run pgrep --help >/dev/null 2>&1; echo $?)"
check pkill-help-exit "0" "$(run pkill --help >/dev/null 2>&1; echo $?)"
# pgrep never names itself, so another one has to run. The name comes from the
# binary, not from "akmesh": on Windows the battery runs a copy called
# acmesh-under-test.exe.
"$BIN" sleep 30 &
PG_PID=$!
sleep 0.2
PGNAME=$(basename "$BIN")
PGNAME=${PGNAME%.exe}
check pgrep-finds-own-name "ja" "$(run pgrep -x "$PGNAME" 2>/dev/null | tr -d '\r' | head -1 | grep -q '^[0-9][0-9]*$' && echo ja)"
check pgrep-count "1" "$(run pgrep -c -x "$PGNAME" 2>/dev/null | tr -d '\r' | tr -dc '0-9' | grep -c .)"
kill "$PG_PID" 2>/dev/null
wait "$PG_PID" 2>/dev/null

# tar: -O, Verzeichnisse mit Schraegstrich, Archiv nicht in sich selbst (acmesh-vc3)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-tar)
mkdir -p "$TDIR/d"
printf 'aaa\n' > "$TDIR/d/a.txt"
( cd "$TDIR" && run tar -cf x.tar d >/dev/null 2>&1 )
check tar-dir-slash "d/" "$(run tar -tf "$TDIR/x.tar" 2>/dev/null | head -n 1 | tr -d '\r')"
check tar-to-stdout "aaa" "$(run tar -xOf "$TDIR/x.tar" d/a.txt 2>/dev/null | head -n 1 | tr -d '\r')"
check tar-to-stdout-all "aaa" "$(run tar -xOf "$TDIR/x.tar" 2>/dev/null | head -n 1 | tr -d '\r')"
checkcode tar-self-archive-rc 0 "$(run tar -cf "$TDIR/d/self.tar" "$TDIR/d" >/dev/null 2>&1; echo $?)"
check tar-self-archive-skip "ja" "$(run tar -tf "$TDIR/d/self.tar" 2>/dev/null | grep -q self.tar || echo ja)"
case "$BIN" in
*.exe) ;; # a WSL path like /tmp/x is not absolute for the Windows binary
*) ABS=$(cd "$TDIR/d" && pwd)
   check tar-absolute-strips-slash "ja" "$(run tar -cf "$TDIR/abs.tar" "$ABS" 2>/dev/null; run tar -tf "$TDIR/abs.tar" 2>/dev/null | grep -qvE '^(/|[A-Za-z]:)' && echo ja)" ;;
esac
rm -rf "$TDIR"

# du: Verzeichnisbloecke, -b (scheinbare Groesse), -x (acmesh-yd7)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-du)
mkdir -p "$TDIR/sub"
printf 'aaaa\n' > "$TDIR/a.txt"
printf 'c\n' > "$TDIR/sub/c.txt"
check du-apparent-total "7" "$(run du -b -s "$TDIR" 2>/dev/null | cut -f1 | tr -d '\r')"
check du-apparent-parent "7" "$(run du -b -s "$TDIR/sub/.." 2>/dev/null | cut -f1 | tr -d '\r')"
check du-child-apparent "2" "$(run du -b -s "$TDIR/sub/c.txt" 2>/dev/null | cut -f1 | tr -d '\r')"
check du-dot-prefix "ja" "$(cd "$TDIR" && run du . 2>/dev/null | grep -qE '^[0-9]+[[:space:]]+\.[\\/]sub' && echo ja)"
checkcode du-one-file-system 0 "$(run du -x -s "$TDIR" >/dev/null 2>&1; echo $?)"
checkcode du-bad-depth 2 "$(run du -d nope "$TDIR" >/dev/null 2>&1; echo $?)"
rm -rf "$TDIR"

# grep -m -x -H -a -z --include --exclude (acmesh-v6r)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-grep7)
mkdir -p "$TDIR/sub"
printf 'AB\nAC\n' > "$TDIR/a.txt"
printf 'delta\n' > "$TDIR/sub/c.txt"
printf 'needle\n' > "$TDIR/b.log"
printf 'needle\n' > "$TDIR/d.txt"
check grep-m1 "AB" "$(run grep -m1 A "$TDIR/a.txt" 2>/dev/null | tr -d '\r')"
check grep-x "AC" "$(run grep -x AC "$TDIR/a.txt" 2>/dev/null | tr -d '\r')"
check grep-x-nomatch "ja" "$(run grep -x A "$TDIR/a.txt" >/dev/null 2>&1 || echo ja)"
check grep-H "ja" "$(run grep -H AB "$TDIR/a.txt" 2>/dev/null | grep -q 'a.txt:AB' && echo ja)"
check grep-z "ja" "$(printf 'a\0b\0' | run grep -z b 2>/dev/null | od -An -c | grep -q 'b  \\0' && echo ja)"
check grep-include "ja" "$(run grep -r --include=*.log needle "$TDIR" 2>/dev/null | grep -q 'b.log' && echo ja)"
check grep-exclude "ja" "$(o=$(run grep -r --exclude=*.log needle "$TDIR" 2>/dev/null); echo "$o" | grep -q 'd.txt' && ! echo "$o" | grep -q 'b.log' && echo ja)"
rm -rf "$TDIR"

# grep ohne -E ist BRE wie bei GNU (acmesh-4gi)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-bre)
mkdir -p "$TDIR"
printf 'aab\naxb\n' > "$TDIR/b.txt"
check grep-bre-literal-plus "ja" "$(run grep 'a+b' "$TDIR/b.txt" >/dev/null 2>&1 || echo ja)"
check grep-bre-quantified "aab" "$(run grep 'a\+b' "$TDIR/b.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
check grep-bre-group "aab" "$(run grep 'a\(a\)b' "$TDIR/b.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
check grep-bre-alternation "2" "$(run grep -c 'a\|b' "$TDIR/b.txt" 2>/dev/null | tr -d '\r')"
check grep-bre-interval "aab" "$(run grep 'a\{2\}' "$TDIR/b.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
checkcode grep-bre-unclosed-bracket 2 "$(run grep '[' "$TDIR/b.txt" >/dev/null 2>&1; echo $?)"
check grep-ere-still-ere "aab" "$(run grep -E 'a+b' "$TDIR/b.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
rm -rf "$TDIR"

# grep -P: PCRE2 hinter dem Schalter (acmesh-b87)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-pcre)
mkdir -p "$TDIR"
printf 'foobar\nfoobaz\n' > "$TDIR/p.txt"
check grep-pcre-lookahead "foobar" "$(run grep -P 'foo(?=bar)' "$TDIR/p.txt" 2>/dev/null | tr -d '\r')"
printf 'xab\n' > "$TDIR/k.txt"
check grep-pcre-k "b" "$(run grep -P -o 'a\Kb' "$TDIR/k.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
printf 'aaab\n' > "$TDIR/poss.txt"
check grep-pcre-possessive "ja" "$(run grep -P 'a++b' "$TDIR/poss.txt" 2>/dev/null | grep -q aaab && echo ja)"
checkcode grep-pcre-bad-pattern 2 "$(run grep -P 'a(b' "$TDIR/p.txt" >/dev/null 2>&1; echo $?)"
check grep-re2-rejects-lookahead "ja" "$(run grep '(?=x)' "$TDIR/p.txt" >/dev/null 2>&1 || echo ja)"
rm -rf "$TDIR"

# date in den GNU-Formen (acmesh-xli)
check date-epoch-zero "0" "$(run date -u -d @0 +%s 2>/dev/null | tr -d '\r')"
check date-fixed "1577923200" "$(run date -u -d 2020-01-02 +%s 2>/dev/null | tr -d '\r')"
check date-iso-date "2023-11-14" "$(run date -u -d @1699999999 +%F 2>/dev/null | tr -d '\r')"
check date-rel-last-week "ja" "$(run date -u -d "last week" +%s 2>/dev/null | grep -qE '^[0-9]+$' && echo ja)"
check date-rfc2822 "ja" "$(run date -u -R 2>/dev/null | grep -q '+0000' && echo ja)"
check date-now-is-epoch "ja" "$(run date -u +%s 2>/dev/null | grep -qE '^[0-9]{10}$' && echo ja)"
checkcode date-bad-string 1 "$(run date -d nonsense +%F >/dev/null 2>&1; echo $?)"

# tail in den Formen, die Agents schreiben (acmesh-uzd)
TDIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-tail)
mkdir -p "$TDIR"
printf 'alpha\nbeta\ngamma\n' > "$TDIR/a.txt"
printf 'x\ny\n' > "$TDIR/b.txt"
check tail-dash3 "gamma" "$(run tail -3 "$TDIR/a.txt" 2>/dev/null | tail -n 1 | tr -d '\r')"
check tail-c "amma" "$(run tail -c 5 "$TDIR/a.txt" 2>/dev/null | tr -d '\r')"
check tail-cplus "gamma" "$(run tail -c +12 "$TDIR/a.txt" 2>/dev/null | tr -d '\r')"
check tail-nplus "beta" "$(run tail -n +2 "$TDIR/a.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
check tail-quiet "beta" "$(run tail -q -2 "$TDIR/a.txt" "$TDIR/b.txt" 2>/dev/null | head -n 1 | tr -d '\r')"
check tail-header "==> " "$(run tail -v -1 "$TDIR/a.txt" 2>/dev/null | head -n 1 | cut -c1-4 | tr -d '\r')"
rm -rf "$TDIR"
# chown, od, sum, unzip, setsid, su, passwd, mkpasswd (acmesh-6p8, 2yc, vgr, f1e, a4d)
checkcode chown-help 0 "$(run chown --help >/dev/null 2>&1; echo $?)"
check od-hex-bytes " 41 42" "$(printf 'AB' | run od -An -tx1 | tr -d '\r')"
check od-address "0000000" "$(printf 'AB' | run od | tr -d '\r' | head -1 | cut -c1-7)"
check od-end-address "0000002" "$(printf 'AB' | run od | tr -d '\r' | tail -1)"
check sum-bsd "36979     1" "$(printf 'hello\n' | run sum | tr -d '\r' | sed 's/ *$//')"
check sum-sysv "542 1" "$(printf 'hello\n' | run sum -s | tr -d '\r' | sed 's/ *$//')"
ZIP_DIR=$(mktemp -d 2>/dev/null || echo /tmp/akmesh-zip)
mkdir -p "$ZIP_DIR"
mkdir -p "$ZIP_DIR/out"
printf '%s' 'UEsDBBQAAAAIALuGd116em/tBQAAAAMAAAAGAAAAaGkudHh0y8jkAgBQSwECFAMUAAAACAC7hnddenpv7QUAAAADAAAABgAAAAAAAAAAAAAAgAEAAAAAaGkudHh0UEsFBgAAAAABAAEANAAAACkAAAAAAA==' | run base64 -d > "$ZIP_DIR/t.zip" 2>/dev/null
check unzip-extracts "hi" "$(run unzip -q -d "$ZIP_DIR/out" "$ZIP_DIR/t.zip" >/dev/null 2>&1; cat "$ZIP_DIR/out/hi.txt" 2>/dev/null | tr -d '\r' | tr -d '\n')"
check unzip-list "1" "$(run unzip -l "$ZIP_DIR/t.zip" 2>/dev/null | tr -d '\r' | grep -c hi.txt)"
checkcode setsid-help 0 "$(run setsid --help >/dev/null 2>&1; echo $?)"
checkcode su-help 0 "$(run su --help >/dev/null 2>&1; echo $?)"
checkcode passwd-help 0 "$(run passwd --help >/dev/null 2>&1; echo $?)"
check mkpasswd-sha512 "ja" "$(run mkpasswd -m sha-512 -s salz geheim 2>/dev/null | grep -q '^\$6\$salz\$' && echo ja)"
check mkpasswd-sha256 "ja" "$(run mkpasswd -m sha-256 -s salz geheim 2>/dev/null | grep -q '^\$5\$salz\$' && echo ja)"
rm -rf "$ZIP_DIR"

# unknown command: the dispatcher names akmesh, not u-root's busybox
checkcode unknown-command-exit 1 "$(run gibtsnicht >/dev/null 2>&1; echo $?)"
check unknown-command-message "ja" "$(run gibtsnicht 2>&1 | grep -q 'not present in akmesh' && echo ja)"
check unknown-command-no-busybox "0" "$(run gibtsnicht 2>&1 | grep -c busybox | tr -d '\r')"

# system
check uname-machine "x86_64" "$(run uname -m | tr -d '\r')"
# The child command depends on the target: a Windows binary sees the Windows
# PATH, so a Linux sleep is not available to it.
case "$BIN" in
*.exe) HANG="ping -n 10 127.0.0.1" ;;
*) HANG="sleep 5" ;;
esac
# shellcheck disable=SC2086
run timeout 1 $HANG >/dev/null 2>&1
checkcode timeout-expires 124 "$?"

# shell and policy
check sh-echo "hallo" "$(run sh -c 'echo hallo' | tr -d '\r')"
check sh-var "7" "$(run sh -c 'x=3; y=4; echo $((x+y))' | tr -d '\r')"
check sh-status "3" "$(run sh -c 'exit 3'; echo $?)"
# Joined short flags: ash and bash take "sh -lc cmd", and CI recipes and WSL
# calls are written that way (acmesh-q9am).
check sh-joined-flags "hallo" "$(run sh -lc 'echo hallo' | tr -d '\r')"
check sh-joined-errexit "ja" "$(run sh -ec 'false; echo danach' 2>/dev/null | grep -q danach && echo nein || echo ja)"
# A failing cd names the target first and without Go quotes (acmesh-u1ad).
check sh-cd-message "cd: /nichtes: No such file or directory" "$(run sh -c 'cd /nichtes' 2>&1 | tr -d '\r')"
# Job list and job kill come from mvdan 3.15; a job spec must reach its builtin
# while a process id stays with our handler (acmesh-21i6). The background
# command is a shell loop, so the case also holds on Windows, where there is no
# sleep. wait %1 answers 143 (128+SIGTERM) on both sides; jobs right after the
# kill can still say Running, so the check waits (acmesh-21i6).
check sh-jobs "ja" "$(run sh -c 'while true; do :; done & jobs' 2>/dev/null | grep -q Running && echo ja || echo nein)"
check sh-job-kill "143" "$(run sh -c 'while true; do :; done & kill %1; wait %1; echo $?' 2>/dev/null | tr -d '\r')"
# Pipes need Unix tools on PATH; a Windows binary would call the Windows ones.
case "$BIN" in
*.exe) ;;
*) check sh-pipe "2" "$(printf 'a\nb\na\n' | run sh -c 'sort | uniq -c | wc -l' | tr -d ' \r')" ;;
esac

POL="$WORK/policy.json"
mkdir -p "$WORK/work"
printf 'drin' > "$WORK/work/in.txt"
cat > "$POL" <<JSON
{"version":1,"read":["$WORK/work"],"write":["$WORK/work"],"network":[]}
JSON

case "$BIN" in
*.exe)
	# A policy cannot be enforced on Windows, and the binary refuses instead of
	# running unconfined.
	checkcode policy-refused 1 "$(AKMESH_POLICY="$POL" "$BIN" policy >/dev/null 2>&1; echo $?)"
	;;
*)
	check policy-active "0" "$(AKMESH_POLICY="$POL" "$BIN" policy >/dev/null 2>&1; echo $?)"
	check policy-shows-source "ja" "$(AKMESH_POLICY="$POL" "$BIN" policy 2>/dev/null | grep -q "$POL" && echo ja)"
	check policy-read-inside "drin" "$(AKMESH_POLICY="$POL" "$BIN" sh -c "cat $WORK/work/in.txt" 2>/dev/null | tr -d '\r')"
	check policy-blocks-read "ja" "$(AKMESH_POLICY="$POL" "$BIN" sh -c 'cat /etc/hostname' >/dev/null 2>&1 || echo ja)"
	check policy-blocks-write "ja" "$(AKMESH_POLICY="$POL" "$BIN" sh -c "echo x > $WORK/aussen.txt" >/dev/null 2>&1 || echo ja)"
	check policy-no-outside-file "ja" "$([ ! -f "$WORK/aussen.txt" ] && echo ja)"
	check policy-write-inside "ok" "$(AKMESH_POLICY="$POL" "$BIN" sh -c "echo ok > $WORK/work/neu.txt; cat $WORK/work/neu.txt" 2>/dev/null | tr -d '\r')"
	check policy-check-allowed "0" "$(AKMESH_POLICY="$POL" "$BIN" policy --check "$WORK/work/in.txt" >/dev/null 2>&1; echo $?)"
	check policy-check-denied "1" "$(AKMESH_POLICY="$POL" "$BIN" policy --check /etc/hostname >/dev/null 2>&1; echo $?)"
	# "Write implies read": a policy that names only the write path must still
	# allow reading it, because the write rule carries the read rights. Two runs,
	# one inside and one outside, so a policy that blocks everything cannot pass
	# this as a success.
	printf '{"version":1,"write":["%s"]}' "$WORK/work" > "$WORK/write-only.json"
	check policy-write-only-inside-allowed "0" "$(AKMESH_POLICY="$WORK/write-only.json" "$BIN" policy --check "$WORK/work/in.txt" >/dev/null 2>&1; echo $?)"
	check policy-write-only-outside-denied "1" "$(AKMESH_POLICY="$WORK/write-only.json" "$BIN" policy --check /etc/hostname >/dev/null 2>&1; echo $?)"
	if [ "$HAS_NET" = 1 ]; then
		check policy-blocks-network "ja" "$(AKMESH_POLICY="$POL" "$BIN" curl -s https://example.com >/dev/null 2>&1 || echo ja)"
		check policy-network-message "ja" "$(AKMESH_POLICY="$POL" "$BIN" curl -s https://example.com 2>&1 | grep -q 'does not allow network access' && echo ja)"
		check policy-blocks-sendmail "ja" "$(printf 'To: a@b\n\nx\n' | AKMESH_SMTP_HOST=example.com AKMESH_POLICY="$POL" "$BIN" sendmail -t >/dev/null 2>&1 || echo ja)"
	fi
	# A broken policy must stop the process instead of running unconfined.
	printf '{"version":9}' > "$WORK/broken.json"
	checkcode policy-broken-refused 1 "$(AKMESH_POLICY="$WORK/broken.json" "$BIN" echo x >/dev/null 2>&1; echo $?)"
	;;
esac

# --help before the parser (acmesh-py8): ten commands, of which five used to
# execute the word (hostname set it as the name, sync opened it as a file) and
# two read only its first letter. A command that answers with anything other
# than a usage line, or with a non-zero exit, is a regression.
for c in base64 wc touch hostname sync grep sed find cp tar; do
	check "help-$c-usage" "ja" "$(run "$c" --help 2>&1 | grep -qi '^usage:' && echo ja)"
	checkcode "help-$c-exit" 0 "$(run "$c" --help >/dev/null 2>&1; echo $?)"
done
check help-echo-usage "ja" "$(run echo --help 2>&1 | grep -qi '^usage:' && echo ja)"
check echo-help-literal "--help foo" "$(run echo --help foo | tr -d '\r')"

# The three certificate commands together, end to end (acmesh-pav, acmesh-vcl,
# acmesh-0kh): mkcert signs a leaf with its own CA, httpd serves it with TLS and
# certinfo reads the chain back. The Go tests cover each command's own behaviour
# with httptest; what only the real binary can show is that the CA file mkcert
# wrote is the one httpd hands out and certinfo reads.
CERT_DIR=$(mktemp -d)
tls_port=$((19200 + ($$ % 300)))
tls_try=0
while [ $tls_try -lt 20 ] && curl -sk -m 1 -o /dev/null "https://127.0.0.1:$tls_port/" 2>/dev/null; do
	tls_port=$((tls_port + 7))
	tls_try=$((tls_try + 1))
done
run mkcert -host localhost,127.0.0.1 -ca "$CERT_DIR/tca" -out "$CERT_DIR/tleaf" >/dev/null 2>&1
checkcode mkcert-exit 0 "$?"
check verify-ca-ok "OK" "$(run verify -ca "$CERT_DIR/tca-cert.pem" -host localhost "$CERT_DIR/tleaf-cert.pem" 2>&1 | cut -d: -f1)"
checkcode verify-wrong-host 1 "$(run verify -ca "$CERT_DIR/tca-cert.pem" -host falsch.test "$CERT_DIR/tleaf-cert.pem" >/dev/null 2>&1; echo $?)"
# Started directly, not through run(): with a shell function $! is the subshell,
# and killing it left the server running and holding the port (measured: seven
# orphans after four runs).
"$BIN" httpd -f -p 127.0.0.1:$tls_port -h "$CERT_DIR" -S "$CERT_DIR/tleaf-cert.pem" -K "$CERT_DIR/tleaf-key.pem" >/dev/null 2>&1 &
TLS_PID=$!
sleep 1
check certinfo-httpd-tls "localhost" "$(run certinfo 127.0.0.1:$tls_port 2>&1 | sed -n 's/^Subject: CN=\([^,]*\).*/\1/p' | head -1)"
kill $TLS_PID 2>/dev/null
wait $TLS_PID 2>/dev/null
pkill -f "httpd -f -p 127.0.0.1:$tls_port" 2>/dev/null
stop_code=200
stops=0
while [ $stops -lt 20 ]; do
  stop_code=$(curl -sk -m 2 -o /dev/null -w '%{http_code}' "https://127.0.0.1:$tls_port/" 2>/dev/null)
  [ "$stop_code" = "000" ] && break
  sleep 0.5
  stops=$((stops+1))
done
check tls-httpd-stopped "000" "$stop_code"

# A local CA: httpd signs a leaf per SNI name, so a name no public CA would ever
# certify gets a certificate the client can verify against that one root
# (acmesh-816). No -install here: the battery must not touch the system's trust
# store, so curl gets the root with --cacert.
CA_DIR=$(mktemp -d "${TMPDIR:-/tmp}/catest.XXXXXX")
run mkcert -host test1.local -ca "$CA_DIR/local" -ca-domains .local -out "$CA_DIR/leaf" >/dev/null 2>&1
CA_PORT=$((tls_port + 1))
crt=0
while [ $crt -lt 20 ] && curl -sk -m 1 -o /dev/null "https://127.0.0.1:$CA_PORT/" 2>/dev/null; do
  CA_PORT=$((CA_PORT + 7))
  crt=$((crt + 1))
done
printf 'sni-ok\n' > "$CA_DIR/index.html"
"$BIN" httpd -f -p 127.0.0.1:$CA_PORT -h "$CA_DIR" --tls-ca "$CA_DIR/local-cert.pem" -K "$CA_DIR/local-key.pem" >"$CA_DIR/srv.log" 2>&1 &
CA_PID=$!
tries=0
while [ $tries -lt 40 ]; do
  run curl -s -m 1 --cacert "$CA_DIR/local-cert.pem" --resolve "test1.local:$CA_PORT:127.0.0.1" "https://test1.local:$CA_PORT/index.html" 2>/dev/null | grep -q sni-ok && break
  sleep 0.5
  tries=$((tries+1))
done
check ca-sni-test1 "sni-ok" "$(run curl -s -m 5 --cacert "$CA_DIR/local-cert.pem" --resolve "test1.local:$CA_PORT:127.0.0.1" "https://test1.local:$CA_PORT/index.html" | tr -d '\r')"
check ca-sni-test2 "sni-ok" "$(run curl -s -m 5 --cacert "$CA_DIR/local-cert.pem" --resolve "test2.local:$CA_PORT:127.0.0.1" "https://test2.local:$CA_PORT/index.html" | tr -d '\r')"
# Both names are served by one process, so each leaf has to be for its own name.
# certinfo reaches the name with --resolve, without an /etc/hosts entry.
check ca-sni-two-leaves "test2.local" "$(run certinfo --resolve "test2.local:$CA_PORT:127.0.0.1" "test2.local:$CA_PORT" 2>/dev/null | grep -m1 '^DNS:' | grep -o 'test2\.local' | head -1)"
# A name outside the CA's constraints is refused in the handshake, not signed.
checkcode ca-sni-foreign 35 "$(run curl -s -m 5 --cacert "$CA_DIR/local-cert.pem" --resolve "example.com:$CA_PORT:127.0.0.1" "https://example.com:$CA_PORT/" >/dev/null 2>&1; echo $?)"
# The server logs the refusal on its own goroutine, so give it a moment: on
# Windows the line was not there yet when it was looked for once.
notice=0
nt=0
while [ $nt -lt 20 ]; do
  notice=$(grep -c 'not covered by the CA' "$CA_DIR/srv.log" 2>/dev/null)
  [ "$notice" = "0" ] || break
  sleep 0.5
  nt=$((nt+1))
done
check ca-sni-notice "1" "$notice"
kill $CA_PID 2>/dev/null
pkill -f "httpd -f -p 127.0.0.1:$CA_PORT" 2>/dev/null
rm -rf "$CA_DIR"

# A flood against a server of our own: the count is what matters, and the
# summary has to name it (acmesh-730).
FL_DIR=$(mktemp -d "${TMPDIR:-/tmp}/flood.XXXXXX")
printf 'flood\n' > "$FL_DIR/index.html"
FL_PORT=$((CA_PORT + 1))
frt=0
while [ $frt -lt 20 ] && curl -s -m 1 -o /dev/null "http://127.0.0.1:$FL_PORT/" 2>/dev/null; do
  FL_PORT=$((FL_PORT + 7))
  frt=$((frt + 1))
done
"$BIN" httpd -f -p 127.0.0.1:$FL_PORT -h "$FL_DIR" >/dev/null 2>&1 &
FL_PID=$!
tries=0
while [ $tries -lt 40 ]; do
  curl -s -m 1 "http://127.0.0.1:$FL_PORT/index.html" 2>/dev/null | grep -q flood && break
  sleep 0.5
  tries=$((tries+1))
done
FLOOD=$(run curl -Z --repeat 300 --parallel-max 50 "http://127.0.0.1:$FL_PORT/index.html" 2>&1 | tr -d '\r')
check curl-parallel-count "1" "$(printf '%s' "$FLOOD" | grep -c '300 requests, 0 failed')"
check curl-parallel-status "1" "$(printf '%s' "$FLOOD" | grep -c '200: 300')"
checkcode curl-parallel-unknownflags 2 "$(run curl -Z --repeat 0 "http://127.0.0.1:$FL_PORT/" >/dev/null 2>&1; echo $?)"
kill $FL_PID 2>/dev/null
pkill -f "httpd -f -p 127.0.0.1:$FL_PORT" 2>/dev/null
rm -rf "$FL_DIR"
rm -rf "$CERT_DIR"


# --- Benutzerwerkzeuge und rmdir (acmesh-uxf9). Die Konten laufen gegen eine
# Wegwerf-/etc unter AKMESH_ROOT: die Batterie darf das echte /etc nie anfassen.
if [ -z "$WINDOWS" ]; then
  UE="$WORK/urootetc"; mkdir -p "$UE/etc"
  printf 'root:x:0:0:root:/root:/bin/sh\n' > "$UE/etc/passwd"
  printf 'root:x:0:\nwheel:x:100:\n' > "$UE/etc/group"
  printf 'root:!:20781:0:99999:7:::\n' > "$UE/etc/shadow"
  AKMESH_ROOT="$UE" run addgroup -S apkgrp >/dev/null 2>&1
  check addgroup-system 'apkgrp:x:101:' "$(grep '^apkgrp:' "$UE/etc/group" | tr -d '\r')"
  check addgroup-dup-in-use '1' "$(AKMESH_ROOT="$UE" run addgroup -S apkgrp 2>&1 | tr -d '\r' | grep -c "group 'apkgrp' in use")"
  AKMESH_ROOT="$UE" run adduser -S -D -H -h /dev/null -s /sbin/nologin -G apkgrp svc >/dev/null 2>&1
  check adduser-script-line 'svc:x:100:101::/dev/null:/sbin/nologin' "$(grep '^svc:' "$UE/etc/passwd" | tr -d '\r')"
  check adduser-shadow-locked '1' "$(grep -c '^svc:!:' "$UE/etc/shadow" | tr -d '\r')"
  check delgroup-primary '1' "$(AKMESH_ROOT="$UE" run delgroup apkgrp 2>&1 | tr -d '\r' | grep -c "still has 'apkgrp' as their primary group")"
  checkcode delgroup-member 0 "$(AKMESH_ROOT="$UE" run delgroup svc apkgrp >/dev/null 2>&1; echo $?)"
  checkcode deluser 0 "$(AKMESH_ROOT="$UE" run deluser svc >/dev/null 2>&1; echo $?)"
  check deluser-shadow-gone '0' "$(grep -c '^svc:' "$UE/etc/shadow" | tr -d '\r')"

  mkdir -p rd/a/b
  run rmdir rd/a/b >/dev/null 2>&1
  check rmdir-empty '0' "$([ -d rd/a/b ] && echo 1 || echo 0)"
  mkdir -p pp/a/b; touch pp/keep
  check rmdir-parents '1' "$(run rmdir -p pp/a/b 2>&1 | tr -d '\r' | grep -c "failed to remove directory 'pp': Directory not empty")"
  check rmdir-parents-gone '0' "$([ -d pp/a ] && echo 1 || echo 0)"
  mkdir -p rne; touch rne/x
  check rmdir-nonempty-message '1' "$(run rmdir rne 2>&1 | tr -d '\r' | grep -c "failed to remove 'rne': Directory not empty")"
  checkcode rmdir-nonempty-status 1 "$(run rmdir rne >/dev/null 2>&1; echo $?)"
  checkcode rmdir-ignore-nonempty 0 "$(run rmdir --ignore-fail-on-non-empty rne >/dev/null 2>&1; echo $?)"
  check rmdir-missing-message '1' "$(run rmdir nix 2>&1 | tr -d '\r' | grep -c "failed to remove 'nix': No such file or directory")"
  check rmdir-missing-operand '1' "$(run rmdir 2>&1 | tr -d '\r' | grep -c 'rmdir: missing operand')"
fi


# --- apk (acmesh-xwcm): ein echtes Repo aus abuild liegt in
# internal/apkcmd/testdata/real. Die Pruefung installiert daraus in eine
# Wegwerf-Wurzel, mit und ohne Schluessel.
if [ -z "$WINDOWS" ]; then
  APKDIR="$WORK/apk"; mkdir -p "$APKDIR/repo/x86_64" "$APKDIR/root/etc/apk/keys"
  cp "$REPO_DIR"/internal/apkcmd/testdata/real/*.apk "$APKDIR/repo/x86_64/"
  cp "$REPO_DIR"/internal/apkcmd/testdata/real/APKINDEX.tar.gz "$APKDIR/repo/x86_64/"
  cp "$REPO_DIR"/internal/apkcmd/testdata/real/*.pub "$APKDIR/root/etc/apk/keys/"
  check apk-add-line '1' "$(run apk -p "$APKDIR/root" -X "$APKDIR/repo" add akmesh-hello 2>/dev/null | tr -d '\r' | grep -c "(1/1) Installing akmesh-hello (0.0.1-r0)")"
  check apk-file '1' "$(grep -c 'hallo aus dem eigenen paket' "$APKDIR/root/usr/bin/akmesh-hello" 2>/dev/null | tr -d '\r')"
  check apk-world 'akmesh-hello' "$(tr -d '\r' < "$APKDIR/root/etc/apk/world" 2>/dev/null)"
  check apk-installed-db '1' "$(grep -c '^P:akmesh-hello$' "$APKDIR/root/lib/apk/db/installed" 2>/dev/null | tr -d '\r')"
  check apk-info '1' "$(run apk -p "$APKDIR/root" info akmesh-hello 2>/dev/null | tr -d '\r' | grep -c 'hello from our own apk repository')"
  rm -f "$APKDIR/root/etc/apk/keys/"*.pub
  check apk-unsigned-refused '1' "$(run apk -p "$APKDIR/root" -X "$APKDIR/repo" add foo 2>&1 | tr -d '\r' | grep -c 'UNTRUSTED signature')"
  cp "$REPO_DIR"/internal/apkcmd/testdata/real/*.pub "$APKDIR/root/etc/apk/keys/"
  check apk-del '1' "$(run apk -p "$APKDIR/root" del akmesh-hello 2>/dev/null | tr -d '\r' | grep -c 'Purging akmesh-hello')"
  check apk-del-gone '0' "$([ -f "$APKDIR/root/usr/bin/akmesh-hello" ] && echo 1 || echo 0)"
fi


# --- apkbuild (acmesh-oolz): Paket und Index selbst bauen, dann mit unserem
# apk installieren. Kein podman, damit die Batterie ohne Container laeuft.
if [ -z "$WINDOWS" ]; then
  BD="$WORK/ab"; mkdir -p "$BD/src/usr/bin" "$BD/repo/x86_64" "$BD/root/etc/apk/keys"
  printf '#!/bin/sh\necho aus apkbuild\n' > "$BD/src/usr/bin/abhi"; chmod 755 "$BD/src/usr/bin/abhi"
  printf 'pkgname = abhi\npkgver = 1.2.3\npkgrel = 0\npkgdesc = gebaut in der Batterie\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$BD/manifest"
  run apkbuild keygen -o "$BD/bkey.rsa" >/dev/null 2>&1
  check apkbuild-keygen '1' "$([ -f "$BD/bkey.rsa" ] && [ -f "$BD/bkey.rsa.pub" ] && echo 1 || echo 0)"
  check apkbuild-build '1' "$(run apkbuild build --manifest "$BD/manifest" --source "$BD/src" -o "$BD/repo/x86_64" --key "$BD/bkey.rsa" 2>&1 | tr -d '\r' | grep -c 'abhi-1.2.3-r0.apk')"
  check apkbuild-index '1' "$(run apkbuild index -o "$BD/repo/x86_64/APKINDEX.tar.gz" "$BD"/repo/x86_64/*.apk --key "$BD/bkey.rsa" 2>&1 | tr -d '\r' | grep -c '1 packages')"
  cp "$BD/bkey.rsa.pub" "$BD/root/etc/apk/keys/"
  check apkbuild-install '1' "$(run apk -p "$BD/root" -X "$BD/repo" add abhi 2>&1 | tr -d '\r' | grep -c '(1/1) Installing abhi (1.2.3-r0)')"
  check apkbuild-run 'aus apkbuild' "$("$BD/root/usr/bin/abhi" 2>&1 | tr -d '\r')"
  mkdir -p "$BD/root2/etc/apk/keys" && cp "$BD/bkey.rsa.pub" "$BD/root2/etc/apk/keys/"
  printf 'x' | dd of="$BD/repo/x86_64/abhi-1.2.3-r0.apk" bs=1 seek=200 conv=notrunc 2>/dev/null
  run apk -p "$BD/root2" -X "$BD/repo" add abhi >/dev/null 2>&1
  check apkbuild-tamper-exit '1' "$([ $? -ne 0 ] && echo 1 || echo 0)"

  # Zwei Versionen im Repo, wie beim Rueckfall: der Pin muss die aeltere waehlen.
  B2="$WORK/ab2"; mkdir -p "$B2/src/usr/bin" "$B2/repo/x86_64" "$B2/r1/etc/apk/keys" "$B2/r2/etc/apk/keys"
  cp "$BD/src/usr/bin/abhi" "$B2/src/usr/bin/"
  cp "$BD/bkey.rsa.pub" "$B2/r1/etc/apk/keys/"; cp "$BD/bkey.rsa.pub" "$B2/r2/etc/apk/keys/"
  printf 'pkgname = abhi\npkgver = 2.0.0\npkgrel = 0\npkgdesc = zweite version\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$B2/manifest"
  run apkbuild build --manifest "$BD/manifest" --source "$BD/src" -o "$B2/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild build --manifest "$B2/manifest" --source "$B2/src" -o "$B2/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild index -o "$B2/repo/x86_64/APKINDEX.tar.gz" "$B2"/repo/x86_64/*.apk --key "$BD/bkey.rsa" >/dev/null 2>&1
  check apk-pin-newest '1' "$(run apk -p "$B2/r1" -X "$B2/repo" add abhi 2>&1 | tr -d '\r' | grep -c 'Installing abhi (2.0.0-r0)')"
  check apk-pin-older '1' "$(run apk -p "$B2/r2" -X "$B2/repo" add abhi=1.2.3-r0 2>&1 | tr -d '\r' | grep -c 'abhi (1.2.3-r0)')"
  check apk-pin-missing '1' "$(run apk -p "$B2/r2" -X "$B2/repo" add abhi=9.9.9-r0 2>&1 | tr -d '\r' | grep -c 'no such version')"

  # Skripte laufen durch unsere eigene Shell, Pfade im Zielbaum (acmesh-gk2i).
  S3="$WORK/ab3"; mkdir -p "$S3/src/usr/bin" "$S3/repo/x86_64" "$S3/r1/etc/apk/keys" "$S3/r2/etc/apk/keys"
  cp "$BD/src/usr/bin/abhi" "$S3/src/usr/bin/"
  cp "$BD/bkey.rsa.pub" "$S3/r1/etc/apk/keys/"; cp "$BD/bkey.rsa.pub" "$S3/r2/etc/apk/keys/"
  printf '#!/bin/sh\necho "post fuer $1" > /postinst.txt\n' > "$S3/post"; chmod 755 "$S3/post"
  printf 'pkgname = absc\npkgver = 1.0.0\npkgrel = 0\npkgdesc = mit skript\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\nscript = .post-install:%s/post\n' "$S3" > "$S3/manifest"
  run apkbuild build --manifest "$S3/manifest" --source "$S3/src" -o "$S3/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild index -o "$S3/repo/x86_64/APKINDEX.tar.gz" "$S3"/repo/x86_64/*.apk --key "$BD/bkey.rsa" >/dev/null 2>&1
  check apkbuild-script-executing '1' "$(run apk -p "$S3/r1" -X "$S3/repo" add absc 2>&1 | tr -d '\r' | grep -c 'Executing absc-1.0.0-r0.post-install')"
  check apkbuild-script-ran '1' "$([ -f "$S3/r1/postinst.txt" ] && echo 1 || echo 0)"
  check apkbuild-script-content 'post fuer 1.0.0-r0' "$(tr -d '\r' < "$S3/r1/postinst.txt" 2>/dev/null)"
  check apkbuild-script-no-host '0' "$([ -f /postinst.txt ] && echo 1 || echo 0)"
  run apk -p "$S3/r2" -X "$S3/repo" --no-scripts add absc >/dev/null 2>&1
  check apkbuild-script-skipped '0' "$([ -f "$S3/r2/postinst.txt" ] && echo 1 || echo 0)"

  # Kanaele (acmesh-ke0r): zwei Repos mit Etikett, Upgrade bleibt im Kanal,
  # Wechsel ist ein Handgriff ueber die Versionsangabe.
  C="$WORK/chan"; mkdir -p "$C/stable/src/usr/bin" "$C/stable/repo/x86_64" "$C/testing/src/usr/bin" "$C/testing/repo/x86_64" "$C/root/etc/apk/keys"
  cp "$BD/bkey.rsa.pub" "$C/root/etc/apk/keys/"
  printf '#!/bin/sh\necho eins\n' > "$C/stable/src/usr/bin/chabhi"; chmod 755 "$C/stable/src/usr/bin/chabhi"
  printf '#!/bin/sh\necho zwei\n' > "$C/testing/src/usr/bin/chabhi"; chmod 755 "$C/testing/src/usr/bin/chabhi"
  printf 'pkgname = chabhi\npkgver = 1.0.0\npkgrel = 0\npkgdesc = stable\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$C/stable/manifest"
  printf 'pkgname = chabhi\npkgver = 2.0.0\npkgrel = 0\npkgdesc = testing\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$C/testing/manifest"
  for ch in stable testing; do
    run apkbuild build --manifest "$C/$ch/manifest" --source "$C/$ch/src" -o "$C/$ch/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
    run apkbuild index -o "$C/$ch/repo/x86_64/APKINDEX.tar.gz" "$C/$ch"/repo/x86_64/*.apk --key "$BD/bkey.rsa" >/dev/null 2>&1
  done
  printf '@stable %s\n@testing %s\n' "$C/stable/repo" "$C/testing/repo" > "$C/root/etc/apk/repositories"
  check channel-add-in-channel '1' "$(run apk -p "$C/root" add chabhi@stable 2>&1 | tr -d '\r' | grep -c 'Installing chabhi (1.0.0-r0)')"
  check channel-world 'chabhi@stable' "$(tr -d '\r' < "$C/root/etc/apk/world")"
  check channel-upgrade-stays '1' "$(run apk -p "$C/root" upgrade 2>&1 | tr -d '\r' | grep -c 'nothing to upgrade')"
  check channel-switch '1' "$(run apk -p "$C/root" add chabhi@testing 2>&1 | tr -d '\r' | grep -c 'chabhi (1.0.0-r0 -> 2.0.0-r0)')"
  check channel-switch-world 'chabhi@testing' "$(tr -d '\r' < "$C/root/etc/apk/world")"
  check channel-run 'zwei' "$("$C/root/usr/bin/chabhi" 2>&1 | tr -d '\r')"

  # Lokale Datei installieren: "apk add ./paket.apk" (acmesh-ke0r-Nachtrag).
  L="$WORK/lok"; mkdir -p "$L/ok/etc/apk/keys" "$L/bad/etc/apk/keys" "$L/put/etc/apk/keys"
  cp "$BD/bkey.rsa.pub" "$L/ok/etc/apk/keys/"
  LAPK="$S3/repo/x86_64/absc-1.0.0-r0.apk"
  check apk-local-install '1' "$(run apk -p "$L/ok" --no-scripts add "$LAPK" 2>&1 | tr -d '\r' | grep -c 'Installing absc (1.0.0-r0)')"
  check apk-local-world 'absc' "$(tr -d '\r' < "$L/ok/etc/apk/world")"
  check apk-local-untrusted '1' "$(run apk -p "$L/bad" add "$LAPK" 2>&1 | tr -d '\r' | grep -c 'UNTRUSTED signature')"
  check apk-local-allow '1' "$(run apk -p "$L/put" --allow-untrusted --no-scripts add "$LAPK" 2>&1 | tr -d '\r' | grep -c 'Installing absc (1.0.0-r0)')"
  check apk-local-file '1' "$([ -f "$L/ok/usr/bin/abhi" ] && echo 1 || echo 0)"

  # upgrade mit lokaler Datei (Nachtrag 24.11.2026): das neue Paket liegt als
  # Datei vor, apk upgrade soll es einspielen statt "not found" zu sagen.
  U="$L/up"; mkdir -p "$U/etc/apk/keys" "$S3/repo2/x86_64"
  cp "$BD/bkey.rsa.pub" "$U/etc/apk/keys/"
  printf 'pkgname = absc\npkgver = 2.0.0\npkgrel = 0\npkgdesc = mit skript\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$S3/manifest2"
  run apkbuild build --manifest "$S3/manifest2" --source "$S3/src" -o "$S3/repo2/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$U" --no-scripts add "$LAPK" >/dev/null 2>&1
  NEW="$S3/repo2/x86_64/absc-2.0.0-r0.apk"
  check apk-upgrade-local '1' "$(run apk -p "$U" --no-scripts upgrade "$NEW" 2>&1 | tr -d '\r' | grep -c 'Upgrading absc (1.0.0-r0 -> 2.0.0-r0)')"
  check apk-upgrade-local-version '2.0.0-r0' "$(tr -d '\r' < "$U/lib/apk/db/installed" | grep -A1 '^P:absc$' | grep '^V:' | head -1 | cut -d: -f2)"
  check apk-update-local-note '1' "$(run apk -p "$U" update "$NEW" 2>&1 | tr -d '\r' | grep -c 'local package')"
  check apk-update-local-exit '0' "$(run apk -p "$U" update "$NEW" >/dev/null 2>&1; echo $?)"

  # Symlinks im Paket (Nachtrag 24.11.2026): apkbuild hatte sie stillschweigend
  # verworfen; jetzt landen sie im tar und im Zielbaum.
  SY="$WORK/sym"; mkdir -p "$SY/src/usr/bin" "$SY/repo/x86_64" "$SY/root/etc/apk/keys"
  printf '#!/bin/sh\necho sym\n' > "$SY/src/usr/bin/symziel"; chmod 755 "$SY/src/usr/bin/symziel"
  ln -sf /usr/bin/symziel "$SY/src/usr/bin/symlink" 2>/dev/null
  printf 'pkgname = symprog\npkgver = 1.0.0\npkgrel = 0\npkgdesc = mit symlink\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$SY/manifest"
  cp "$BD/bkey.rsa.pub" "$SY/root/etc/apk/keys/"
  run apkbuild build --manifest "$SY/manifest" --source "$SY/src" -o "$SY/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  check apkbuild-symlink-in-package '1' "$(tar tzf "$SY"/repo/x86_64/*.apk 2>/dev/null | grep -c 'usr/bin/symlink')"
  run apk -p "$SY/root" add "$SY"/repo/x86_64/symprog-1.0.0-r0.apk >/dev/null 2>&1
  check apk-symlink-installed '1' "$([ -L "$SY/root/usr/bin/symlink" ] && echo 1 || echo 0)"

  # Fremde Architektur wird abgelehnt (Nachtrag 24.11.2026): vorher installierte
  # ein aarch64-Paket klaglos in einen x86_64-Baum.
  AR="$WORK/arch"; mkdir -p "$AR/src/usr/bin" "$AR/repo/x86_64" "$AR/root/etc/apk/keys"
  printf 'x\n' > "$AR/src/usr/bin/arprog"
  printf 'pkgname = arprog\npkgver = 1.0.0\npkgrel = 0\npkgdesc = archtest\narch = aarch64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$AR/manifest"
  cp "$BD/bkey.rsa.pub" "$AR/root/etc/apk/keys/"
  run apkbuild build --manifest "$AR/manifest" --source "$AR/src" -o "$AR/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  check apk-foreign-arch '1' "$(run apk -p "$AR/root" add "$AR"/repo/x86_64/arprog-1.0.0-r0.apk 2>&1 | tr -d '\r' | grep -c 'package is for aarch64, this target is x86_64')"

  # Ersetzen und Trigger (acmesh-8h9j, 24.11.2026): ein Paket mit replaces
  # darf dessen Dateien uebernehmen, das ersetzte Paket bleibt wie bei apk
  # installiert; ein Trigger wartet auf Pfade.
  RT="$WORK/rep"; mkdir -p "$RT/root/etc/apk/keys" "$RT/repo/x86_64"
  cp "$BD/bkey.rsa.pub" "$RT/root/etc/apk/keys/"
  mkdir -p "$RT/o/usr/bin" "$RT/o/usr/share/doc" "$RT/n/usr/bin" "$RT/n/usr/share/doc"
  printf 'alt\n' > "$RT/o/usr/bin/oldtool"; printf 'alt-doku\n' > "$RT/o/usr/share/doc/old.txt"
  printf 'neu\n' > "$RT/n/usr/bin/oldtool"; printf 'neu-doku\n' > "$RT/n/usr/share/doc/new.txt"
  printf 'pkgname = oldtool\npkgver = 1.0.0\npkgrel = 0\npkgdesc = alt\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$RT/m1"
  printf 'pkgname = newtool\npkgver = 1.0.0\npkgrel = 0\npkgdesc = ersetzt\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\nreplaces = oldtool\n' > "$RT/m2"
  run apkbuild build --manifest "$RT/m1" --source "$RT/o" -o "$RT/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild build --manifest "$RT/m2" --source "$RT/n" -o "$RT/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$RT/root" add "$RT"/repo/x86_64/oldtool-1.0.0-r0.apk >/dev/null 2>&1
  run apk -p "$RT/root" add "$RT"/repo/x86_64/newtool-1.0.0-r0.apk >/dev/null 2>&1
  check apk-replaces-other-file-stays '1' "$([ -e "$RT/root/usr/share/doc/old.txt" ] && echo 1 || echo 0)"
  check apk-replaces-file-kept 'neu' "$(tr -d '\r' < "$RT/root/usr/bin/oldtool")"
  check apk-replaces-record-stays '1' "$($BIN apk -p "$RT/root" list 2>/dev/null | grep -c '^oldtool-')"
  mkdir -p "$RT/t/usr/bin" "$RT/w/usr/share/mime"; printf 't\n' > "$RT/t/usr/bin/trigtool"; printf 'm\n' > "$RT/w/usr/share/mime/new.xml"
  printf '#!/bin/sh\necho ran > /trigger.txt\n' > "$RT/trg.sh"; chmod 755 "$RT/trg.sh"
  printf 'pkgname = trigpkg\npkgver = 1.0.0\npkgrel = 0\npkgdesc = trigger\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\ntriggers = usr/share/mime\nscript = .trigger:%s/trg.sh\n' "$RT" > "$RT/m3"
  printf 'pkgname = writer\npkgver = 1.0.0\npkgrel = 0\npkgdesc = schreibt\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' > "$RT/m4"
  run apkbuild build --manifest "$RT/m3" --source "$RT/t" -o "$RT/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild build --manifest "$RT/m4" --source "$RT/w" -o "$RT/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$RT/root" add "$RT"/repo/x86_64/trigpkg-1.0.0-r0.apk >/dev/null 2>&1
  check apk-trigger-quiet-own '0' "$([ -e "$RT/root/trigger.txt" ] && echo 1 || echo 0)"
  run apk -p "$RT/root" add "$RT"/repo/x86_64/writer-1.0.0-r0.apk >/dev/null 2>&1
  check apk-trigger-fires 'ran' "$(tr -d '\r' < "$RT/root/trigger.txt" 2>/dev/null)"

  # PS4 im xtrace (acmesh-89s9, 24.11.2026): mvdan schreibt fest "+ ", PS4 muss
  # aber gelten.
  check sh-ps4 '1' "$(printf 'PS4="T> "\nset -x\necho hi\n' | $BIN sh 2>&1 | tr -d '\r' | grep -c '^T> echo hi')"

  # Versionsoperatoren, Konflikte und Trigger (acmesh-gk2i, 24.11.2026).
  V="$WORK/vers"; mkdir -p "$V/root/etc/apk/keys" "$V/repo/x86_64"
  cp "$BD/bkey.rsa.pub" "$V/root/etc/apk/keys/"
  for ver in 1.0.0 2.0.0; do
    mkdir -p "$V/src$ver/usr/lib"
    printf 'basis %s\n' "$ver" > "$V/src$ver/usr/lib/basis"
    printf 'pkgname = depbase\npkgver = %s\npkgrel = 0\npkgdesc = basis\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\n' "$ver" > "$V/man$ver"
    run apkbuild build --manifest "$V/man$ver" --source "$V/src$ver" -o "$V/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  done
  mkdir -p "$V/srcop/usr/bin"; printf 'x\n' > "$V/srcop/usr/bin/op"
  printf '#!/bin/sh\necho trigger lief > /trigger.txt\n' > "$V/trigger"; chmod 755 "$V/trigger"
  printf 'pkgname = depop\npkgver = 1.0.0\npkgrel = 0\npkgdesc = braucht neu\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\ndepends = depbase>=2.0.0\ntriggers = usr/bin\nscript = .trigger:%s/trigger\n' "$V" > "$V/manop"
  run apkbuild build --manifest "$V/manop" --source "$V/srcop" -o "$V/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild index -o "$V/repo/x86_64/APKINDEX.tar.gz" "$V"/repo/x86_64/*.apk --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$V/root" -X "$V/repo" add depop >/dev/null 2>&1
  check apk-version-operator '2.0.0-r0' "$(tr -d '\r' < "$V/root/lib/apk/db/installed" | grep -A1 '^P:depbase$' | grep '^V:' | head -1 | cut -d: -f2)"
  check apk-trigger-ran '1' "$([ -f "$V/root/trigger.txt" ] && echo 1 || echo 0)"
  check apk-trigger-content 'trigger lief' "$(tr -d '\r' < "$V/root/trigger.txt" 2>/dev/null)"
  mkdir -p "$V/root2/etc/apk/keys"; cp "$BD/bkey.rsa.pub" "$V/root2/etc/apk/keys/"
  check apk-version-unsatisfied '1' "$(run apk -p "$V/root2" -X "$V/repo" add 'depbase>9.0' 2>&1 | tr -d '\r' | grep -c 'no package satisfies >9.0')"

  # Deinstallationsskript und Geraeteknoten-Hinweis (acmesh-gk2i, 24.11.2026).
  DZ="$WORK/deinst"; mkdir -p "$DZ/root/etc/apk/keys" "$DZ/repo/x86_64" "$DZ/src/usr/bin"
  cp "$BD/bkey.rsa.pub" "$DZ/root/etc/apk/keys/"
  printf 'x\n' > "$DZ/src/usr/bin/deinstprog"
  printf '#!/bin/sh\necho weg > /deinstall.txt\n' > "$DZ/post-deinstall"; chmod 755 "$DZ/post-deinstall"
  printf 'pkgname = deinstprog\npkgver = 1.0.0\npkgrel = 0\npkgdesc = deinstall\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\nscript = .post-deinstall:%s/post-deinstall\n' "$DZ" > "$DZ/manifest"
  run apkbuild build --manifest "$DZ/manifest" --source "$DZ/src" -o "$DZ/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apkbuild index -o "$DZ/repo/x86_64/APKINDEX.tar.gz" "$DZ"/repo/x86_64/*.apk --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$DZ/root" -X "$DZ/repo" add deinstprog >/dev/null 2>&1
  check apk-deinstall-stored '1' "$(ls "$DZ/root/lib/apk/db/scripts" 2>/dev/null | grep -c 'deinstprog-1.0.0-r0.post-deinstall')"
  run apk -p "$DZ/root" del deinstprog >/dev/null 2>&1
  check apk-deinstall-ran '1' "$([ -f "$DZ/root/deinstall.txt" ] && echo 1 || echo 0)"
  check apk-deinstall-removed '0' "$(ls "$DZ/root/lib/apk/db/scripts" 2>/dev/null | grep -c 'deinstall')"

  # Skript ruft ein Programm, das der Zielbaum nicht hat (acmesh-3vco, 24.11.2026):
  # der Name kommt aus unserem eigenen Werkzeugkasten, die Pfade sind schon
  # in den Zielbaum geschrieben.
  OT="$WORK/owntool"; mkdir -p "$OT/root/etc/apk/keys" "$OT/repo/x86_64" "$OT/src/usr/bin"
  cp "$BD/bkey.rsa.pub" "$OT/root/etc/apk/keys/"
  printf 'x\n' > "$OT/src/usr/bin/otprog"
  printf '#!/bin/sh\nmkdir -p /var/lib/owntool\necho ok > /owntool.txt\n' > "$OT/script"; chmod 755 "$OT/script"
  printf 'pkgname = otprog\npkgver = 1.0.0\npkgrel = 0\npkgdesc = eigener befehl\narch = x86_64\nlicense = MIT\nsource_date_epoch = 1764000000\nscript = .post-install:%s/script\n' "$OT" > "$OT/manifest"
  run apkbuild build --manifest "$OT/manifest" --source "$OT/src" -o "$OT/repo/x86_64" --key "$BD/bkey.rsa" >/dev/null 2>&1
  run apk -p "$OT/root" add "$OT"/repo/x86_64/otprog-1.0.0-r0.apk >/dev/null 2>&1
  # The script uses mkdir, a command of the socket binary: akmesh-shell depends
  # on akmesh for the commands a script calls. A build without the socket cannot
  # prove this check, and pretending it passed would hide the dependency.
  if "$BIN" mkdir -p "$WORK/mkprobe" >/dev/null 2>&1 && [ -d "$WORK/mkprobe" ]; then
    check apk-script-own-mkdir '1' "$([ -d "$OT/root/var/lib/owntool" ] && echo 1 || echo 0)"
  fi
  check apk-script-own-redirect 'ok' "$(tr -d '\r' < "$OT/root/owntool.txt" 2>/dev/null)"

  # Waechter (acmesh-2p44): ein Rueckfall, dann Stillstand. Nachgemachtes apk,
  # damit die Batterie ohne Netz und ohne Container laeuft.
  G="$WORK/guard"; mkdir -p "$G/root/lib/apk/db" "$G/root/etc/apk" "$G/bin"
  printf 'P:gtest\nV:1.0.0-r0\nA:x86_64\nS:1\nI:1\n\n' > "$G/root/lib/apk/db/installed"
  printf 'gtest@stable\n' > "$G/root/etc/apk/world"
  printf '#!/bin/sh\necho "$*" >> %s/calls.log\ndb="$2/lib/apk/db/installed"\ncase "$*" in\n *upgrade*) sed -i "s/^V:1.0.0-r0/V:2.0.0-r0/" "$db" ;;\n *"add gtest@stable=1.0.0-r0"*) sed -i "s/^V:2.0.0-r0/V:1.0.0-r0/" "$db" ;;\nesac\nexit 0\n' "$G" > "$G/bin/apk"; chmod 755 "$G/bin/apk"
  printf '{"zeit":"2026-11-24T10:00:00Z","host":"h","paket":"gtest","version":"1.0.0-r0","ergebnis":"ok","health":"ok"}\n' > "$G/bericht.jsonl"
  run apkguard -p "$G/root" -o "$G/bericht.jsonl" --apk "$G/bin/apk" --health 'exit 1' >/dev/null 2>&1
  check apkguard-exit '1' "$([ $? -ne 0 ] && echo 1 || echo 0)"
  check apkguard-rollback '1' "$(grep -c 'add gtest@stable=1.0.0-r0' "$G/calls.log")"
  check apkguard-state '1' "$(grep -c '"rollback_used":true' "$G/bericht.jsonl.state")"
  check apkguard-report-fail '1' "$(tail -1 "$G/bericht.jsonl" | grep -c '"health":"fail"')"
  : > "$G/calls.log"
  run apkguard -p "$G/root" -o "$G/bericht.jsonl" --apk "$G/bin/apk" --health 'exit 1' >/dev/null 2>&1
  check apkguard-no-second-rollback '0' "$(grep -c 'add gtest@' "$G/calls.log")"
fi


# --- apkreport (acmesh-slyv): Bericht je Rechner, eine JSON-Zeile pro Paket.
if [ -z "$WINDOWS" ]; then
  RP="$WORK/rep"; mkdir -p "$RP/root/lib/apk/db" "$RP/root/etc/apk"
  printf 'P:rotest\nV:2.0.0-r0\nA:x86_64\nS:966\nI:28\n\nP:anderes\nV:1.0.0-r0\nA:x86_64\nS:100\nI:10\n\n' > "$RP/root/lib/apk/db/installed"
  printf 'rotest@stable\n' > "$RP/root/etc/apk/world"
  check apkreport-lines '2' "$(run apkreport -p "$RP/root" -q 2>/dev/null | wc -l | tr -d ' \r')"
  check apkreport-json '2' "$(run apkreport -p "$RP/root" -q 2>/dev/null | grep -c '^{.*"paket":"[a-z]*".*}$')"
  check apkreport-kanal '1' "$(run apkreport -p "$RP/root" -q 2>/dev/null | grep '"paket":"rotest"' | grep -c '"kanal":"stable"')"
  check apkreport-writes-file '1' "$(run apkreport -p "$RP/root" -o "$RP/b.jsonl" -q 2>/dev/null; [ -s "$RP/b.jsonl" ] && echo 1 || echo 0)"
  check apkreport-vorher '2.0.0-r0' "$(printf 'P:rotest\nV:3.0.0-r0\nA:x86_64\nS:966\nI:28\n\n' > "$RP/root/lib/apk/db/installed"; run apkreport -p "$RP/root" -o "$RP/b.jsonl" --health ok -q 2>/dev/null; tail -1 "$RP/b.jsonl" | sed -n 's/.*"vorher":"\([^"]*\)".*/\1/p')"
fi

# --- Services (acmesh-rk8i): the booted system. Before this block existed the
# group had no checks at all, which is how a broken daemon stays invisible.
if [ -z "$WINDOWS" ]; then
  for n in init getty login crond syslogd logger logread; do
    check "$n-help" "0" "$(run "$n" -h >/dev/null 2>&1; echo $?)"
  done

  # logread reads what the daemon stored, and -n takes the tail.
  SVD="$WORK/svc"; mkdir -p "$SVD"
  printf '<13>Nov 25 12:00:00 host prog: erste\n<13>Nov 25 12:00:01 host prog: zweite\n' > "$SVD/log.txt"
  check logread-all "2" "$(run logread -O "$SVD/log.txt" 2>/dev/null | grep -c 'prog:')"
  check logread-tail "zweite" "$(run logread -n 1 -O "$SVD/log.txt" 2>/dev/null | tr -d '\r' | sed -n 's/.*prog: \(.*\)/\1/p')"

  # A broken crontab is a clear refusal with the line, not a silent empty daemon.
  printf 'kaputte zeile\n' > "$SVD/ct.txt"
  check crond-bad-line "1" "$(run crond -c "$SVD/ct.txt" -n >/dev/null 2>&1; echo $?)"
  check crond-bad-line-names-it "1" "$(run crond -c "$SVD/ct.txt" -n 2>&1 | grep -c 'line 1')"

  # logger without a socket is an error, not a message that vanishes.
  check logger-no-socket "1" "$(run logger -S "$SVD/kein-sock" hallo >/dev/null 2>&1; echo $?)"

  # The whole chain in one go: the daemon listens, logger sends, logread reads.
  # Not through run: $! would be the subshell of the function, and kill would
  # leave the daemon behind.
  "$BIN" syslogd -S "$SVD/sock" -O "$SVD/messages" >/dev/null 2>&1 &
  SV_PID=$!
  sv_wait=0
  while [ ! -S "$SVD/sock" ] && [ $sv_wait -lt 40 ]; do sleep 0.1; sv_wait=$((sv_wait+1)); done
  run logger -S "$SVD/sock" -t probe "hallo welt" >/dev/null 2>&1
  sleep 0.3
  check syslogd-chain "1" "$(run logread -O "$SVD/messages" 2>/dev/null | grep -c 'probe.*hallo welt')"
  run kill "$SV_PID" >/dev/null 2>&1
  kill "$SV_PID" 2>/dev/null
  wait "$SV_PID" 2>/dev/null
  rm -rf "$SVD"
fi

# --- the release number (docs/design/release.md) -----------------------------
# Every binary of a tree answers the same --version, and -V is the short form.
VER_OUT=$("$BIN" --version 2>&1); VER_RC=$?
checkcode version-flag-status "0" "$VER_RC"
check version-flag-shape "1" "$(printf '%s\n' "$VER_OUT" | grep -cE '^(akmesh|akmesh-[a-z]+|bssdsh) (v[0-9]+\.[0-9]+\.[0-9]+|dev)$')"
check version-short-agrees "1" "$([ "$("$BIN" -V 2>&1)" = "$VER_OUT" ] && echo 1 || echo 0)"
# "ls --version" is still ls: a command name does not lose its own flags.
check version-leaves-command-alone "0" "$("$BIN" ls --version 2>&1 | grep -cE '^(akmesh|akmesh-[a-z]+) (v[0-9]|dev)$')"

# --- the dispatcher's own answers -------------------------------------------
# A bare call is the list, not a failure: rc 0, list on stdout, nothing on
# stderr. A mistyped name still fails with the message and the list, on stderr.
BARE_OUT=$("$BIN" 2>/tmp/akmesh-bare-err.$$); BARE_RC=$?
checkcode bare-call-status "0" "$BARE_RC"
check bare-call-quiet "0" "$(wc -l </tmp/akmesh-bare-err.$$ | tr -d ' ')"
check bare-call-lists "1" "$(printf '%s\n' "$BARE_OUT" | grep -c 'Supported commands are:')"
check bare-call-many "1" "$([ "$(printf '%s\n' "$BARE_OUT" | wc -l)" -gt 100 ] && echo 1 || echo 0)"
rm -f /tmp/akmesh-bare-err.$$

"$BIN" no-such-command >/dev/null 2>/tmp/akmesh-bad-err.$$; BAD_RC=$?
checkcode unknown-call-status "1" "$BAD_RC"
check unknown-call-names-it "1" "$(grep -c 'command is not present in' /tmp/akmesh-bad-err.$$ || true)"
check unknown-call-lists "1" "$(grep -c 'Supported commands are:' /tmp/akmesh-bad-err.$$ || true)"
rm -f /tmp/akmesh-bad-err.$$

case "$BIN" in
*.exe) ;;
*)
	# The symlink form is Linux-only; the plain name must reach the command.
	ln -sf "$(cd "$(dirname "$BIN")" && pwd)/$(basename "$BIN")" /tmp/akmesh-ln-$$
	check symlink-form "/root/akmesh/README.md" "$(/tmp/akmesh-ln-$$ ls /root/akmesh/README.md 2>&1)"
	rm -f /tmp/akmesh-ln-$$
	;;
esac

printf '%d checks, %d failures\n' "$checks" "$fails"
[ -z "$GROUP" ] || printf '%d skipped (group %s)\n' "$skipped" "$GROUP"
[ "$fails" -eq 0 ]
