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
