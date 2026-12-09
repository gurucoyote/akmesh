# akmesh

A self-contained shell and userland in one Go binary, for harnesses that should
not hand their agent the real system shell.

akmesh is spoken as Ak Mesh: a mesh of tools rather than one big shell. It runs
on Linux and Windows from the same source.

## Who it is for

akmesh is built for harnesses, and it works as a small system for anyone who
lives in a terminal: one static binary in `PATH`, nothing to install, no shared
libraries, the same commands on Linux and Windows.

Under Windows that replaces the msys or git-bash layer many people keep around:
`ls`, `grep`, `sed`, `awk`, `find`, `tar`, `unzip`, `curl`, `ssh`, `jq`,
`diff`/`patch` and the rest. You do not need a package manager or a second
directory tree beside the system. Windows paths work as written
(`akmesh ls C:/Windows`), and the policy still applies when a harness sets it.

Two parts of the binary do more than a userland usually does:

- **Documents.** `any2md` reads PDF, docx, EPUB, RTF and HTML and prints Markdown.
  The format comes from the bytes, so a file without its suffix still works, and
  the five `*2md` names are the same reader with the format pinned. The writers
  go back the other way (`md2pdf`, `md2docx`, `md2epub`, `html2docx`,
  `html2epub`), so a report can be read, changed and written without another
  tool on the machine.
- **Search, including inside archives and documents.** `rg` keeps ripgrep's shape
  (gitignore-aware, no `-r` needed, `-P` for PCRE2) and adds two things. `-z`
  searches inside zip, jar, tar, tar.gz, tar.bz2, gz and bz2 and labels a hit
  `archive.zip{member}`; `--pre any2md` searches inside documents. Measured:

      rg -z --pre any2md 'endet am 31.12' akte.zip
      akte.zip{vertrag.docx}:Der Vertrag endet am 31.12.

  The same call without `--pre` finds nothing, because the text sits in the
  docx, not in the bytes. Archives also come apart with `tar`, `cpio`, `gzip`
  and `unzip`, so searching and unpacking stay in one binary.

Two sister projects can be reached from the same binary:

- **kuhl**, a `node` lookalike: JavaScript runs on goja, and the Node APIs an
  agent expects on startup (argv, require, promises, exit codes, HTTP) are
  supplied in Go. It is a prototype, and a rough one in places: ESM and native
  addons are missing, and `kpm` takes the place of the npm CLI. In akmesh's
  command table it sits in the Scripts group, which the full profile leaves out
  today.
- **narwal**, OCI images as short-lived boxes: pull, run, exec, compose with
  services and health checks. There is no daemon, no docker socket and no host
  install. It is embedded here as `akmesh narwal`: on Linux it runs boxes
  directly, on Windows the same command routes into an existing WSL distribution
  (`narwal wsl-init` sets one up). It also ships as its own binary.

Both live in their own repositories with their own history; akmesh uses them as
libraries.


## Why

A harness that gives an agent `bash` gives it everything: any path, any binary,
any privilege the process has. akmesh exists so that a harness hands over one
binary instead, whose command set is fixed and whose file access can be limited
in one place, by the kernel rather than by a check the agent could talk its way
past. Everything it does is meant to be measured, and every number in
`docs/measurements.md` names the command that produced it.

## What is in it

The Linux full build has 149 commands. The binary lists its own table when called
without a command, so the number can be checked:

| Group | Count | What |
| --- | --- | --- |
| Documents | 14 | any2md, pdf2md, docx2md, epub2md, rtf2md, html2md, pdf2html, epub2html, md2txt-l, and the writers md2pdf, md2docx, md2epub, html2docx, html2epub |
| Files and text | 66 | awk, sed, grep (real PCRE2 for `grep -P`), sqlite3 (SQLite 3.54.1, CGO-free via modernc.org/sqlite), diff, patch, tar, cpio, gzip, unzip, find, jq, iconv, rg, split, sort, tr, xargs and the rest of a small userland |
| System | 47 | ps, kill, pgrep, pkill, df, du, free, mount, mountwin, sshd, mknod, losetup, blkid, passwd, useradd, id, apk, apkbuild, mkcert, verify, certinfo, policy and the rest |
| Services | 7 | init, getty, login, crond, syslogd, logger, logread |
| Network | 11 | curl, wget, ssh, scp, httpd, ping, ip, netcat, netstat, dhclient, sendmail |
| Shell | 2 | sh and gosh: mvdan/sh as a library, so the shell the agent gets is the shell the policy covers |
| Other | 1 | strace (Linux only) |
| Containers | 1 | narwal: pull an OCI image and run it as a short-lived box, no daemon (on Windows through WSL) |

Ten commands are Linux-only, because they read a kernel interface Windows does
not offer: `mount`, `umount` and `mountwin` (drvfs), `losetup` and `mknod`
(block devices), `ip` and `dhclient` (netlink), `netstat` (`/proc`), `sshd` (a
foreground server, `docs/ssh.md`) and `strace`. The list is measured, not guessed: `comm -23` over the two command
lists of the built binaries gives exactly `dhclient ip losetup mknod mount
mountwin netstat sshd strace umount`. Everything else builds for both targets
from the same source; `narwal` runs its boxes on Linux and routes to WSL on
Windows.

Agents rely on these, and busybox does not have them:

- **Familiar spellings.** `ps -ef`, `ps aux`, `find -maxdepth 1`, `head -5`,
  `grep -rn`, combined short flags like `curl -fsSL`, and `sed -i`. A command
  behaves the way the agent already expects, even where we would have chosen
  otherwise. Where a command is a forked copy of u-root for that reason, the copy
  keeps the u-root copyright header and names its upstream commit.
- **One place for the policy.** With `AKMESH_POLICY` set to a JSON file, the
  rule is applied to the process before any command runs, and the kernel
  (Landlock on Linux) enforces it for every child. Without the variable the
  binary is an ordinary akmesh and restricts nothing. A broken policy exits
  nonzero; it never falls back to running unconfined. See `docs/policy.md`.

## Use

    akmesh ls C:/Windows
    akmesh grep -c Microsoft C:/Windows/System32/drivers/etc/hosts
    akmesh gosh -c 'for f in *.exe; do echo "$f"; done'
    akmesh awk '{s+=$2} END {print s}' data.txt
    akmesh diff a.txt b.txt > change.diff && akmesh patch change.diff
    akmesh sed -i 's/alt/neu/' datei.txt
    akmesh any2md report.pdf > report.md
    akmesh md2pdf -o report.pdf report.md
    akmesh narwal run --rm alpine:3.20 /bin/echo hallo   (Linux; via WSL on Windows)
    akmesh narwal net-init --egress                     (Linux, once, as root)
    akmesh narwal run -d --net boxnet -p 8080:80 --name web nginx:alpine
    akmesh sh -c 'apk add --root ./rootfs busybox'      (Linux, needs root)
    akmesh mountwin D:                                  (Linux, mounts /mnt/d)
    akmesh sshd -p 2222 -d                              (Linux, foreground server)
    akmesh strace -o trace.txt cat /etc/hostname        (Linux only)

Without arguments the binary lists the commands it carries, grouped, and exits 0.
A name it does not have fails with that message and the same list on stderr, with
exit 1, so a typo does not look like success. The symlink form (`ln -s akmesh
ls`) works on Linux; on Windows use the subcommand form.

The build warns above 25 MB, and the full binary is past that line: 26.7 MiB
(28,029,052 bytes, statically linked, stripped). That is why the split below
exists.

Container images:

    ./scripts/make-image.sh          # akmesh:latest,       28.4 MB, one /bin
    ./scripts/make-image.sh --split  # akmesh-split:latest, 63.9 MB, five binaries

## The split

A harness that only reads documents does not need a TLS stack, and one that only
runs scripts does not need the PDF writers. The same source builds four smaller
binaries beside the full one, all behind one shared dispatcher:

| Binary | Linux | Windows | Carries |
| --- | --- | --- | --- |
| akmesh | 26.7 MiB | 23.8 MiB | everything |
| akmesh-docs | 5.8 MiB | 5.9 MiB | the readers, md2txt-l, rg |
| akmesh-write | 9.1 MiB | 9.4 MiB | md2pdf, md2docx, md2epub, html2docx, html2epub |
| akmesh-net | 10.0 MiB | 10.3 MiB | curl, wget, ssh, scp, httpd, mkcert, verify, certinfo |
| akmesh-shell | 8.9 MiB | 9.2 MiB | sh, gosh, apk, apkbuild, apkreport, apkguard |

All five are stripped Go binaries. The reasoning and the measurements behind the
split are in `docs/design/split.md` and `docs/measurements.md`.

Downloads are cut by capability, not by group: `scripts/profiles/<name>.txt` says
what a profile keeps and a check runs on the built binary for each cut, so a
download cannot quietly grow a command it does not name. There are four:
`akmesh-harness` (a sandbox, no apk and no ssh), `akmesh` (the system, with apk),
`akmesh-tools` (the parsers and sqlite3) and `akmesh-full` (everything in one
binary). The reasoning is in `docs/design/pakete.md`.

## Where it lives

    module github.com/gurucoyote/akmesh

The module path is the repository path, so a single command can be installed
straight from a checkout or from the module proxy:

    go install github.com/gurucoyote/akmesh/cmd/jq@latest

## Versions

akmesh is pre-1.0, and the number says so. `akmesh --version`, or `-V`, prints
the release a build came from, and every binary of a tree answers the same one,
the split ones included:

    $ akmesh --version
    akmesh v0.2.0
    $ akmesh-docs -V
    akmesh-docs v0.2.0

A build from a working copy says `dev` instead, so it cannot pass for a release.
Releases are git tags `vMAJOR.MINOR.PATCH`: MINOR moves when a command is added
or removed or a documented behaviour changes, PATCH for fixes, docs and build
work. The current line is 0.2; there was no 0.1 release. The reasoning, and the
point where 1.0 becomes honest, are in `docs/design/release.md`.

## Build

    GOTOOLCHAIN=auto ./scripts/build-bb.sh linux     # akmesh and the four parts
    GOTOOLCHAIN=auto ./scripts/build-bb.sh windows   # the same, as .exe

Needs Go 1.27 (`GOTOOLCHAIN=auto` fetches it) and `makebb` from
github.com/u-root/gobusybox, which the script pins. The u-root commit and the
command list are pinned in one place, so a build is reproducible. Two builds in
the same tree do not get along: they share `.build/`, so build one target at a
time.

Checks run against the built binary, not against the source only:

    ./scripts/test-akmesh.sh ./akmesh                            # live battery
    ./scripts/test-akmesh.sh ./akmesh.exe
    ./scripts/test-akmesh.sh ./akmesh-net -c "curl wget httpd"   # one group
    ./scripts/test-sqlite3-golden.sh ./akmesh                    # golden cases
    ./scripts/test-ssh.sh ./akmesh                               # client and server
    ./scripts/test-tiers.sh .                                    # what each download answers
    ./scripts/help-audit.sh --check                              # --help answers

Build artifacts are not committed.

## Repository layout

    internal/tools/      our own commands, in one table that dispatch and tests share
    internal/cmdlist/    the command groups and capabilities a download is cut from
    internal/<name>/     one package per command or family
    internal/usage/      the shared --help text, one entry per command
    internal/multicall/  the shared dispatcher for the split binaries
    cmd/<name>/          one tiny main per own command
    scripts/             build, image, security scan, battery, golden cases, tiers
    scripts/profiles/    what a download keeps (core, docs, net, db, full)
    docs/design/         architecture and decisions
    docs/                the rest: ssh, policy, profiles, measurements, comparisons
    docs/measurements.md every number, with the command that produced it

## Licence

BSD-3-Clause, the licence u-root uses; see `LICENSE`. Commands under
`internal/forked` are copies of u-root source under the same licence and keep
their copyright headers. A binary that links all this carries the notices of its
dependencies: `NOTICE` names them with their pinned versions, and
`docs/design/akmesh.md` says how a distribution has to be handled.
