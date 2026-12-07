#!/bin/sh
# Behaviour test for our ssh and scp against a real sshd on this machine.
# Needs /usr/sbin/sshd and ssh-keygen; without them the script says so and passes,
# so the battery can run anywhere.
set -u

BIN=${1:-./akmesh}
case "$BIN" in
/*) ;;
*) BIN=$(cd "$(dirname "$BIN")" && pwd)/$(basename "$BIN") ;;
esac
[ -f "$BIN" ] || { echo "no binary at $BIN" >&2; exit 2; }

if [ ! -x /usr/sbin/sshd ] || ! command -v ssh-keygen >/dev/null 2>&1; then
	echo "skipped: no sshd or ssh-keygen on this machine"
	exit 0
fi

WORK=$(mktemp -d "${TMPDIR:-/tmp}/sshtest.XXXXXX") || exit 2
PIDFILE="$WORK/sshd.pid"
cleanup() {
	[ -f "$PIDFILE" ] && kill "$(cat "$PIDFILE")" 2>/dev/null
	rm -rf "$WORK"
}
trap cleanup EXIT

fail=0
checks=0
check() {
	name=$1
	want=$2
	got=$3
	checks=$((checks + 1))
	if [ "$want" != "$got" ]; then
		fail=$((fail + 1))
		printf 'FAIL %s\n  want: %s\n  got : %s\n' "$name" "$want" "$got"
	fi
}

PORT=$((2200 + ($$ % 200)))
ssh-keygen -q -t ed25519 -N '' -f "$WORK/hostkey" || exit 2
ssh-keygen -q -t ed25519 -N '' -f "$WORK/clientkey" || exit 2
cp "$WORK/clientkey.pub" "$WORK/authorized_keys"
cat > "$WORK/sshd_config" <<EOF
Port $PORT
ListenAddress 127.0.0.1
HostKey $WORK/hostkey
PidFile $PIDFILE
AuthorizedKeysFile $WORK/authorized_keys
PermitRootLogin yes
PubkeyAuthentication yes
PasswordAuthentication no
UsePAM no
StrictModes no
LogLevel ERROR
EOF
/usr/sbin/sshd -f "$WORK/sshd_config" -E "$WORK/sshd.log" || { echo "sshd did not start"; exit 2; }
sleep 1

# Run from the work directory with a relative key name: a Windows binary cannot
# open the Linux absolute path, but it can open a relative one in its cwd (WSL
# hands it the directory over).
cd "$WORK" || exit 2

# The connection switches every call shares. ssh takes -p for the port, scp takes
# -P, exactly as the original tools do.
SSHOPTS="-o StrictHostKeyChecking=no -i clientkey -p $PORT"
SCPOPTS="-o StrictHostKeyChecking=no -i clientkey -P $PORT"
r() {
	# shellcheck disable=SC2086
	"$BIN" ssh $SSHOPTS "$@"
}
rscp() {
	# shellcheck disable=SC2086
	"$BIN" scp $SCPOPTS "$@"
}

check ssh-output "hallo" "$(r root@127.0.0.1 'echo hallo' </dev/null | tr -d '\r')"
check ssh-multiline "zwei" "$(r root@127.0.0.1 'uname -s >/dev/null; echo zwei' </dev/null | tr -d '\r')"
# The remote status must be our status, that is the whole point for an agent.
r root@127.0.0.1 'exit 7' </dev/null >/dev/null 2>&1
check ssh-exit-status "7" "$?"
r root@127.0.0.1 'test -f /etc/hostname' </dev/null >/dev/null 2>&1
check ssh-test-true "0" "$?"
r root@127.0.0.1 'test -f /gibtsnicht' </dev/null >/dev/null 2>&1
check ssh-test-false "1" "$?"
# Non-interactive: stdin is a pipe, no key prompt, stderr stays quiet.
check ssh-stdin "durchgereicht" "$(echo durchgereicht | r root@127.0.0.1 'cat' 2>&1 | tr -d '\r')"
# An unknown host without the override must fail instead of trusting blindly.
"$BIN" ssh -i clientkey -p "$PORT" root@127.0.0.1 'true' </dev/null >/dev/null 2>&1
check ssh-untrusted-host "255" "$?"

# ProxyJump: the target is reached through the sshd itself as a hop, also as a
# chain, and an unknown hop names itself (acmesh-lyd0.3). The several addresses in
# one -J value are comma separated, so the check reads them from a variable.
JUMPONE="root@127.0.0.1:$PORT"
JUMPTWO="$JUMPONE,$JUMPONE"
check ssh-proxy-jump "durch den Sprung" "$("$BIN" ssh -o StrictHostKeyChecking=no -i clientkey -J "$JUMPONE" -p "$PORT" root@127.0.0.1 'echo durch den Sprung' </dev/null 2>&1 | tr -d '\r')"
check ssh-proxy-jump-chain "durch zwei Spruenge" "$("$BIN" ssh -o StrictHostKeyChecking=no -i clientkey -J "$JUMPTWO" -p "$PORT" root@127.0.0.1 'echo durch zwei Spruenge' </dev/null 2>&1 | tr -d '\r')"
"$BIN" ssh -o StrictHostKeyChecking=no -i clientkey -J "root@127.0.0.1:1" -p "$PORT" root@127.0.0.1 'true' </dev/null >/dev/null 2>&1
check ssh-proxy-jump-dead-hop-status "255" "$?"
DEADMSG=$("$BIN" ssh -o StrictHostKeyChecking=no -i clientkey -J "root@127.0.0.1:1" -p "$PORT" root@127.0.0.1 'true' </dev/null 2>&1 | tr -d '\r' | head -1)
case "$DEADMSG" in
*"jump host 127.0.0.1:1"*) check ssh-proxy-jump-names-hop "nennt den Hop" "nennt den Hop" ;;
*) check ssh-proxy-jump-names-hop "jump host 127.0.0.1:1 in: $DEADMSG" "namenlos" ;;
esac
# -o ProxyJump=none must lift a config entry.
cat > jumpcfg <<EOF
Host gejumpt
  HostName 127.0.0.1
  Port $PORT
  User root
  ProxyJump root@127.0.0.1:1
EOF
check ssh-proxy-jump-none "kein Sprung" "$("$BIN" ssh -o StrictHostKeyChecking=no -o ProxyJump=none -i clientkey -F jumpcfg gejumpt 'echo kein Sprung' </dev/null 2>&1 | tr -d '\r')"

# Ctrl-C must end a hanging remote command and report 130. The Windows build is
# skipped: a PE process gets no unix SIGINT from WSL, so timeout cannot deliver
# the signal here. On Windows the console hands Ctrl-C over as a console event,
# which Go turns into os.Interrupt - the same path, tested by hand there.
case "$BIN" in
*.exe) ;;
*)
if command -v timeout >/dev/null 2>&1; then
	# timeout(1) sends the signal for us; no remote process may be left behind.
	timeout -s INT 2 "$BIN" ssh $SSHOPTS root@127.0.0.1 'sleep 300; echo spaet' </dev/null >/dev/null 2>&1
	check ssh-abort-status "130" "$?"
	check ssh-abort-no-remote-left "0" "$(pgrep -fc 'sleep 300' 2>/dev/null || echo 0)"
	# A remote side that ignores SIGTERM gets SIGKILL after the grace period, 255.
	START=$(date +%s)
	timeout -s INT 2 "$BIN" ssh $SSHOPTS root@127.0.0.1 'trap "" TERM; sleep 300' </dev/null >/dev/null 2>&1
	CODE=$?
	DUR=$(( $(date +%s) - START ))
	check ssh-abort-ignoring-status "255" "$CODE"
	check ssh-abort-grace-under-20s "1" "$([ "$DUR" -lt 20 ] && echo 1 || echo "$DUR")"
fi
	;;
esac

# StrictHostKeyChecking=accept-new learns the key once and writes it; the second
# contact must not add a line (acmesh-lyd0.2).
KH="$WORK/known_hosts_new"
"$BIN" ssh -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$KH" -i clientkey -p "$PORT" root@127.0.0.1 'true' </dev/null >/dev/null 2>&1
check ssh-accept-new-first "0" "$?"
check ssh-accept-new-one-line "1" "$(grep -c . "$KH" 2>/dev/null || echo 0)"
"$BIN" ssh -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$KH" -i clientkey -p "$PORT" root@127.0.0.1 'true' </dev/null >/dev/null 2>&1
check ssh-accept-new-second "0" "$?"
check ssh-accept-new-still-one-line "1" "$(grep -c . "$KH" 2>/dev/null || echo 0)"

# A user from ~/.ssh/config must be used, and the command line must still win
# (acmesh-lyd0.5). The verbose line names the resolved user before connecting,
# so a config user the sshd would reject is enough to prove the resolution.
cat > sshcfg <<EOF
Host cfguser
  HostName 127.0.0.1
  Port $PORT
  User deploy
EOF
check ssh-config-user "ssh: deploy@127.0.0.1:$PORT" "$("$BIN" ssh -v -F sshcfg cfguser true </dev/null 2>&1 | head -1 | tr -d '\r')"
check ssh-config-user-override "ssh: cfgroot@127.0.0.1:$PORT" "$("$BIN" ssh -v -F sshcfg -l cfgroot cfguser true </dev/null 2>&1 | head -1 | tr -d '\r')"

# ssh-agent: a key the agent holds is offered without -i and without a key file
# in HOME, which is what a loaded agent is for (acmesh-lyd0.1). The Windows build
# cannot reach a unix socket, so it skips this one.
case "$BIN" in
*.exe) ;;
*)
	if command -v ssh-agent >/dev/null 2>&1 && command -v ssh-add >/dev/null 2>&1; then
		mkdir -p "$WORK/emptyhome"
		eval "$(ssh-agent -s)" >/dev/null 2>&1
		AGENT_PID=$SSH_AGENT_PID
		ssh-add "$WORK/clientkey" >/dev/null 2>&1
		check ssh-agent-key "durch den Agent" "$(HOME="$WORK/emptyhome" "$BIN" ssh -o StrictHostKeyChecking=no -p "$PORT" root@127.0.0.1 'echo durch den Agent' </dev/null 2>&1 | tr -d '\r')"
		kill "$AGENT_PID" 2>/dev/null
	fi
	;;
esac

mkdir -p "$WORK/src/sub"
echo eins > "$WORK/src/a.txt"
echo zwei > "$WORK/src/sub/b.txt"
rscp src/a.txt "root@127.0.0.1:$WORK/uploaded.txt" </dev/null >/dev/null 2>&1
check scp-upload-status "0" "$?"
check scp-upload-content "eins" "$(cat "$WORK/uploaded.txt" 2>/dev/null | tr -d '\r')"

rscp -r src "root@127.0.0.1:$WORK/" </dev/null >/dev/null 2>&1
check scp-recursive-status "0" "$?"
check scp-recursive-content "zwei" "$(cat "$WORK/src/sub/b.txt" 2>/dev/null | tr -d '\r')"

mkdir -p "$WORK/back"
rscp "root@127.0.0.1:$WORK/src/a.txt" "$WORK/back/" </dev/null >/dev/null 2>&1
check scp-download-status "0" "$?"
check scp-download-content "eins" "$(cat "$WORK/back/a.txt" 2>/dev/null | tr -d '\r')"

rscp -r "root@127.0.0.1:$WORK/src" "$WORK/back/" </dev/null >/dev/null 2>&1
check scp-download-tree-status "0" "$?"
check scp-download-tree-content "zwei" "$(cat "$WORK/back/src/sub/b.txt" 2>/dev/null | tr -d '\r')"

# -p keeps the modification time in both directions, -C is refused honestly.
touch -d '2020-01-02 03:04:05' stamp.txt 2>/dev/null || touch -t 202001020304.05 stamp.txt
rscp -p stamp.txt "root@127.0.0.1:$WORK/keep.txt" </dev/null >/dev/null 2>&1
check scp-preserve-upload "0" "$?"
rscp -p "root@127.0.0.1:$WORK/keep.txt" "$WORK/keep-back.txt" </dev/null >/dev/null 2>&1
check scp-preserve-download-year "2020" "$(date -d @"$(stat -c %Y "$WORK/keep-back.txt" 2>/dev/null || echo 0)" +%Y 2>/dev/null || echo fehlt)"
rscp -C stamp.txt "root@127.0.0.1:$WORK/x.txt" </dev/null >/dev/null 2>&1
check scp-compression-refused "1" "$?"

# --- our own sshd (acmesh-ws19) ---------------------------------------------
# The server runs on its own port with a host key and an authorized_keys file
# in WORK; both clients must reach it, and the exit status must survive.
SPORT=$((PORT + 1))
SPID=""
start_our_sshd() {
	"$BIN" sshd -p "$SPORT" -h "$WORK/hostkey" -o "AuthorizedKeysFile=$WORK/authkeys" \
		>/dev/null 2>"$WORK/sshd.log" &
	SPID=$!
	sleep 1
}
if [ -f "$WORK/clientkey.pub" ]; then
	cp "$WORK/clientkey.pub" "$WORK/authkeys"
	chmod 600 "$WORK/authkeys"
	start_our_sshd
	O="-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o BatchMode=yes -i $WORK/clientkey"

	"$BIN" ssh $O -p "$SPORT" root@127.0.0.1 'exit 7' </dev/null >/dev/null 2>&1
	check sshd-own-exec-status "7" "$?"
	check sshd-own-exec-output "hi" "$("$BIN" ssh $O -p "$SPORT" root@127.0.0.1 'printf hi' </dev/null 2>/dev/null | tr -d '\r')"
	check sshd-own-stdin "durch" "$(echo durch | "$BIN" ssh $O -p "$SPORT" root@127.0.0.1 'cat' 2>/dev/null | tr -d '\r')"

	if command -v ssh >/dev/null 2>&1; then
		ssh $O -p "$SPORT" root@127.0.0.1 'printf os; exit 3' </dev/null >/dev/null 2>&1
		check sshd-openssh-exec-status "3" "$?"
		check sshd-openssh-pty "$(printf '/dev/pts')" "$(ssh $O -p "$SPORT" -tt root@127.0.0.1 'tty' </dev/null 2>/dev/null | tr -d '\r' | grep -o '^/dev/pts')"
	fi

	# Without a usable key the client must end with 255 and must not ask for a
	# password (acceptance of acmesh-ws19).
	NOSSH_ERR=$(HOME="$WORK/nohome" "$BIN" ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
		-p "$SPORT" root@127.0.0.1 'true' </dev/null 2>&1 >/dev/null)
	check sshd-no-key-status "255" "$?"
	# No prompt: the client says that it cannot ask, and nothing waits for a
	# terminal ("Password:" never appears).
	check sshd-no-key-explained "1" "$(printf '%s' "$NOSSH_ERR" | grep -c 'no usable key' || true)"
	check sshd-no-key-no-prompt "0" "$(printf '%s' "$NOSSH_ERR" | grep -c 'assword:' || true)"

	# A foreign key is refused, and sftp is not there: scp needs -O.
	ssh-keygen -q -t ed25519 -N '' -f "$WORK/otherkey" >/dev/null 2>&1
	"$BIN" ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o BatchMode=yes \
		-i "$WORK/otherkey" -p "$SPORT" root@127.0.0.1 'true' </dev/null >/dev/null 2>&1
	check sshd-refuses-foreign-key "255" "$?"
	if command -v scp >/dev/null 2>&1; then
		echo sftp > sftpfile.txt
		scp $O -P "$SPORT" sftpfile.txt "root@127.0.0.1:$WORK/nope.txt" </dev/null >/dev/null 2>&1
		check sshd-sftp-refused "255" "$?"
		scp $O -O -P "$SPORT" sftpfile.txt "root@127.0.0.1:$WORK/legacy.txt" </dev/null >/dev/null 2>&1
		check sshd-scp-legacy-status "0" "$?"
		check sshd-scp-legacy-content "sftp" "$(cat "$WORK/legacy.txt" 2>/dev/null)"
	fi
	[ -n "$SPID" ] && kill "$SPID" 2>/dev/null
fi

printf '%d checks, %d failures\n' "$checks" "$fail"
[ "$fail" -eq 0 ]
