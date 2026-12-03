#!/bin/sh
# Live-Test fuer das Box-Netz. Braucht root (Bridge, veth) und ein Linux mit
# /proc. Legt sein eigenes NARWAL_ROOT unter einem temporaeren Verzeichnis an,
# raeumt Bridge und Verzeichnis am Ende ab und laesst den Host-Firewallzustand
# unveraendert (kein --egress hier).
#
# Aufruf: ./scripts/test-narwal-net.sh ./akmesh
set -u

BIN=${1:-./akmesh}
if [ ! -x "$BIN" ]; then
	echo "kein Binary: $BIN" >&2
	exit 1
fi
if [ "$(id -u)" != 0 ]; then
	echo "boxnet braucht root (Bridge und veth); als root erneut starten" >&2
	exit 77
fi

WORK=$(mktemp -d)
export NARWAL_ROOT="$WORK/narwal"
NETNAME=bolt0
SUBNET=10.77.0.0/16
BRIDGE=nwbolt0
fails=0
checks=0

check() {
	checks=$((checks + 1))
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		fails=$((fails + 1))
		printf 'FAIL %s: erwartet [%s], bekam [%s]\n' "$1" "$2" "$3"
		"$BIN" narwal ps --all 2>&1 | sed 's/^/     ps: /'
		printf '     hosts n1: %s\n' "$("$BIN" narwal exec n1 cat /etc/hosts 2>/dev/null | tr '\n' '|')"
		printf '     ip n2: %s\n' "$("$BIN" narwal exec n2 ip -4 addr show eth0 2>/dev/null | sed -n 2p)"
		printf '     ping n1->n2: %s\n' "$("$BIN" narwal exec n1 ping -c1 -W2 n2 2>&1 | tr '\n' '|')"
		printf '     ip n1: %s\n' "$("$BIN" narwal exec n1 ip -4 addr show eth0 2>/dev/null | sed -n 2p)"
		for b in n1 n2 nweb; do
			[ -d "$NARWAL_ROOT/boxes/$b" ] && printf '     %s log: %s\n' "$b" "$(tail -2 "$NARWAL_ROOT/boxes/$b/log" 2>/dev/null | tr '\n' '|')"
		done
	fi
}

waitping() {
	# pingt bis zu 5 s, weil die Box ihre Adresse erst nach dem veth-Anlegen setzt
	i=0
	while [ $i -lt 17 ]; do
		if "$BIN" narwal exec "$1" ping -c1 -W1 "$2" 2>/dev/null | grep -q '1 packets received'; then
			return 0
		fi
		i=$((i + 1))
		sleep 0.3
	done
	return 1
}

cleanup() {
	for b in n1 n2 nweb; do
		"$BIN" narwal rm "$b" >/dev/null 2>&1
	done
	"$BIN" narwal net-down --net "$NETNAME" >/dev/null 2>&1
	rm -rf "$WORK"
}
if [ "${NARWAL_KEEP:-0}" = 1 ]; then
	echo "NARWAL_ROOT bleibt: $NARWAL_ROOT"
else
	trap cleanup EXIT INT TERM
fi

echo "== boxnet: zwei Netze duerfen nicht dasselbe Subnetz teilen"
"$BIN" narwal net-init --net dup0 >/dev/null 2>&1
check subnet-collision 1 "$("$BIN" narwal net-init --net "$NETNAME" --subnet 10.42.0.0/16 >/dev/null 2>&1; echo $?)"
check subnet-collision-msg "ja" "$("$BIN" narwal net-init --net "$NETNAME" --subnet 10.42.0.0/16 2>&1 | grep -q "already used by network dup0" && echo ja)"
"$BIN" narwal net-down --net dup0 >/dev/null 2>&1

echo "== boxnet: net-init"
out=$("$BIN" narwal net-init --net "$NETNAME" --subnet "$SUBNET" 2>&1)
check net-init-exit 0 $?
check net-init-bridge "ja" "$(echo "$out" | grep -q "bridge $BRIDGE" && echo ja)"
check bridge-exists "ja" "$(ip link show "$BRIDGE" >/dev/null 2>&1 && echo ja)"

echo "== boxnet: zwei Boxen erreichen sich per Name"
"$BIN" narwal pull alpine:3.20 >/dev/null 2>&1
"$BIN" narwal run -d --net boxnet --network "$NETNAME" --name n1 alpine:3.20 /bin/sh -c 'while true; do sleep 1; done' >/dev/null 2>&1
"$BIN" narwal run -d --net boxnet --network "$NETNAME" --name n2 alpine:3.20 /bin/sh -c 'while true; do sleep 1; done' >/dev/null 2>&1
sleep 1
check name-ping "ja" "$(waitping n1 n2 && echo ja)"
check name-box-ping "ja" "$(waitping n2 n1.box && echo ja)"
check own-ip "ja" "$("$BIN" narwal exec n1 ip -4 addr show eth0 2>/dev/null | grep -q '10.77.0.2/16' && echo ja)"

echo "== boxnet: net-down verweigert bei laufenden Boxen"
check netdown-refused 1 "$("$BIN" narwal net-down --net "$NETNAME" >/dev/null 2>&1; echo $?)"
check bridge-still-there "ja" "$(ip link show "$BRIDGE" >/dev/null 2>&1 && echo ja)"

echo "== boxnet: veroeffentlichter Port"
"$BIN" narwal run -d --net boxnet -p 18099:8080 --network "$NETNAME" --name nweb alpine:3.20 /bin/sh -c \
	'while true; do printf "HTTP/1.0 200 OK\r\nContent-Length: 4\r\n\r\nnetz" | nc -l -p 8080 -w 2; done' >/dev/null 2>&1
sleep 1
check publish-curl "netz" "$(curl -sS --max-time 4 http://127.0.0.1:18099/ 2>/dev/null)"
"$BIN" narwal stop nweb >/dev/null 2>&1
sleep 1
check publish-closed "ja" "$(curl -sS --max-time 2 http://127.0.0.1:18099/ >/dev/null 2>&1 || echo ja)"

echo "== boxnet: stop gibt die Adresse frei, start nimmt sie wieder"
"$BIN" narwal stop n2 >/dev/null 2>&1
sleep 1
check hosts-updated "nein" "$("$BIN" narwal exec n1 cat /etc/hosts 2>/dev/null | grep -q '10.42.0.3' && echo ja || echo nein)"
V=$(cat "$NARWAL_ROOT/boxes/n2/veth" 2>/dev/null)
check veth-gone "ja" "$([ -n "$V" ] && ip -o link | grep -q "$V" && echo nein || echo ja)"
"$BIN" narwal start n2 >/dev/null 2>&1
check restart-ping "ja" "$(waitping n1 n2 && echo ja)"

for b in n1 n2; do "$BIN" narwal rm "$b" >/dev/null 2>&1; done
"$BIN" narwal net-down --net "$NETNAME" >/dev/null 2>&1
check netdown-bridge-gone "ja" "$(ip link show "$BRIDGE" >/dev/null 2>&1 || echo ja)"

echo
echo "Pruefungen: $checks, Fehler: $fails"
[ "$fails" = 0 ] || exit 1
