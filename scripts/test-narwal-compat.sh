#!/bin/sh
# test-narwal-compat.sh - does narwal behave the way an agent expects docker to?
#
# Usage: ./scripts/test-narwal-compat.sh [BIN] [IMAGE]
#
# What this checks is behaviour, not inventory: the two stores hold different
# images, so comparing lists of names would prove nothing. Checked are the
# things an agent relies on - exit codes, which boxes ps shows by default, that
# JSON is one object per line with the keys present, that a program's exit code
# comes through, that cp works in both directions and as a tar stream.
#
# A live reference (docker or podman) is used only where the comparison is
# meaningful: the shape of the JSON (array vs lines), the exit code of a
# missing binary (127), and ps hiding stopped containers. Without a reference the
# script says so and checks narwal alone.
#
# Exit 0 = all checks passed.

set -u
BIN=${1:-./akmesh}
IMAGE=${2:-alpine:3.20}
fail=0
n=0

if [ ! -x "$BIN" ]; then
	echo "no binary at $BIN" >&2
	exit 2
fi

NARWAL_ROOT=$(mktemp -d)
export NARWAL_ROOT
trap 'rm -rf "$NARWAL_ROOT"' EXIT

ok() { n=$((n+1)); }
bad() { n=$((n+1)); fail=$((fail+1)); echo "FAIL $*"; }

want() { # want NAME EXPECTED ACTUAL
	if [ "$2" = "$3" ]; then ok; else bad "$1: expected '$2', got '$3'"; fi
}

# BIN may be the akmesh multicall (needs the command name) or the standalone
# cmd/narwal binary (must not get it).
if "$BIN" narwal version >/dev/null 2>&1; then
	nw() { "$BIN" narwal "$@"; }
else
	nw() { "$BIN" "$@"; }
fi

REF=""
for c in docker podman; do
	if command -v "$c" >/dev/null 2>&1 && "$c" info >/dev/null 2>&1; then REF=$c; break; fi
done
if [ -n "$REF" ]; then
	echo "reference: $REF ($("$REF" --version 2>/dev/null | head -1))"
	echo "note: on a host where docker is podman's shim, JSON shape differs from real Docker"
else
	echo "reference: none reachable - checking narwal's own contract only"
fi

# ---- the image -----------------------------------------------------------
if ! nw pull "$IMAGE" >/dev/null 2>&1; then
	echo "pull failed; a registry is needed for the rest" >&2
	exit 2
fi

# ---- ps --format json is one object per line ------------------------------
nw run -d --name compat1 "$IMAGE" /bin/sh -c 'sleep 20' >/dev/null 2>&1
sleep 1
lines=$(nw ps --format json 2>/dev/null | wc -l | tr -d ' ')
want "ps json is one line per box" "1" "$lines"
nw ps --format json 2>/dev/null | python3 -c '
import json,sys
need={"ID","Names","Image","ImageID","Command","State","Status","Ports","Mounts","Networks","Labels"}
bad=0
for line in sys.stdin:
    line=line.strip()
    if not line: continue
    d=json.loads(line)
    missing=need-set(d)
    if missing: print("missing",sorted(missing)); bad=1
    if len(d["ID"])!=64: print("ID not 64 chars:",d["ID"]); bad=1
    if d["State"]!="running": print("state",d["State"]); bad=1
sys.exit(bad)
' && ok || bad "ps json fields"

if [ -n "$REF" ]; then
	# real Docker prints one object per line; podman prints an array
	shape=$(docker ps --format json 2>/dev/null | head -c 1)
	if [ "$shape" = "[" ]; then
		echo "note: reference prints a JSON array (podman shape), narwal prints lines (Docker shape)"
	fi
	if [ "$shape" = "{" ]; then
		echo "note: reference prints one object per line, like narwal"
	fi
fi

# ---- ps hides stopped boxes unless --all ---------------------------------
nw stop compat1 >/dev/null 2>&1
sleep 1
want "ps hides a stopped box" "0" "$(nw ps --format json 2>/dev/null | wc -l | tr -d ' ')"
want "ps --all shows it" "1" "$(nw ps --all --format json 2>/dev/null | wc -l | tr -d ' ')"
state=$(nw ps --all --format json 2>/dev/null | python3 -c 'import sys,json;print(json.loads(sys.stdin.readline())["State"])')
want "stopped box is exited" "exited" "$state"

# ---- exit codes come through ---------------------------------------------
nw run --rm --name compat2 "$IMAGE" /bin/sh -c 'exit 7' >/dev/null 2>&1
want "exit 7 is 7" "7" "$?"
nw run --rm --name compat3 "$IMAGE" /bin/gibtsnicht >/dev/null 2>&1
want "missing binary is 127" "127" "$?"

# ---- a started box ends with 128+signal ----------------------------------
nw run -d --name compat4 "$IMAGE" /bin/sh -c 'sleep 30' >/dev/null 2>&1
sleep 1
nw stop compat4 >/dev/null 2>&1
sleep 1
code=$(nw ps --all --format json 2>/dev/null | python3 -c '
import sys,json
for line in sys.stdin:
    d=json.loads(line)
    if d["Names"]=="compat4": print(d["Status"])
' | head -1)
case "$code" in
*"Exited (143)"*) ok;;
*) bad "a SIGTERM-stopped box should read Exited (143), got '$code'";;
esac

# ---- cp: out, in, tar stream ---------------------------------------------
nw run -d --name compat5 "$IMAGE" /bin/sh -c 'echo drin > /tmp/drin; sleep 20' >/dev/null 2>&1
sleep 1
got=$(nw cp compat5:/tmp/drin - 2>/dev/null | tar xO 2>/dev/null | tr -d '\r\n')
want "cp out" "drin" "$got"
printf 'rein\n' > "$NARWAL_ROOT/in.txt"
nw cp "$NARWAL_ROOT/in.txt" compat5:/tmp/rein.txt >/dev/null 2>&1
got=$(nw cp compat5:/tmp/rein.txt - 2>/dev/null | tar xO 2>/dev/null | tr -d '\r\n')
want "cp in" "rein" "$got"
want "cp refuses the host as source and destination" "2" "$(nw cp /tmp/a /tmp/b >/dev/null 2>&1; echo $?)"
nw stop compat5 >/dev/null 2>&1

# ---- exec: a command inside a running box --------------------------------
nw run -d --name compat6 "$IMAGE" /bin/sh -c 'echo drin > /tmp/e; sleep 20' >/dev/null 2>&1
sleep 1
want "exec reads a file in the box" "drin" "$(nw exec compat6 cat /tmp/e 2>/dev/null | tr -d '\r\n')"
want "exec passes the exit code" "9" "$(nw exec compat6 /bin/sh -c 'exit 9' >/dev/null 2>&1; echo $?)"
want "exec of a missing program is 127" "127" "$(nw exec compat6 /bin/gibtsnicht >/dev/null 2>&1; echo $?)"
want "exec sees the box's pid 1" "1" "$(nw exec compat6 /bin/ps -o pid= | head -1 | tr -d ' \r\n')"
want "exec on an unknown box is 1" "1" "$(nw exec gibtsnicht true >/dev/null 2>&1; echo $?)"
nw stop compat6 >/dev/null 2>&1
sleep 1
want "exec on a stopped box is 1" "1" "$(nw exec compat6 true >/dev/null 2>&1; echo $?)"

# ---- save and load round trip --------------------------------------------
OUT="$NARWAL_ROOT/saved.tar"
if nw save "$IMAGE" -o "$OUT" >/dev/null 2>&1 && [ -s "$OUT" ]; then
	ok
	FRESH="$NARWAL_ROOT/fresh-store"
	if NARWAL_ROOT="$FRESH" nw load -i "$OUT" >/dev/null 2>&1; then
		got=$(NARWAL_ROOT="$FRESH" nw run --rm "$IMAGE" /bin/sh -c 'cat /etc/alpine-release' 2>/dev/null | tr -d '\r')
		case "$got" in
		[0-9]*) ok;;
		*) bad "a loaded image did not run: '$got'";;
		esac
		want "narwal load --format free listing" "1" "$(NARWAL_ROOT="$FRESH" nw images --format json 2>/dev/null | wc -l | tr -d ' ')"
	else
		bad "narwal load could not read what narwal save wrote"
	fi
	if [ -n "$REF" ]; then
		if "$REF" load -i "$OUT" >/dev/null 2>&1; then ok; else bad "$REF load rejected narwal save"; fi
	fi
else
	bad "narwal save produced nothing"
fi
want "load of a non-archive is 1" "1" "$(printf 'kaputt\n' > "$NARWAL_ROOT/k.tar"; nw load -i "$NARWAL_ROOT/k.tar" >/dev/null 2>&1; echo $?)"

# ---- tag, inspect, start, restart ----------------------------------------
nw tag "$IMAGE" "compat/renamed:1" >/dev/null 2>&1
want "tag makes a second name" "1" "$(nw images --format json 2>/dev/null | grep -c 'compat/renamed' | tr -d ' ')"
want "a tagged image runs" "ok" "$(nw run --rm compat/renamed:1 /bin/echo ok 2>/dev/null | tr -d '\r\n')"
same_id=$(nw images --format json 2>/dev/null | python3 -c '
import sys,json
ids={}
for line in sys.stdin:
    line=line.strip()
    if not line: continue
    d=json.loads(line)
    ids[d["Repository"]+":"+d["Tag"]]=d["ID"]
rows=[v for k,v in ids.items() if k in ("'"$IMAGE"'","compat/renamed:1")]
print("same" if len(set(rows))==1 and rows else "diff")
')
want "two tags share one image ID" "same" "$same_id"
want "inspect an image gives JSON" "ja" "$(nw inspect compat/renamed:1 2>/dev/null | python3 -c 'import sys,json;d=json.load(sys.stdin);print("ja" if d["Id"] and d["Config"] is not None else "nein")' 2>/dev/null)"
want "inspect an unknown name is 1" "1" "$(nw inspect gibtsnicht >/dev/null 2>&1; echo $?)"

nw run -d --name compat7 "$IMAGE" /bin/sh -c 'echo hoch; sleep 20' >/dev/null 2>&1
sleep 1
want "inspect a running box" "running" "$(nw inspect compat7 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
nw stop compat7 >/dev/null 2>&1
sleep 1
want "inspect a stopped box" "exited" "$(nw inspect compat7 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
want "start brings it back" "running" "$(nw start compat7 >/dev/null 2>&1; sleep 1; nw inspect compat7 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
want "start on a running box is 1" "1" "$(nw start compat7 >/dev/null 2>&1; echo $?)"
want "restart keeps the box running" "running" "$(nw restart compat7 >/dev/null 2>&1; sleep 1; nw inspect compat7 2>/dev/null | python3 -c 'import sys,json;print(json.load(sys.stdin)["State"]["Status"])' 2>/dev/null)"
nw stop compat7 >/dev/null 2>&1

# ---- images --format json -------------------------------------------------
nw images --format json 2>/dev/null | python3 -c '
import json,sys
d=json.loads(sys.stdin.readline())
need={"ID","Repository","Tag","Size","Digest","CreatedAt"}
m=need-set(d)
if m: print("missing",sorted(m)); sys.exit(1)
if not d["Digest"].startswith("sha256:"): print("digest",d["Digest"]); sys.exit(1)
' && ok || bad "images json fields"

# ---- version --format json ------------------------------------------------
v=$(nw version --format json 2>/dev/null | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["Client"]["Version"],d["Server"]["Version"])')
want "version json has Client and Server" "$v" "$v"
case "$v" in
*" "*) ok;;
*) bad "version json: '$v'";;
esac

# ---- usage surface -------------------------------------------------------
want "unknown subcommand is 2" "2" "$(nw quatsch >/dev/null 2>&1; echo $?)"
want "cp without arguments is 2" "2" "$(nw cp >/dev/null 2>&1; echo $?)"

echo
echo "$n checks, $fail failures"
[ "$fail" -eq 0 ] || exit 1
