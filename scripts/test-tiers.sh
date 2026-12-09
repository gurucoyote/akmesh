#!/bin/sh
# Check the download cut on the binaries themselves, not on the profiles: a
# capability a package must not know has to be absent from the built artifact.
#
#	./scripts/test-tiers.sh                      # all six, from the repo root
#	./scripts/test-tiers.sh DIR                  # all six, from DIR
#	./scripts/test-tiers.sh --profile core ./akmesh
#
# DIR holds akmesh-core, akmesh-net, akmesh-remote, akmesh-docs, akmesh-db and
# akmesh for the full build (with .exe on Windows). A missing binary is a failure, not a skip:
# the point of the run is the promise in docs/design/download-tiers.md.
#
# Why on the binary: a profile can be right while the build still links a command,
# for instance when a name came in through a u-root extra or a package
# dependency. Only the artifact answers what an agent actually gets.
#
# The release workflow uses the --profile form in each matrix job, so the
# expectation lives here and not in the YAML.
set -u

fail=0
checked=0

# run BIN [ARG...]: start the binary the way this host can. A Windows .exe may
# run directly (WSL interop, Windows itself) or through wine, and a foreign
# architecture needs qemu, which the release workflow registers with
# setup-qemu-action. When none of that is there the check fails loudly instead of
# reporting every command as missing.
exec_mode=""
run() {
	bin=$1; shift
	if [ -z "$exec_mode" ]; then
		# The probe answers both questions at once: whether this host can start
		# the file at all, and whether it answers.
		# Any answer means it ran: a name it does not carry prints the list and
		# exits nonzero, which is exactly what a foreign binary cannot do.
		out=$("$bin" __tiers_probe__ 2>&1)
		if [ -n "$out" ]; then
			exec_mode=direct
		else
			exec_mode=foreign
		fi
	fi
	case "$exec_mode" in
	direct) "$bin" "$@" ;;
	foreign)
		case "$bin" in
		*.exe)
			command -v wine >/dev/null 2>&1 || {
				echo "FAIL $(basename "$bin"): a Windows binary that does not run here and no wine" >&2
				exit 1
			}
			# wine's own chatter would look like output; the binary's answer is
			# what this check reads. Windows line ends are cut by the callers.
			WINEDEBUG=-all wine "$bin" "$@"
			;;
		*)
			echo "FAIL $(basename "$bin"): cannot be started on this host (needs qemu for its architecture)" >&2
			exit 1
			;;
		esac
		;;
	esac
}

# present BIN NAME: the name stands in the list the binary prints when it is
# called with something it does not carry. The exit code of "<name> --help" is no
# oracle: u-root's rm, mv, mkdir and gzip print a usage line but exit 1, so a
# check on the exit code calls them missing while they answer.
present() {
	run "$1" __akmesh_no_such_name__ 2>&1 | tr -d '\r' | grep -qx " - $2"
}

# absent BIN NAME: calling the name says it is not carried.
absent() {
	out=$(run "$1" "$2" --help 2>&1 | tr -d '\r')
	case "$out" in
	*"not present in akmesh"*) return 0 ;;
	esac
	return 1
}

expect_present() {
	bin=$1; shift
	for name in "$@"; do
		checked=$((checked + 1))
		if ! present "$bin" "$name"; then
			echo "FAIL $(basename "$bin"): $name is missing"
			fail=$((fail + 1))
		fi
	done
}

expect_absent() {
	bin=$1; shift
	for name in "$@"; do
		checked=$((checked + 1))
		if ! absent "$bin" "$name"; then
			echo "FAIL $(basename "$bin"): $name is present, and it must not be"
			fail=$((fail + 1))
		fi
	done
}

# static_check BIN: a static binary runs on a foreign system and inside a scratch
# image. Only checked where file(1) is there.
static_check() {
	command -v file >/dev/null 2>&1 || return 0
	checked=$((checked + 1))
	case "$(file -b "$1")" in
	*"statically linked"*|*PE32*) return 0 ;;
	esac
	echo "FAIL $(basename "$1") is not static: $(file -b "$1")"
	fail=$((fail + 1))
}

# core: files, text, shell and a look at the system.
core_checks() {
	expect_present "$1" ls cat cp mv rm mkdir grep sed awk find tar gzip jq wc sh ps df du date kill uname which
	# Nothing that installs, logs in, mounts, touches the host, parses foreign
	# formats, runs containers or starts a system.
	expect_absent "$1" apk apkbuild apkguard apkreport passwd su adduser deluser mkpasswd \
		mount umount mknod losetup blkid setsid ip dhclient \
		curl wget ping netstat ssh scp httpd netcat sendmail \
		any2md pdf2md docx2md epub2md md2pdf md2docx narwal sqlite3 init login crond syslogd
}

# net: the fetch commands, and still no login and no installer.
net_checks() {
	expect_present "$1" curl wget ping netcat ls sh
	# netstat is a Linux command: the Windows build does not carry it, and the
	# cut is checked against what the platform can have.
	case "$1" in
	*.exe) expect_absent "$1" netstat ;;
	*) expect_present "$1" netstat ;;
	esac
	expect_absent "$1" ssh scp httpd sendmail apk mount passwd pdf2md narwal sqlite3 init
}

# remote: the deliberate second step.
remote_checks() {
	expect_present "$1" ssh scp httpd netcat sendmail curl ls
	# mount, umount and ip are Linux commands; the Windows build has no drvfs
	# and no netlink, so the remote cut cannot carry them there.
	case "$1" in
	*.exe) expect_absent "$1" mount umount ip ;;
	*) expect_present "$1" mount umount ip ;;
	esac
	expect_absent "$1" apk apkbuild passwd su any2md pdf2md narwal sqlite3 init kuhl
}

# docs: the converters alone, not a userland.
docs_checks() {
	expect_present "$1" any2md pdf2md docx2md md2pdf
	expect_absent "$1" ls cat sh curl apk mount sqlite3
}

# db: the database engine alone - no userland, no installer, no network.
db_checks() {
	expect_present "$1" sqlite3
	expect_absent "$1" ls cat sh grep curl apk mount passwd pdf2md narwal kuhl init
}

# full: the bootstrap package - apk and the daemons live here, and nowhere else.
full_checks() {
	expect_present "$1" apk apkbuild ssh curl ls pdf2md sqlite3 init crond
	expect_absent "$1" kuhl kpm
}

report() {
	echo "$checked checks, $fail failures${1:+ ($1)}"
	[ "$fail" -eq 0 ]
}

if [ "${1:-}" = "--profile" ]; then
	profile=${2:-}
	bin=${3:-}
	case "$profile" in
	core|net|remote|docs|db|full) ;;
	*) echo "usage: $0 --profile core|net|remote|docs|db|full BINARY" >&2; exit 2 ;;
	esac
	if [ ! -x "$bin" ]; then
		echo "FAIL $bin not found"
		exit 1
	fi
	"${profile}_checks" "$bin"
	static_check "$bin"
	report "$profile"
	exit $?
fi

DIR=${1:-.}
suffix=""
if [ -x "$DIR/akmesh-profile-core.exe" ]; then suffix=".exe"; fi

missing=0
for name in "akmesh-profile-core$suffix" "akmesh-profile-net$suffix" "akmesh-profile-remote$suffix" "akmesh-profile-docs$suffix" "akmesh-profile-db$suffix" "akmesh$suffix"; do
	if [ ! -x "$DIR/$name" ]; then
		echo "FAIL $name not found in $DIR"
		missing=$((missing + 1))
	fi
done
if [ "$missing" -gt 0 ]; then
	echo "0 checks, $missing failures (binaries missing)"
	exit 1
fi

core_checks "$DIR/akmesh-profile-core$suffix"
net_checks "$DIR/akmesh-profile-net$suffix"
remote_checks "$DIR/akmesh-profile-remote$suffix"
docs_checks "$DIR/akmesh-profile-docs$suffix"
db_checks "$DIR/akmesh-profile-db$suffix"
full_checks "$DIR/akmesh$suffix"

if [ -z "$suffix" ]; then
	for bin in akmesh-profile-core akmesh-profile-net akmesh-profile-remote akmesh-profile-docs akmesh-profile-db akmesh; do
		static_check "$DIR/$bin"
	done
fi

report
