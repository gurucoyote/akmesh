package diffpatch

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bluekeyes/go-gitdiff/gitdiff"
)

const contextLines = 3

// diffOptions are the switches an agent passes to diff. Only the ones that
// change the comparison or the output shape are here; the rest of GNU diff
// (side-by-side, colour, other output formats) is refused, not ignored.
type diffOptions struct {
	ignoreCase        bool
	ignoreAllSpace    bool
	ignoreSpaceChange bool
	brief             bool
	recursive         bool
	newFile           bool
	unified           bool
	labelA, labelB    string
	inTree            bool   // the files come from a comparison of two directories
	given             string // the options as typed, for the line before each pair of files
}

// noEOL is what the last line of a file without a final newline carries, so
// that it differs from the same line with one and prints as GNU prints it.
const noEOL = "\n\\ No newline at end of file"

// normalise is the form a line takes in the comparison; the printed line stays
// the original one, exactly as GNU diff prints it.
func (o diffOptions) normalise(s string) string {
	out := s
	if o.ignoreAllSpace || o.ignoreSpaceChange {
		out = strings.TrimSuffix(out, noEOL)
	}
	if o.ignoreAllSpace {
		out = strings.Join(strings.Fields(out), "")
	} else if o.ignoreSpaceChange {
		lead := ""
		if strings.TrimLeft(out, " \t") != out {
			lead = " " // only the amount of space is ignored, not whether there is any
		}
		out = lead + strings.Join(strings.Fields(out), " ")
	}
	if o.ignoreCase {
		out = strings.ToLower(out)
	}
	return out
}

// runDiff prints a unified diff of two files or two directory trees. The hunk
// headers are computed from the actual line counts, because our own patch
// command (go-gitdiff) is strict: a header that announces one line too many is
// rejected.
func runDiff(args []string, stdin *os.File, stdout, stderr *os.File) int {
	// The default is GNU's normal format; -u asks for unified output.
	opts := diffOptions{}
	haveLabelA := false
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case a == "-u" || a == "--unified":
			opts.unified = true
		case a == "-L" || a == "--label":
			// GNU takes one label per -L; the first names file A, the second B.
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "diff: option '-L' needs a label")
				return 2
			}
			i++
			if !haveLabelA {
				opts.labelA, haveLabelA = args[i], true
			} else {
				opts.labelB = args[i]
			}
		case a == "-i" || a == "--ignore-case":
			opts.ignoreCase = true
		case a == "-w" || a == "--ignore-all-space":
			opts.ignoreAllSpace = true
		case a == "-b" || a == "--ignore-space-change":
			opts.ignoreSpaceChange = true
		case a == "-q" || a == "--brief":
			opts.brief = true
		case a == "-r" || a == "--recursive":
			opts.recursive = true
		case a == "-N" || a == "--new-file":
			opts.newFile = true
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 2:
			// Combined short flags such as -ur, -rq or -iN.
			for _, c := range a[1:] {
				switch c {
				case 'u':
					opts.unified = true
				case 'i':
					opts.ignoreCase = true
				case 'w':
					opts.ignoreAllSpace = true
				case 'b':
					opts.ignoreSpaceChange = true
				case 'q':
					opts.brief = true
				case 'r':
					opts.recursive = true
				case 'N':
					opts.newFile = true
				default:
					fmt.Fprintf(stderr, "diff: unknown option %q\n", "-"+string(c))
					return 2
				}
			}
		default:
			if strings.HasPrefix(a, "-") && a != "-" {
				fmt.Fprintf(stderr, "diff: unknown option %q\n", a)
				return 2
			}
			files = append(files, a)
		}
	}
	if len(files) != 2 {
		fmt.Fprintln(stderr, "usage: diff [-u] [-r] [-N] [-q] [-i] [-w] [-b] [-L LABEL -L LABEL] FILE1 FILE2\n       without -u the normal format is written, as GNU does")
		return 2
	}
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' {
			opts.given += a + " "
		}
	}
	isDir := func(name string) bool {
		info, err := os.Stat(name)
		return err == nil && info.IsDir()
	}
	dirA, dirB := isDir(files[0]), isDir(files[1])
	switch {
	case dirA && dirB, opts.recursive && opts.newFile && (dirA || dirB):
		return diffDirectories(files[0], files[1], opts, stdout, stderr)
	case dirA && files[1] != "-":
		// "diff dir file" means the file of that name in dir.
		files[0] = filepath.Join(files[0], filepath.Base(files[1]))
	case dirB && files[0] != "-":
		files[1] = filepath.Join(files[1], filepath.Base(files[0]))
	}
	return diffFiles(files[0], files[1], opts, stdin, stdout, stderr)
}

// stamp is the timestamp column of a unified diff header. A file that does not
// exist is the epoch, which is what GNU prints for a side that only -N invented.
func stamp(name string) string {
	when := time.Unix(0, 0).UTC()
	if name == "-" {
		when = time.Now()
	}
	if info, err := os.Stat(name); err == nil {
		when = info.ModTime()
	}
	return when.Format("2006-01-02 15:04:05.000000000 -0700")
}

// head is the name part of a unified header: a label stands alone, a file name
// has its timestamp behind it.
func head(name, label string) string {
	if label != "" {
		return label
	}
	return name + "\t" + stamp(name)
}

// diffFiles compares one pair and returns the GNU exit status: 0 same, 1
// different, 2 trouble.
func diffFiles(nameA, nameB string, opts diffOptions, stdin, stdout, stderr *os.File) int {
	if nameA == "-" && nameB == "-" {
		return 0
	}
	var data [2][]byte
	missing := 0
	for i, name := range []string{nameA, nameB} {
		var err error
		if name == "-" {
			data[i], err = io.ReadAll(stdin)
		} else {
			data[i], err = os.ReadFile(name)
		}
		if opts.newFile && os.IsNotExist(err) && missing == 0 {
			missing++
			continue
		}
		if err != nil {
			fmt.Fprintf(stderr, "diff: %v\n", err)
			return 2
		}
	}
	if bytes.Equal(data[0], data[1]) {
		return 0
	}
	if bytes.IndexByte(data[0], 0) >= 0 || bytes.IndexByte(data[1], 0) >= 0 {
		fmt.Fprintf(stdout, "Binary files %s and %s differ\n", nameA, nameB)
		return 1
	}
	ops := diffLines(splitLines(data[0]), splitLines(data[1]), opts)
	// Equal lines can still fill the script; what matters is whether any hunk
	// came out of it. Checking len(ops) alone printed empty headers for files
	// that differ only in case or spacing.
	hs := hunks(ops)
	if len(hs) == 0 {
		return 0
	}
	if opts.brief {
		fmt.Fprintf(stdout, "Files %s and %s differ\n", nameA, nameB)
		return 1
	}
	if opts.inTree {
		// GNU names the file pair before each diff so a reader can tell which
		// files the hunks belong to.
		fmt.Fprintf(stdout, "diff %s%s %s\n", opts.given, nameA, nameB)
	}
	if !opts.unified {
		// GNU's normal format is the default: "2c2" and the two lines, no
		// header. An agent types "diff a b" and expects this (measured
		// 24.11.2026 against GNU diff 3.10 in the reference image).
		writeNormal(stdout, hs)
		return 1
	}
	// GNU puts the file's timestamp behind the name, separated by a tab, so
	// patch -p0 can find the file without being told its name (measured
	// 23.11.2026: "--- d1.txt\t2026-11-23 19:44:46.581456399 +0000").
	fmt.Fprintf(stdout, "--- %s\n+++ %s\n", head(nameA, opts.labelA), head(nameB, opts.labelB))
	for _, h := range hs {
		fmt.Fprintf(stdout, "@@ -%s +%s @@\n", uniRange(h.aStart, h.aCount), uniRange(h.bStart, h.bCount))
		for _, line := range h.lines {
			fmt.Fprintln(stdout, line)
		}
	}
	return 1
}

// uniRange writes a range of a hunk header. An empty one names the line before
// it: "0,0" is what patch takes for a new file.
func uniRange(start, count int) string {
	switch count {
	case 0:
		return strconv.Itoa(start-1) + ",0"
	case 1:
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "," + strconv.Itoa(count)
}

// numRange writes "N" for a single line and "N,M" for a span, the way GNU
// normal format names a range.
func numRange(from, to int) string {
	if from == to {
		return strconv.Itoa(from)
	}
	return strconv.Itoa(from) + "," + strconv.Itoa(to)
}

// writeNormal prints the change groups of the hunks in GNU's normal format:
// "2c2" with "<" and ">", "2d1" for a deletion, "1a2" for an addition.
func writeNormal(stdout io.Writer, hs []hunk) {
	for _, h := range hs {
		aLine, bLine := h.aStart, h.bStart
		for i := 0; i < len(h.lines); {
			if h.lines[i][0] == ' ' {
				aLine++
				bLine++
				i++
				continue
			}
			var dels, adds []string
			for ; i < len(h.lines) && h.lines[i][0] != ' '; i++ {
				switch h.lines[i][0] {
				case '-':
					dels = append(dels, h.lines[i][1:])
				case '+':
					adds = append(adds, h.lines[i][1:])
				}
			}
			switch {
			case len(dels) > 0 && len(adds) > 0:
				fmt.Fprintf(stdout, "%sc%s\n", numRange(aLine, aLine+len(dels)-1), numRange(bLine, bLine+len(adds)-1))
			case len(dels) > 0:
				fmt.Fprintf(stdout, "%sd%d\n", numRange(aLine, aLine+len(dels)-1), bLine-1)
			default:
				fmt.Fprintf(stdout, "%da%s\n", aLine-1, numRange(bLine, bLine+len(adds)-1))
			}
			for _, d := range dels {
				fmt.Fprintf(stdout, "< %s\n", d)
			}
			if len(dels) > 0 && len(adds) > 0 {
				fmt.Fprintln(stdout, "---")
			}
			for _, a := range adds {
				fmt.Fprintf(stdout, "> %s\n", a)
			}
			aLine += len(dels)
			bLine += len(adds)
		}
	}
}

// diffDirectories walks both trees in one sorted pass, so the output order does
// not depend on the file system. A name that exists on one side only is
// "Only in ..." unless -N turns the missing side into an empty file.
func diffDirectories(dirA, dirB string, opts diffOptions, stdout, stderr *os.File) int {
	opts.inTree = true
	in := [2]map[string]bool{{}, {}}
	var names []string
	for i, root := range []string{dirA, dirB} {
		entries, err := os.ReadDir(root)
		if err != nil && !(opts.newFile && os.IsNotExist(err)) {
			fmt.Fprintf(stderr, "diff: %v\n", err)
			return 2
		}
		for _, e := range entries {
			in[i][e.Name()] = true
			if i == 0 || !in[0][e.Name()] {
				names = append(names, e.Name())
			}
		}
	}
	sort.Strings(names)

	code := 0
	for _, name := range names {
		pathA, pathB := filepath.Join(dirA, name), filepath.Join(dirB, name)
		if !opts.newFile && in[0][name] != in[1][name] {
			only := dirA
			if in[1][name] {
				only = dirB
			}
			fmt.Fprintf(stdout, "Only in %s: %s\n", only, name)
			code = max(code, 1)
			continue
		}
		kindA, errA := kind(pathA, in[0][name])
		kindB, errB := kind(pathB, in[1][name])
		if err := errors.Join(errA, errB); err != nil {
			fmt.Fprintf(stderr, "diff: %v\n", err)
			code = 2
			continue
		}
		if kindA == "" {
			kindA = kindB
		} else if kindB == "" {
			kindB = kindA
		}
		switch {
		case kindA == "directory" && kindB == "directory" && opts.recursive:
			code = max(code, diffDirectories(pathA, pathB, opts, stdout, stderr))
		case kindA == "directory" && kindB == "directory":
			fmt.Fprintf(stdout, "Common subdirectories: %s and %s\n", pathA, pathB)
		case strings.HasPrefix(kindA, "regular") && strings.HasPrefix(kindB, "regular"):
			code = max(code, diffFiles(pathA, pathB, opts, nil, stdout, stderr))
		default:
			// Opening a pipe would wait for ever, so only the kinds are named.
			fmt.Fprintf(stdout, "File %s is a %s while file %s is a %s\n", pathA, kindA, pathB, kindB)
			code = max(code, 1)
		}
	}
	return code
}

// kind names the type of a file as GNU does, "" for one that is not there.
func kind(name string, exists bool) (string, error) {
	if !exists {
		return "", nil
	}
	info, err := os.Stat(name)
	if err != nil {
		return "", err
	}
	switch m := info.Mode(); {
	case m.IsDir():
		return "directory", nil
	case m.IsRegular() && info.Size() == 0:
		return "regular empty file", nil
	case m.IsRegular():
		return "regular file", nil
	case m&os.ModeNamedPipe != 0:
		return "fifo", nil
	case m&os.ModeSocket != 0:
		return "socket", nil
	}
	return "special file", nil
}

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type opLine struct {
	kind opKind
	text string
}

// maxEdits bounds the search of diffLines: its memory grows with the square of
// the edits, 100 MB at this number.
const maxEdits = 5000

// diffLines produces the shortest line edit script (Myers, "An O(ND) Difference
// Algorithm"), so the cost follows the changes and not the size of the files.
func diffLines(a, b []string, opts diffOptions) []opLine {
	// The comparison runs on normalised copies; the script keeps the original
	// lines so -i and -w change only what counts as equal.
	normA := make([]string, len(a))
	for i, s := range a {
		normA[i] = opts.normalise(s)
	}
	normB := make([]string, len(b))
	for i, s := range b {
		normB[i] = opts.normalise(s)
	}
	keepA, keepB := matches(normA, normB)

	var ops []opLine
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && !keepA[i]:
			ops = append(ops, opLine{opDelete, a[i]})
			i++
		case j < len(b) && !keepB[j]:
			ops = append(ops, opLine{opInsert, b[j]})
			j++
		default:
			ops = append(ops, opLine{opEqual, a[i]})
			i++
			j++
		}
	}
	return ops
}

// matches marks the lines of a and b that stay; the marked ones pair up in order.
func matches(a, b []string) (keepA, keepB []bool) {
	keepA, keepB = make([]bool, len(a)), make([]bool, len(b))
	from, endA, endB := 0, len(a), len(b)
	for ; from < endA && from < endB && a[from] == b[from]; from++ {
		keepA[from], keepB[from] = true, true
	}
	for ; endA > from && endB > from && a[endA-1] == b[endB-1]; endA, endB = endA-1, endB-1 {
		keepA[endA-1], keepB[endB-1] = true, true
	}
	a, b = a[from:endA], b[from:endB]
	n, m := len(a), len(b)

	// ends[k+d] is how far a path with d edits gets in a on the diagonal k = x-y;
	// trace keeps the state before each round for the way back.
	var trace [][]int32
	ends := []int32{0}
	limit := min(n+m, maxEdits)
	found := false
	for d := 0; d <= limit && !found; d++ {
		next := make([]int32, 2*d+1)
		for k := -d; k <= d; k += 2 {
			x := 0
			if d > 0 {
				x, _ = step(ends, d, k)
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			next[k+d] = int32(x)
			if k == n-m && x >= n {
				found = true
				break
			}
		}
		trace = append(trace, next)
		ends = next
	}
	if !found {
		// shortcut: past maxEdits the middle is one block of deletions and
		// insertions, correct but not minimal; use the linear-space variant if
		// that ever matters.
		return keepA, keepB
	}
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		start, prevK := 0, 0
		if d > 0 {
			start, prevK = step(trace[d-1], d, x-y)
		}
		for ; x > start; x, y = x-1, y-1 {
			keepA[from+x-1], keepB[from+y-1] = true, true
		}
		if d > 0 {
			x = int(trace[d-1][prevK+d-1])
			y = x - prevK
		}
	}
	return keepA, keepB
}

// step gives the best start on diagonal k for a path with d edits, from the ends
// of the paths with one edit less, and the diagonal it comes from.
func step(ends []int32, d, k int) (x, from int) {
	at := func(k int) int { return int(ends[k+d-1]) }
	if k == -d || k != d && at(k-1) < at(k+1) {
		return at(k + 1), k + 1 // an insertion
	}
	return at(k-1) + 1, k - 1 // a deletion
}

type hunk struct {
	aStart, aCount int
	bStart, bCount int
	lines          []string
}

// hunks groups the edit script into unified hunks with context. Two changes
// belong to the same hunk when at most 2*context lines stand between them.
func hunks(ops []opLine) []hunk {
	var changed []int
	for i, op := range ops {
		if op.kind != opEqual {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	var groups [][2]int
	start := changed[0]
	last := changed[0]
	for _, idx := range changed[1:] {
		if idx-last > 2*contextLines+1 {
			groups = append(groups, [2]int{start, last})
			start = idx
		}
		last = idx
	}
	groups = append(groups, [2]int{start, last})

	out := make([]hunk, 0, len(groups))
	for _, g := range groups {
		from := max(g[0]-contextLines, 0)
		to := min(g[1]+contextLines, len(ops)-1)
		h := hunk{}
		aLine, bLine := 1, 1
		for k := range from {
			if ops[k].kind != opInsert {
				aLine++
			}
			if ops[k].kind != opDelete {
				bLine++
			}
		}
		h.aStart, h.bStart = aLine, bLine
		for k := from; k <= to; k++ {
			switch ops[k].kind {
			case opEqual:
				h.aCount++
				h.bCount++
				h.lines = append(h.lines, " "+ops[k].text)
			case opDelete:
				h.aCount++
				h.lines = append(h.lines, "-"+ops[k].text)
			case opInsert:
				h.bCount++
				h.lines = append(h.lines, "+"+ops[k].text)
			}
		}
		out = append(out, h)
	}
	return out
}

// names are the two file names of a patch as they are written there.
type names struct{ old, new string }

// headerNames collects the names of every file in a patch, in order: "" where a
// git header has no "---" line. It steps over the hunks by their counts, since a
// removed line "-- x" reads "--- x" there.
func headerNames(text string) []names {
	var out []names
	inGit := false // in a "diff --git" header, whose names may follow
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if frag, ok := strings.CutPrefix(line, "@@ -"); ok {
			inGit = false
			oldRange, rest, _ := strings.Cut(frag, " +")
			newRange, _, _ := strings.Cut(rest, " @@")
			for a, b := rangeCount(oldRange), rangeCount(newRange); (a > 0 || b > 0) && i+1 < len(lines); i++ {
				switch next := lines[i+1]; {
				case strings.HasPrefix(next, "-"):
					a--
				case strings.HasPrefix(next, "+"):
					b--
				case !strings.HasPrefix(next, "\\"):
					a--
					b--
				}
			}
			continue
		}
		if strings.HasPrefix(line, "diff --git ") {
			out = append(out, names{})
			inGit = true
			continue
		}
		if strings.HasPrefix(line, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ") {
			n := names{headerName(line), headerName(lines[i+1])}
			if inGit {
				out[len(out)-1] = n
			} else if i+2 < len(lines) && strings.HasPrefix(lines[i+2], "@@ -") {
				out = append(out, n)
			}
			i++
			continue
		}
		inGit = inGit && gitHeaderLine.MatchString(line)
	}
	return out
}

var gitHeaderLine = regexp.MustCompile(`^(old mode|new mode|deleted file mode|new file mode|copy from|copy to|rename (old|new|from|to)|(dis)?similarity index|index) `)

func headerName(line string) string {
	name, _, _ := strings.Cut(line[len("--- "):], "\t")
	name = strings.TrimSpace(name)
	if quoted, err := strconv.Unquote(name); err == nil && name[0] == '"' {
		return quoted // git quotes a name with special characters
	}
	return name
}

func rangeCount(s string) int {
	_, count, ok := strings.Cut(s, ",")
	if !ok {
		return 1
	}
	n, _ := strconv.Atoi(count)
	return n
}

// runPatch applies a unified or git patch. The GNU forms are understood:
//
//	patch [options] [ORIGINALFILE [PATCHFILE]]
//
// so both `patch -p1 < x.diff` and `patch w.txt < x.diff` reach the same code.
// Files are rewritten in place, a dry run says what would happen.
func runPatch(args []string, stdin *os.File, stdout, stderr *os.File) int {
	strip := -1 // not given
	dryRun := false
	reverse := false
	forward := false
	target := ""
	patchFile := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) > 2 && strings.HasPrefix(a, "-p") && a[2] != '-' {
			// Attached form, patch -p1.
			n, err := strconv.Atoi(a[2:])
			if err != nil || n < 0 {
				fmt.Fprintln(stderr, "patch: bad -p value")
				return 2
			}
			strip = n
			continue
		}
		switch a {
		case "-R", "--reverse":
			reverse = true
			continue
		case "-N", "--forward":
			// Skip a patch that was already applied instead of failing on it.
			forward = true
			continue
		case "-f", "--force":
			// We never ask an interactive question, so -f changes nothing else.
			continue
		case "--dry-run":
			dryRun = true
			continue
		case "-p", "--strip":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				fmt.Fprintln(stderr, "patch: bad -p value")
				return 2
			}
			strip = n
			continue
		case "-i", "--input":
			if i+1 >= len(args) {
				return 2
			}
			i++
			patchFile = args[i]
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			fmt.Fprintf(stderr, "patch: unknown option %q\n", a)
			return 2
		}
		switch {
		case target == "":
			target = a
		case patchFile == "":
			patchFile = a
		default:
			fmt.Fprintf(stderr, "patch: extra operand %q\n", a)
			return 2
		}
	}
	var r *os.File = stdin
	if patchFile != "" {
		f, err := os.Open(patchFile)
		if err != nil {
			fmt.Fprintf(stderr, "patch: %v\n", err)
			return 2
		}
		defer f.Close()
		r = f
	}
	// The parser behind gitdiff files both names under the post-image name for
	// a plain unified diff ("--- a.txt" / "+++ b.txt" comes back as b.txt
	// twice), so the names are read from the raw patch as well (acmesh-bwv).
	raw, err := io.ReadAll(r)
	if err != nil {
		fmt.Fprintf(stderr, "patch: %v\n", err)
		return 2
	}
	list, _, err := gitdiff.Parse(bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintf(stderr, "patch: %v\n", err)
		return 2
	}
	if len(list) == 0 {
		fmt.Fprintln(stderr, "patch: no patch found in the input")
		return 2
	}
	given := headerNames(string(raw))
	if len(given) != len(list) {
		fmt.Fprintln(stderr, "patch: cannot tell which hunks belong to which file")
		return 2
	}
	// Names in a patch come from outside. A root refuses "..", absolute names
	// and symlinks that lead out of the directory; an operand is the user's own.
	dir := "."
	if target != "" {
		dir, target = filepath.Dir(target), filepath.Base(target)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		fmt.Fprintf(stderr, "patch: %v\n", err)
		return 2
	}
	defer root.Close()

	p := patcher{root: root, target: target, strip: strip, dryRun: dryRun, forward: forward, stdout: stdout}
	code := 0
	for i, file := range list {
		n := given[i]
		// gitdiff has cut the first directory off these.
		if n.old == "" && file.OldName != "" {
			n.old = "a/" + file.OldName
		}
		if n.new == "" && file.NewName != "" {
			n.new = "b/" + file.NewName
		}
		if reverse {
			file = reverseFile(file)
			if file.IsRename || file.IsCopy {
				n.old, n.new = n.new, n.old
			}
		}
		if err := p.apply(file, n); err != nil {
			fmt.Fprintf(stderr, "patch: %v\n", err)
			code = 1
		}
	}
	return code
}

type patcher struct {
	root            *os.Root
	target          string
	strip           int
	dryRun, forward bool
	stdout          io.Writer
}

// apply changes one file. Nothing is written unless every hunk fits.
func (p *patcher) apply(file *gitdiff.File, n names) error {
	const typeBits, regular = 0o170000, 0o100000
	for _, mode := range []os.FileMode{file.OldMode, file.NewMode} {
		if mode&typeBits != 0 && mode&typeBits != regular {
			return fmt.Errorf("%s: symlinks and submodules are not supported", cmp.Or(file.NewName, file.OldName))
		}
	}
	name, err := p.choose(file, n)
	if err != nil {
		return err
	}
	var data []byte
	mode := os.FileMode(0o644)
	info, err := p.root.Lstat(name)
	switch {
	case err == nil && !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file, refusing to patch", name)
	case err == nil:
		mode = info.Mode().Perm()
		if data, err = p.root.ReadFile(name); err != nil {
			return err
		}
	case !os.IsNotExist(err) || !file.IsNew:
		return err
	}

	out, err := applyTo(data, file)
	if err == nil && file.IsNew && len(data) > 0 {
		err = errors.New("the file exists already")
	}
	if err == nil && file.IsDelete && len(out) > 0 {
		err = errors.New("not deleted, its content differs from the patch")
	}
	if err != nil {
		if p.forward {
			// With -N a patch that is reversed or already applied is skipped
			// with GNU's wording, instead of being reported as broken input.
			if _, probe := applyTo(data, reverseFile(file)); probe == nil {
				fmt.Fprintf(p.stdout, "Reversed (or previously applied) patch detected!  Skipping patch.\n")
				return fmt.Errorf("%s: skipped", name)
			}
		}
		return fmt.Errorf("%s: %w", name, err)
	}

	if file.IsDelete {
		if p.dryRun {
			fmt.Fprintf(p.stdout, "would delete %s\n", name)
			return nil
		}
		return p.root.Remove(name)
	}
	dest := name
	if (file.IsRename || file.IsCopy) && p.target == "" {
		if dest, err = p.local(n.new, max(p.strip, 0)); err != nil {
			return err
		}
		if _, err := p.root.Lstat(dest); err == nil {
			return fmt.Errorf("%s: the file exists already", dest)
		}
	}
	chmod := file.NewMode != 0 && (file.IsNew || file.OldMode != 0 && file.OldMode != file.NewMode)
	if chmod {
		mode = file.NewMode.Perm()
	}
	if p.dryRun {
		fmt.Fprintf(p.stdout, "would patch %s (%d bytes)\n", dest, len(out))
		return nil
	}
	if parent := filepath.Dir(dest); parent != "." {
		if err := p.root.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	if err := p.root.WriteFile(dest, out, mode); err != nil {
		return err
	}
	if chmod && !file.IsNew {
		if err := p.root.Chmod(dest, mode); err != nil {
			return err
		}
	}
	if file.IsRename && dest != name {
		return p.root.Remove(name)
	}
	return nil
}

func applyTo(data []byte, file *gitdiff.File) ([]byte, error) {
	f := *file
	f.TextFragments = make([]*gitdiff.TextFragment, len(file.TextFragments))
	for i, frag := range file.TextFragments {
		nf := *frag
		if nf.OldLines == 0 && nf.OldPosition > 0 {
			// "-5,0" (diff -U0) means behind line 5; gitdiff inserts before it.
			nf.OldPosition++
		}
		f.TextFragments[i] = &nf
	}
	var out bytes.Buffer
	err := gitdiff.Apply(&out, bytes.NewReader(data), &f)
	return out.Bytes(), err
}

// choose finds the file to change. As in GNU patch the names on both header
// lines count, and of two files that exist the plainer name wins: f before
// f.orig. A tie goes to the "---" line, which makes "diff a b | patch" change a.
func (p *patcher) choose(file *gitdiff.File, n names) (string, error) {
	if p.target != "" {
		return p.target, nil
	}
	candidates := []string{n.old, n.new}
	if file.IsRename || file.IsCopy {
		candidates = candidates[:1]
	}
	var found, create string
	var refused error
	for _, raw := range candidates {
		if raw == "" || raw == "/dev/null" {
			continue
		}
		name, err := p.local(raw, max(p.strip, 0))
		if err != nil {
			refused = err
			continue
		}
		_, err = p.root.Lstat(name)
		if base := filepath.Base(name); err != nil && p.strip < 0 {
			// Without -p GNU falls back to the file name alone. That makes a/foo
			// patches apply after a cd into the source directory.
			_, baseErr := p.root.Lstat(base)
			_, dirErr := p.root.Stat(filepath.Dir(name))
			if baseErr == nil || dirErr != nil {
				name, err = base, baseErr
			}
		}
		if err == nil && (found == "" || plainer(name, found)) {
			found = name
		}
		create = name // the "+++" name, if there is one
	}
	switch {
	case found != "":
		return found, nil
	case file.IsNew && create != "":
		return create, nil
	case refused != nil:
		return "", refused
	case create != "":
		return "", fmt.Errorf("%s: no such file", create)
	}
	return "", errors.New("no file name left to patch, check -p")
}

// plainer orders names as GNU patch does: fewer directories, then the shorter
// file name, then the shorter name.
func plainer(a, b string) bool {
	rank := func(s string) [3]int {
		return [3]int{strings.Count(filepath.ToSlash(s), "/"), len(filepath.Base(s)), len(s)}
	}
	x, y := rank(a), rank(b)
	return slices.Compare(x[:], y[:]) < 0
}

// local strips a name from a patch and refuses one that leads elsewhere.
func (p *patcher) local(raw string, strip int) (string, error) {
	name := filepath.Clean(filepath.FromSlash(stripName(raw, strip)))
	if stripName(raw, strip) == "" {
		return "", fmt.Errorf("%s: no file name left after -p%d", raw, strip)
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("ignoring potentially dangerous file name %s", raw)
	}
	return name, nil
}

// reverseFile swaps the two sides of a parsed patch, which is what patch -R
// needs: old and new names, old and new line numbers, and add against delete.
func reverseFile(f *gitdiff.File) *gitdiff.File {
	out := *f
	out.OldName, out.NewName = f.NewName, f.OldName
	out.OldMode, out.NewMode = f.NewMode, f.OldMode
	out.IsNew, out.IsDelete = f.IsDelete, f.IsNew
	out.BinaryFragment, out.ReverseBinaryFragment = f.ReverseBinaryFragment, f.BinaryFragment
	out.TextFragments = make([]*gitdiff.TextFragment, len(f.TextFragments))
	for i, frag := range f.TextFragments {
		nf := *frag
		nf.OldPosition, nf.NewPosition = frag.NewPosition, frag.OldPosition
		nf.OldLines, nf.NewLines = frag.NewLines, frag.OldLines
		nf.LinesAdded, nf.LinesDeleted = frag.LinesDeleted, frag.LinesAdded
		nf.Lines = make([]gitdiff.Line, len(frag.Lines))
		for j, line := range frag.Lines {
			switch line.Op {
			case gitdiff.OpAdd:
				line.Op = gitdiff.OpDelete
			case gitdiff.OpDelete:
				line.Op = gitdiff.OpAdd
			}
			nf.Lines[j] = line
		}
		out.TextFragments[i] = &nf
	}
	return &out
}

func stripName(name string, count int) string {
	if name == "" {
		return ""
	}
	parts := strings.Split(strings.ReplaceAll(name, "\\", "/"), "/")
	if count >= len(parts) {
		return ""
	}
	return strings.Join(parts[count:], "/")
}

func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	text, ended := strings.CutSuffix(string(data), "\n")
	lines := strings.Split(text, "\n")
	if !ended {
		lines[len(lines)-1] += noEOL
	}
	return lines
}
