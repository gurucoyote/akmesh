//go:build linux && (amd64 || arm64)

package tracedeps

import (
	"debug/elf"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// closure returns list plus the files that no syscall of the traced program
// names, although the program cannot start without them:
//
//   - the ELF interpreter (PT_INTERP): the kernel opens it during execve, so it
//     is never an argument of an open call
//   - the target of a symlink: open("libfoo.so.1") is traced with that name, and
//     the file behind the link (libfoo.so.1.2.3) never appears
//
// Both gaps cost a hull build each in the dogfood run of 09.12.2026: a hull
// built from a bare trace starts with "cannot open shared object file".
func closure(list []string) []string {
	seen := make(map[string]struct{}, len(list))
	queue := make([]string, 0, len(list))
	for _, p := range list {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		queue = append(queue, p)
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, extra := range expand(p) {
			if _, ok := seen[extra]; ok {
				continue
			}
			seen[extra] = struct{}{}
			queue = append(queue, extra)
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// expand returns the files that p implies but does not name.
func expand(p string) []string {
	var out []string
	fi, err := os.Lstat(p)
	if err != nil {
		return out
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		if t, err := filepath.EvalSymlinks(p); err == nil && t != p {
			out = append(out, t)
		}
	}
	if !fi.Mode().IsRegular() {
		return out
	}
	if interp, ok := interpreter(p); ok {
		out = append(out, interp)
	}
	return out
}

// interpreter reads PT_INTERP from a dynamically linked ELF file. It returns
// false for anything that is not an ELF file with an interpreter, which
// includes every statically linked program.
func interpreter(p string) (string, bool) {
	f, err := elf.Open(p)
	if err != nil {
		return "", false
	}
	defer f.Close()
	for _, prog := range f.Progs {
		if prog.Type != elf.PT_INTERP {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(prog.Open(), 4096))
		if err != nil {
			return "", false
		}
		return strings.TrimRight(string(b), "\x00"), true
	}
	return "", false
}
