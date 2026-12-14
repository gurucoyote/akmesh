package cmdlist

import (
	"sort"
	"strings"
)

// A capability is the second axis of the table. The group says what a command is
// about - documents, files, system - and the capability says what it lets a
// process do: read files, install code, log in somewhere, touch the host.
//
// Downloads are cut along capabilities, never along size and never along groups.
// A profile that carries "files" can read and write; one that carries "install"
// can fetch arbitrary code into the system, and that is a different promise to
// whoever hands this binary to an agent (docs/design/download-tiers.md).
//
// The table is per name on purpose, and it is checked in two directions:
// TestEveryCommandHasCapability fails when a command has no capability, and also
// when a capability names a command the group table does not have. A group
// default would be shorter and would leak - a new installer filed under System
// would inherit "inspect" without anyone deciding it.

// The capability ids, in the order a list prints them: from the harmless end to
// the end that changes a system.
const (
	CapFiles      = "files"      // read, write, text
	CapDB         = "db"         // open and write databases
	CapShell      = "shell"      // a shell to run other names in
	CapInspect    = "inspect"    // look at processes, disks, time, addresses, certificates
	CapKeys       = "keys"       // mint a certificate and its key
	CapInstall    = "install"    // put foreign code into the system
	CapAccounts   = "accounts"   // change users, passwords, identity
	CapPrivileged = "privileged" // devices, mounts, addresses
	CapFetch      = "fetch"      // fetch from the network, no login
	// netcat sits under fetch on purpose: "nc -z host port" is diagnosis, and a
	// harness needs it (acmesh-c28s). That it can also listen with -l is
	// accepted; it does not listen unless told to.
	CapRemote     = "remote"     // log in somewhere, listen, send mail
	CapDocs       = "docs"       // parse foreign formats, write foreign formats
	CapContainers = "containers" // pull an image and run it
	CapScripts    = "scripts"    // a JavaScript runtime
	CapDaemons    = "daemons"    // run as a system
)

// capOrder is the order of the capabilities in CapIDs and in any listing.
var capOrder = []string{
	CapFiles, CapDB, CapShell, CapInspect, CapKeys, CapInstall, CapAccounts,
	CapPrivileged, CapFetch, CapRemote, CapDocs, CapContainers,
	CapScripts, CapDaemons,
}

// caps maps a command name to what it lets a process do. Adding a command means
// adding a line here too; forgetting it fails TestEveryCommandHasCapability.
var caps = map[string]string{
	// files (64).
	"awk":       CapFiles,
	"base64":    CapFiles,
	"basename":  CapFiles,
	"cat":       CapFiles,
	"chmod":     CapFiles,
	"chown":     CapFiles,
	"clear":     CapFiles,
	"cmp":       CapFiles,
	"comm":      CapFiles,
	"cp":        CapFiles,
	"cpio":      CapFiles,
	"cut":       CapFiles,
	"dd":        CapFiles,
	"diff":      CapFiles,
	"dirname":   CapFiles,
	"echo":      CapFiles,
	"file":      CapFiles,
	"find":      CapFiles,
	"grep":      CapFiles,
	"gzip":      CapFiles,
	"head":      CapFiles,
	"hexdump":   CapFiles,
	"iconv":     CapFiles,
	"jq":        CapFiles,
	"ln":        CapFiles,
	"ls":        CapFiles,
	"md5sum":    CapFiles,
	"mkdir":     CapFiles,
	"mktemp":    CapFiles,
	"more":      CapFiles,
	"mv":        CapFiles,
	"nl":        CapFiles,
	"od":        CapFiles,
	"patch":     CapFiles,
	"readelf":   CapFiles,
	"readlink":  CapFiles,
	"realpath":  CapFiles,
	"rg":        CapFiles,
	"rm":        CapFiles,
	"rmdir":     CapFiles,
	"sed":       CapFiles,
	"seq":       CapFiles,
	"sha1sum":   CapFiles,
	"sha256sum": CapFiles,
	"sha512sum": CapFiles,
	"shasum":    CapFiles,
	"shuf":      CapFiles,
	"sort":      CapFiles,
	"split":     CapFiles,
	"sqlite3":   CapDB,
	"stat":      CapFiles,
	"strings":   CapFiles,
	"sum":       CapFiles,
	"tac":       CapFiles,
	"tail":      CapFiles,
	"tar":       CapFiles,
	"tee":       CapFiles,
	"touch":     CapFiles,
	"tr":        CapFiles,
	"truncate":  CapFiles,
	"uniq":      CapFiles,
	"unzip":     CapFiles,
	"wc":        CapFiles,
	"xargs":     CapFiles,
	"yes":       CapFiles,
	"tree":      CapFiles,
	"envsubst":  CapFiles,
	"zstd":      CapFiles,
	"yq":        CapFiles,
	// shell (2).
	"gosh": CapShell,
	"sh":   CapShell,
	// inspect (30). ip is here because reading the address and route table is
	// diagnosis, the same as ss; dhclient stays privileged, it changes them
	// (acmesh-1jix). certinfo and verify read a certificate, nothing else.
	"date":      CapInspect,
	"df":        CapInspect,
	"du":        CapInspect,
	"env":       CapInspect,
	"false":     CapInspect,
	"free":      CapInspect,
	"hostname":  CapInspect,
	"id":        CapInspect,
	"kill":      CapInspect,
	"killall":   CapInspect,
	"man":       CapInspect,
	"pgrep":     CapInspect,
	"pkill":     CapInspect,
	"policy":    CapInspect,
	"printenv":  CapInspect,
	"ps":        CapInspect,
	"ss":        CapInspect,
	"pwd":       CapInspect,
	"sleep":     CapInspect,
	"sync":      CapInspect,
	"time":      CapInspect,
	"timeout":   CapInspect,
	"tracedeps": CapInspect,
	"true":      CapInspect,
	"uname":     CapInspect,
	"uptime":    CapInspect,
	"which":     CapInspect,
	"certinfo":  CapInspect,
	"verify":    CapInspect,
	"ip":        CapInspect,
	// keys (2). The readers sit under inspect: certinfo and verify open a file
	// and print. mkcert mints a key, keycrypt rewrites one - it can seal or
	// unseal, and both write material that did not exist before (acmesh-28we).
	"mkcert":   CapKeys,
	"keycrypt": CapKeys,
	"sign":     CapKeys, // it opens a private key and writes what only that key can make
	// install (4).
	"apk":       CapInstall,
	"apkbuild":  CapInstall,
	"apkguard":  CapInstall,
	"apkreport": CapInstall,
	// accounts (7).
	"addgroup": CapAccounts,
	"adduser":  CapAccounts,
	"delgroup": CapAccounts,
	"deluser":  CapAccounts,
	"mkpasswd": CapAccounts,
	"passwd":   CapAccounts,
	"su":       CapAccounts,
	// privileged (8).
	"blkid":    CapPrivileged,
	"dhclient": CapPrivileged,
	"losetup":  CapPrivileged,
	"mknod":    CapPrivileged,
	"mount":    CapPrivileged,
	"mountwin": CapPrivileged,
	"setsid":   CapPrivileged,
	"umount":   CapPrivileged,
	// host (5).
	// fetch (5).
	"curl":    CapFetch,
	"netstat": CapFetch,
	"netcat":  CapFetch,
	"ping":    CapFetch,
	"wget":    CapFetch,
	// remote (5).
	"httpd":    CapRemote,
	"sshd":     CapRemote,
	"scp":      CapRemote,
	"sendmail": CapRemote,
	"ssh":      CapRemote,
	// docs (14).
	"any2md":    CapDocs,
	"docx2md":   CapDocs,
	"epub2html": CapDocs,
	"epub2md":   CapDocs,
	"html2docx": CapDocs,
	"html2epub": CapDocs,
	"html2md":   CapDocs,
	"md2docx":   CapDocs,
	"md2epub":   CapDocs,
	"md2pdf":    CapDocs,
	"md2txt-l":  CapDocs,
	"pdf2html":  CapDocs,
	"pdf2md":    CapDocs,
	"rtf2md":    CapDocs,
	// containers (1).
	"narwal": CapContainers,
	// scripts (2).
	"kpm":  CapScripts,
	"kuhl": CapScripts,
	// daemons (7).
	"crond":   CapDaemons,
	"getty":   CapDaemons,
	"init":    CapDaemons,
	"logger":  CapDaemons,
	"login":   CapDaemons,
	"logread": CapDaemons,
	"syslogd": CapDaemons,
}

// CapIDs returns the capability ids in printing order.
func CapIDs() []string { return append([]string(nil), capOrder...) }

// KnownCapID tells whether id names a capability. The build reads it so that a
// typo in a profile fails there instead of silently allowing nothing.
func KnownCapID(id string) bool {
	for _, v := range capOrder {
		if v == id {
			return true
		}
	}
	return false
}

// NamesWithCaps returns the commands that belong to any of the given
// capabilities, sorted. An unknown id returns false: the build must fail on it.
func NamesWithCaps(ids []string) ([]string, bool) {
	seen := map[string]bool{}
	for _, id := range ids {
		if !KnownCapID(id) {
			return nil, false
		}
		seen[id] = true
	}
	var out []string
	for name, cap := range caps {
		if seen[cap] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, true
}

// Uncapability reports the names without a decided capability. The build gate
// uses it: every command we ship has to say what it lets a process do.
func Uncapability(names []string) []string {
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if _, ok := caps[n]; !ok {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}
