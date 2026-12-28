package tools

// tree: a directory as a tree. An agent asks "what is here" and gets one answer
// instead of a find line it has to reformat. The flags are the ones the tool is
// known by (tree 2.1: -L, -a, -d, -I, --charset), not a cleaner invention.
//
// Deliberate difference: the default charset is ASCII, because the caller here
// is often a screenreader or a log, and box-drawing characters read as noise.
// --charset utf-8 asks for the original glyphs.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func runTree(args []string, stdin, stdout, stderr *os.File) int {
	depth := -1
	all := false
	dirsOnly := false
	pattern := ""
	charset := "ascii"
	showSize := false
	fullPath := false
	var roots []string

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			roots = append(roots, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			roots = append(roots, a)
			continue
		}
		if a == "-h" || a == "--help" {
			treeUsage(stdout, "")
			return 0
		}
		// "-L3" and "-a" and combined short flags.
		for j := 1; j < len(a); j++ {
			switch a[j] {
			case 'a':
				all = true
			case 'd':
				dirsOnly = true
			case 's':
				showSize = true
			case 'f':
				fullPath = true
			case 'L':
				rest := a[j+1:]
				if rest == "" {
					i++
					if i >= len(args) {
						return treeUsage(stderr, "option -L needs a number")
					}
					rest = args[i]
				}
				n, err := strconv.Atoi(rest)
				if err != nil || n < 0 {
					return treeUsage(stderr, fmt.Sprintf("invalid depth %q", rest))
				}
				depth = n
				j = len(a)
			case 'I':
				rest := a[j+1:]
				if rest == "" {
					i++
					if i >= len(args) {
						return treeUsage(stderr, "option -I needs a pattern")
					}
					rest = args[i]
				}
				pattern = rest
				j = len(a)
			default:
				if strings.HasPrefix(a, "--charset") {
					v := strings.TrimPrefix(a, "--charset")
					if v == "" {
						i++
						if i >= len(args) {
							return treeUsage(stderr, "option --charset needs a value")
						}
						v = args[i]
					}
					charset = strings.TrimPrefix(v, "=")
					j = len(a)
					continue
				}
				return treeUsage(stderr, fmt.Sprintf("unknown option %q", a))
			}
		}
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}

	glyphs := [4]string{"|-- ", "`-- ", "|   ", "    "}
	if charset == "utf-8" || charset == "utf8" {
		glyphs = [4]string{"├── ", "└── ", "│   ", "    "}
	} else if charset != "ascii" {
		return treeUsage(stderr, fmt.Sprintf("unsupported charset %q (ascii or utf-8)", charset))
	}

	files, dirs := 0, 0
	for _, root := range roots {
		fi, err := os.Stat(root)
		if err != nil {
			fmt.Fprintf(stderr, "tree: %v\n", err)
			return 1
		}
		name := filepath.Base(root)
		if len(roots) > 1 || name == "." || name == "/" {
			name = root
		}
		if showSize {
			name = fmt.Sprintf("[%s]  %s", treeSize(fi.Size()), name)
		}
		fmt.Fprintln(stdout, name)
		if fi.IsDir() {
			treeWalk(stdout, root, "", 1, depth, all, dirsOnly, showSize, fullPath, pattern, glyphs, &files, &dirs)
		} else {
			files++
		}
	}
	fmt.Fprintf(stdout, "\n%s, %s\n", treeCount(dirs, "directory", "directories"), treeCount(files, "file", "files"))
	return 0
}

// treeCount keeps the summary line readable: "1 directory, 0 files" is what the
// original prints, and an agent reads the number, so the singular matters.
func treeCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func treeWalk(w io.Writer, dir, prefix string, level, maxDepth int, all, dirsOnly, showSize, fullPath bool, pattern string, glyphs [4]string, files, dirs *int) {
	if maxDepth >= 0 && level > maxDepth {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(w, "%s%s[error: %v]\n", prefix, glyphs[1], err)
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		n := e.Name()
		if !all && strings.HasPrefix(n, ".") {
			continue
		}
		if dirsOnly && !e.IsDir() {
			continue
		}
		// "a|b" are alternatives, as in "tree -I 'node_modules|dist'".
		if slices.ContainsFunc(strings.Split(pattern, "|"), func(alt string) bool {
			ok, _ := filepath.Match(alt, n)
			return ok
		}) {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	for i, n := range names {
		last := i == len(names)-1
		child := prefix + glyphs[1]
		next := prefix + glyphs[3]
		if !last {
			child = prefix + glyphs[0]
			next = prefix + glyphs[2]
		}
		p := strings.TrimSuffix(dir, "/") + "/" + n // not Join: "./a" is what -f prints
		fi, err := os.Lstat(p)
		if fullPath {
			n = p
		}
		if showSize && err == nil {
			n = fmt.Sprintf("[%s]  %s", treeSize(fi.Size()), n)
		}
		if err == nil && fi.IsDir() {
			fmt.Fprintln(w, child+n)
			*dirs++
			treeWalk(w, p, next, level+1, maxDepth, all, dirsOnly, showSize, fullPath, pattern, glyphs, files, dirs)
			continue
		}
		fmt.Fprintln(w, child+n)
		*files++
	}
}

func treeUsage(w io.Writer, msg string) int {
	if msg != "" {
		fmt.Fprintf(w, "tree: %s\n", msg)
	}
	fmt.Fprintln(w, "usage: tree [-a] [-d] [-s] [-f] [-L DEPTH] [-I PATTERN] [--charset ascii|utf-8] [DIR...]")
	fmt.Fprintln(w, "  -a              include entries whose name starts with a dot")
	fmt.Fprintln(w, "  -d              list directories only")
	fmt.Fprintln(w, "  -s              show the size of each entry")
	fmt.Fprintln(w, "  -f              print the full path of each entry")
	fmt.Fprintln(w, "  -L DEPTH        descend at most DEPTH levels")
	fmt.Fprintln(w, "  -I PATTERN      leave out entries matching PATTERN (a|b for several)")
	fmt.Fprintln(w, "  --charset NAME  ascii (default) or utf-8 for box glyphs")
	if msg != "" {
		return 2
	}
	return 0
}

// treeSize is the size column of "-s": decimal units, like the rest of the
// reports in this project, because a bare byte count says little.
func treeSize(n int64) string {
	switch {
	case n >= 1000000000:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1000000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%.1f KB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d B", n)
}
