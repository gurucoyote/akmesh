#!/bin/sh
# Check the download cuts on the binaries themselves, not on the profiles: a
# capability a package must not know has to be absent from the built artifact.
#
#	./scripts/test-tiers.sh                      # all four, from the repo root
#	./scripts/test-tiers.sh DIR                  # all four, from DIR
#	./scripts/test-tiers.sh --profile base ./akmesh
#
# DIR holds akmesh-profile-harness, akmesh-profile-base, akmesh-profile-tools and
# akmesh for the full build (with .exe on Windows). A missing binary is a
# failure, not a skip: the point of the run is the promise in
# docs/design/pakete.md.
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

# harness: the sandbox. Read, write, search, fetch, look, read certificates.
harness_checks() {
	expect_present "$1" ls cat cp mv rm mkdir grep rg sed awk find tar gzip jq yq \
		tree ss zstd wc sh ps df du date kill uname which \
		curl wget netcat certinfo verify
	# netstat, strace and ip are Linux only, the Windows build cannot carry them.
	case "$1" in
	*.exe) expect_absent "$1" netstat strace ip ;;
	*) expect_present "$1" netstat strace ip ;;
	esac
	# Nothing that installs, logs in or listens, changes accounts or mounts,
	# parses foreign formats, runs containers or starts a system.
	expect_absent "$1" apk apkbuild apkguard apkreport passwd su adduser deluser mkpasswd \
		ssh scp sshd httpd sendmail mount umount mknod losetup blkid setsid \
		any2md pdf2md docx2md md2pdf sqlite3 narwal kuhl init crond syslogd
}

# base: the system. Busybox plus apk, with ssh, sshd, mount and the daemons.
base_checks() {
	expect_present "$1" apk ls cat sh ps grep rg curl wget tree yq ss certinfo mkcert
	# The parsers and the runtimes are not part of a system; apk brings them.
	expect_absent "$1" sqlite3 pdf2md docx2md narwal kuhl kpm
	# mount, umount, netstat and sshd build for Linux only; the daemons come on
	# both platforms, so they are not asserted either way here.
	case "$1" in
	*.exe) expect_absent "$1" mount umount netstat sshd ;;
	*) expect_present "$1" mount umount netstat sshd ;;
	esac
}

# tools: the parsers alone - no userland, no installer, no network.
tools_checks() {
	expect_present "$1" sqlite3 any2md pdf2md docx2md md2pdf epub2md rtf2md
	expect_absent "$1" ls cat sh grep curl apk mount ssh ps
}

# full: everything in one binary, for a machine that wants it all.
full_checks() {
	expect_present "$1" apk apkbuild ssh curl ls pdf2md sqlite3 certinfo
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
	harness|base|tools|full) ;;
	*) echo "usage: $0 --profile harness|base|tools|full BINARY" >&2; exit 2 ;;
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
# A directory can hold both builds (a local tree does). The Linux binaries win,
# because this host starts them directly; the CI job for Windows gets a
# directory that only holds .exe files.
if [ ! -x "$DIR/akmesh-profile-harness" ] && [ -x "$DIR/akmesh-profile-harness.exe" ]; then suffix=".exe"; fi

missing=0
for name in "akmesh-profile-harness$suffix" "akmesh-profile-base$suffix" "akmesh-profile-tools$suffix" "akmesh$suffix"; do
	if [ ! -x "$DIR/$name" ]; then
		echo "FAIL $name not found in $DIR"
		missing=$((missing + 1))
	fi
done
if [ "$missing" -gt 0 ]; then
	echo "0 checks, $missing failures (binaries missing)"
	exit 1
fi

harness_checks "$DIR/akmesh-profile-harness$suffix"
base_checks "$DIR/akmesh-profile-base$suffix"
tools_checks "$DIR/akmesh-profile-tools$suffix"
full_checks "$DIR/akmesh$suffix"

if [ -z "$suffix" ]; then
	for bin in akmesh-profile-harness akmesh-profile-base akmesh-profile-tools akmesh; do
		static_check "$DIR/$bin"
	done
fi

report
