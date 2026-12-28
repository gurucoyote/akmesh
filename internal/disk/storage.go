package disk

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// humanBytes formats a size the way df -h and du -h do: 1.5K, 23M, 1.2G.
// Units are powers of 1024, and a value below ten of its unit keeps one
// decimal, so the column stays readable.
func humanBytes(n int64) string {
	units := []string{"", "K", "M", "G", "T", "P"}
	if n < 1024 {
		return fmt.Sprintf("%d", n)
	}
	value := float64(n)
	idx := 0
	for value >= 1024 && idx < len(units)-1 {
		value /= 1024
		idx++
	}
	if value < 10 {
		return fmt.Sprintf("%.1f%s", value, units[idx])
	}
	return fmt.Sprintf("%.0f%s", value, units[idx])
}

// sizeFormatter returns a function for the size columns of one command,
// depending on -h or an explicit unit.
func sizeFormatter(human bool, unit int64) func(int64) string {
	if human {
		return humanBytes
	}
	if unit <= 0 {
		unit = 1024
	}
	return func(n int64) string { return fmt.Sprintf("%d", n/unit) }
}

// blockFormatter is sizeFormatter for df and du, which round up: a file of 512
// bytes takes 1K, and a tree of 1.1 MiB does not fit into 1M.
func blockFormatter(human bool, unit int64) func(int64) string {
	if !human {
		return func(n int64) string { return fmt.Sprintf("%d", (n+unit-1)/unit) }
	}
	return func(n int64) string {
		value, idx := float64(n), 0
		for ; value >= 1024; idx++ {
			value /= 1024
		}
		if idx == 0 {
			return fmt.Sprintf("%d", n)
		}
		if tenths := math.Ceil(value * 10); tenths < 100 {
			return fmt.Sprintf("%.1f%c", tenths/10, "KMGTPE"[idx-1])
		}
		if value = math.Ceil(value); value == 1024 && idx < 6 {
			return fmt.Sprintf("1.0%c", "KMGTPE"[idx])
		}
		return fmt.Sprintf("%.0f%c", value, "KMGTPE"[idx-1])
	}
}

// percentUp is df's Use%: rounded up, so a full disk never reads 99%.
func percentUp(used, total int64) int {
	if used <= 0 || total <= 0 {
		return 0
	}
	return int(math.Ceil(float64(used) * 100 / float64(total)))
}

// parseUnitFlags reads the size switches shared by df, du and free.
// It returns human=true for -h, or a unit in bytes for -k/-m/-g, and the
// remaining arguments.
// splitShortFlags expands combined short options the way getopt does, because
// agents write -sh and -la without thinking: -sh becomes -s -h. A flag that
// needs a value takes the rest of the cluster as that value (-d2 is -d 2,
// -t ext4 is left as it is). Long options and a lone "-" stay untouched.
func splitShortFlags(args []string, takesValue string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if len(a) < 3 || a[0] != '-' || a[1] == '-' {
			out = append(out, a)
			continue
		}
		cluster := a[1:]
		for i := 0; i < len(cluster); i++ {
			c := cluster[i]
			if strings.IndexByte(takesValue, c) >= 0 {
				if i+1 < len(cluster) {
					out = append(out, "-"+string(c), cluster[i+1:])
				} else {
					out = append(out, "-"+string(c))
				}
				break
			}
			out = append(out, "-"+string(c))
		}
	}
	return out
}

func parseUnitFlags(args []string) (human bool, unit int64, rest []string, err error) {
	unit = 1024 // default is 1K blocks, as in df and du
	for _, a := range args {
		switch a {
		case "-h", "--human-readable":
			human = true
		case "-k", "--kilo":
			human, unit = false, 1024
		case "-m", "--mega":
			human, unit = false, 1024*1024
		case "-g", "--giga":
			human, unit = false, 1024*1024*1024
		case "-b", "--bytes":
			human, unit = false, 1
		default:
			rest = append(rest, a)
		}
	}
	return human, unit, rest, nil
}

// memInfo is one row of free.
type memInfo struct {
	Total     int64
	Used      int64
	Free      int64
	Shared    int64
	BuffCache int64
	Available int64
	Known     bool // false means the platform cannot tell (Windows swap detail)
}

// runFree prints memory and swap usage.
func runFree(args []string, stdin *os.File, stdout, stderr *os.File) int {
	args = splitShortFlags(args, "")
	total, wide := false, false
	var kept []string
	for _, a := range args {
		switch a {
		case "-t", "--total":
			total = true
		case "-w", "--wide":
			wide = true
		default:
			kept = append(kept, a)
		}
	}
	human, unit, rest, _ := parseUnitFlags(kept)
	if len(rest) > 0 {
		if a := rest[0]; strings.HasPrefix(a, "-") {
			fmt.Fprintf(stderr, "free: unknown option %q\n", a)
		} else {
			fmt.Fprintf(stderr, "free: unexpected argument %q\n", a)
		}
		return 2
	}
	mem, swap, err := readMemory()
	if err != nil {
		fmt.Fprintf(stderr, "free: %v\n", err)
		return 1
	}
	format := sizeFormatter(human, unit)
	// The header uses the same layout as the rows, so the columns line up in
	// both modes. -w widens by one column; buffers and cache stay one number
	// because /proc/meminfo is read as a pair here.
	width := 11
	if wide {
		width = 13
	}
	field := "%" + fmt.Sprintf("%d", width) + "s"
	fmt.Fprintf(stdout, "%-7s "+field+" "+field+" "+field+" "+field+" "+field+" "+field+"\n",
		"", "total", "used", "free", "shared", "buff/cache", "available")
	row := func(label string, m memInfo) {
		cells := []string{label}
		values := []int64{m.Total, m.Used, m.Free, m.Shared, m.BuffCache, m.Available}
		for _, v := range values {
			if v < 0 {
				cells = append(cells, "-")
				continue
			}
			cells = append(cells, format(v))
		}
		fmt.Fprintf(stdout, "%-7s "+field+" "+field+" "+field+" "+field+" "+field+" "+field+"\n",
			cells[0], cells[1], cells[2], cells[3], cells[4], cells[5], cells[6])
	}
	row("Mem:", mem)
	row("Swap:", swap)
	if total {
		// GNU's -t line: Mem plus Swap, field by field.
		sum := mem
		sum.Total += swap.Total
		sum.Used += swap.Used
		sum.Free += swap.Free
		sum.Available += swap.Available
		if mem.Shared > 0 {
			sum.Shared = mem.Shared
		}
		if mem.BuffCache > 0 {
			sum.BuffCache = mem.BuffCache
		}
		row("Total:", sum)
	}
	return 0
}

// diskRow is one line of df.
type diskRow struct {
	Filesystem string
	Type       string
	Size       int64
	Used       int64
	Avail      int64
	UsePercent int
	Inodes     int64
	IUsed      int64
	IFree      int64
	MountedOn  string
	// Device is the same for all mounts of one filesystem ("" when the platform
	// does not say).
	Device string
}

// runDf prints file system usage. -h is what people ask for first, so it is
// supported from the start.
func runDf(args []string, stdin *os.File, stdout, stderr *os.File) int {
	human, unit, rest, _ := parseUnitFlags(splitShortFlags(args, "t"))
	inodes, showType, posix := false, false, false
	var paths []string
	for _, a := range rest {
		switch a {
		case "-i", "--inodes":
			inodes = true
			continue
		case "-T", "--print-type":
			showType = true
			continue
		case "-P", "--portability":
			posix = true
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" && !strings.HasPrefix(a, "--") {
			// combined short options such as -iP
			ok := true
			for _, c := range a[1:] {
				switch c {
				case 'i':
					inodes = true
				case 'T':
					showType = true
				case 'P':
					posix = true
				default:
					ok = false
				}
			}
			if ok {
				continue
			}
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			fmt.Fprintf(stderr, "df: unknown option %q\n", a)
			return 2
		}
		paths = append(paths, a)
	}
	rows, err := readFileSystems()
	if err != nil {
		fmt.Fprintf(stderr, "df: %v\n", err)
		return 1
	}
	code := 0
	if len(paths) > 0 {
		var failed []error
		rows, failed = filterFileSystems(rows, paths)
		for _, err := range failed {
			// A caller that asked for a path must not read an empty table as an
			// empty disk.
			fmt.Fprintf(stderr, "df: %v\n", err)
			code = 1
		}
		if len(rows) == 0 {
			return 1
		}
	} else {
		rows = overview(rows)
	}
	format := blockFormatter(human, unit)

	// Column titles follow GNU: -P renames the size column to 1024-blocks and
	// the percentage to Capacity, -i switches the whole table to inodes.
	// A human-readable size column is called "Size" and a block column carries
	// its unit in the name, the way GNU labels them (acmesh-jag).
	sizeLabel := "1K-blocks"
	switch {
	case posix:
		sizeLabel = "1024-blocks"
	case human:
		sizeLabel = "Size"
	case unit == 1024*1024:
		sizeLabel = "1M-blocks"
	case unit == 1024*1024*1024:
		sizeLabel = "1G-blocks"
	case unit == 1:
		sizeLabel = "1B-blocks"
	}
	availLabel := "Available"
	if human && !posix {
		availLabel = "Avail"
	}
	header := []string{"Filesystem"}
	if showType {
		header = append(header, "Type")
	}
	if inodes {
		header = append(header, "Inodes", "IUsed", "IFree", "IUse%")
	} else if posix {
		header = append(header, sizeLabel, "Used", availLabel, "Capacity")
	} else {
		header = append(header, sizeLabel, "Used", availLabel, "Use%")
	}
	header = append(header, "Mounted on")

	var table [][]string
	for _, r := range rows {
		cells := []string{r.Filesystem}
		if showType {
			cells = append(cells, dashIfEmpty(r.Type))
		}
		if inodes {
			cells = append(cells, countOrDash(r.Inodes), countOrDash(r.IUsed), countOrDash(r.IFree), fmt.Sprintf("%d%%", percentUp(r.IUsed, r.Inodes)))
		} else if posix {
			cells = append(cells, blockCells(r, format, true)...)
		} else {
			cells = append(cells, blockCells(r, format, false)...)
		}
		cells = append(cells, r.MountedOn)
		table = append(table, cells)
	}
	printDfTable(stdout, header, table)
	return code
}

// overview is df without a path: one row for each filesystem, and none for the
// kernel's windows (proc, sysfs), which have no size.
func overview(rows []diskRow) []diskRow {
	seen := map[string]bool{}
	var out []diskRow
	for _, r := range rows {
		if r.Size == 0 || r.Device != "" && seen[r.Device] {
			continue
		}
		seen[r.Device] = true
		out = append(out, r)
	}
	return out
}

// blockCells is the size part of one df row. -P always reports blocks, so the
// formatting of -h does not apply there.
func blockCells(r diskRow, format func(int64) string, posix bool) []string {
	if posix {
		return []string{
			fmt.Sprintf("%d", (r.Size+1023)/1024),
			fmt.Sprintf("%d", (r.Used+1023)/1024),
			fmt.Sprintf("%d", (r.Avail+1023)/1024),
			fmt.Sprintf("%d%%", r.UsePercent),
		}
	}
	return []string{format(r.Size), format(r.Used), format(r.Avail), fmt.Sprintf("%d%%", r.UsePercent)}
}

// printDfTable lays the table out the way GNU does (measured 23.11.2026,
// acmesh-jag): the file system name stands left-aligned in a column of width 14
// or the longest name, whichever is wider, one space follows it, and every
// number column is right-aligned to the width of its own header or its longest
// value. A fixed 24/9 grid used to shift every number and made awk read the
// wrong column.
func printDfTable(stdout *os.File, header []string, table [][]string) {
	if len(header) == 0 {
		return
	}
	nameWidth := 14
	for _, row := range append([][]string{header}, table...) {
		if len(row) > 0 && len(row[0]) > nameWidth {
			nameWidth = len(row[0])
		}
	}
	widths := make([]int, len(header))
	for i, h := range header {
		widths[i] = 0
		if i > 0 {
			widths[i] = len(h)
		}
	}
	for _, row := range table {
		for i, c := range row {
			if i > 0 && i < len(widths) && len(c) > widths[i] {
				widths[i] = len(c)
			}
		}
	}
	write := func(cells []string) {
		var line strings.Builder
		line.WriteString(fmt.Sprintf("%-*s", nameWidth, cells[0]))
		for i, c := range cells[1:] {
			if i == len(cells)-2 {
				line.WriteString(" " + c)
				continue
			}
			line.WriteString(fmt.Sprintf(" %*s", widths[i+1], c))
		}
		fmt.Fprintln(stdout, line.String())
	}
	write(header)
	for _, row := range table {
		write(row)
	}
}

func countOrDash(n int64) string {
	if n < 0 {
		return "-"
	}
	return fmt.Sprintf("%d", n)
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// filterFileSystems keeps the rows that cover the given paths and reports the
// paths that do not exist or that no mount point covers.
func filterFileSystems(rows []diskRow, paths []string) (out []diskRow, failed []error) {
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			failed = append(failed, err)
			continue
		}
		abs, err := absPath(p)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		// The file behind a link counts, not the link.
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		best := -1
		for i, r := range rows {
			mount := r.MountedOn
			if !strings.HasSuffix(mount, string(os.PathSeparator)) {
				mount += string(os.PathSeparator)
			}
			if strings.HasPrefix(abs+string(os.PathSeparator), mount) {
				// ">=": of two mounts on one point the later one is on top.
				if best < 0 || len(r.MountedOn) >= len(rows[best].MountedOn) {
					best = i
				}
			}
		}
		if best >= 0 {
			out = append(out, rows[best])
			continue
		}
		failed = append(failed, fmt.Errorf("%s: not on a mounted file system", p))
	}
	return out, failed
}

// runDu sums the usage of directory trees.
//
//	du [-h] [-s] [-a] [-c] [-k|-m|-g] [PATH...]
func runDu(args []string, stdin *os.File, stdout, stderr *os.File) int {
	pre := splitShortFlags(args, "d")
	human, unit, rest, _ := parseUnitFlags(pre)
	rest = splitShortFlags(rest, "d")
	// -b changes what is measured (apparent size, not occupied blocks), not
	// just the unit, which parseUnitFlags alone cannot express (acmesh-yd7).
	apparent := hasAnyFlag(pre, "-b", "--bytes")
	oneFS := false
	summary := false
	all := false
	grandTotal := false
	maxDepth := -1
	var paths []string
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "-d" || a == "--max-depth":
			if i+1 >= len(rest) {
				fmt.Fprintln(stderr, "du: option '--max-depth' requires an argument")
				return 2
			}
			i++
			n, err := strconv.Atoi(rest[i])
			if err != nil || n < 0 {
				fmt.Fprintf(stderr, "du: invalid maximum depth %q\n", rest[i])
				return 2
			}
			maxDepth = n
			continue
		case strings.HasPrefix(a, "--max-depth="):
			v := strings.TrimPrefix(a, "--max-depth=")
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				fmt.Fprintf(stderr, "du: invalid maximum depth %q\n", v)
				return 2
			}
			maxDepth = n
			continue
		case strings.HasPrefix(a, "-d") && len(a) > 2:
			n, err := strconv.Atoi(a[2:])
			if err != nil || n < 0 {
				fmt.Fprintf(stderr, "du: invalid maximum depth %q\n", a[2:])
				return 2
			}
			maxDepth = n
			continue
		}
		switch a {
		case "-s", "--summarize":
			summary = true
		case "-a", "--all":
			all = true
		case "-c", "--total":
			grandTotal = true
		case "-x", "--one-file-system":
			oneFS = true
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "du: unknown option %q\n", a)
				return 2
			}
			paths = append(paths, a)
		}
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}
	format := blockFormatter(human, unit)
	seen := map[fileKey]bool{}
	var total int64
	code := 0
	fail := func(err error) {
		fmt.Fprintf(stderr, "du: %v\n", err)
		code = 1
	}
	for _, root := range paths {
		info, err := os.Lstat(root)
		if err != nil {
			fail(err)
			continue
		}
		if key, ok := keyOf(info); ok {
			if seen[key] {
				continue // counted below an earlier argument
			}
			seen[key] = true
		}
		if !info.IsDir() {
			size := usageOfB(info, root, apparent)
			fmt.Fprintf(stdout, "%s\t%s\n", format(size), root)
			total += size
			continue
		}
		rootDev, hasDev := devOf(info)
		if !oneFS {
			hasDev = false
		}
		size := walkUsage(stdout, fail, root, format, summary, all, seen, 0, maxDepth, apparent, hasDev, rootDev)
		// The path itself is always reported; -s only suppresses the children,
		// which is how GNU du behaves.
		fmt.Fprintf(stdout, "%s\t%s\n", format(size), root)
		total += size
	}
	if grandTotal {
		fmt.Fprintf(stdout, "%s\ttotal\n", format(total))
	}
	return code
}

// walkUsage sums one tree depth first and prints each directory (and each file
// with -a). Hard links are counted once, which is what GNU du does. What cannot be
// read goes to fail: a total that is silently too small is worse than none.
func walkUsage(stdout *os.File, fail func(error), root string, format func(int64) string, summary, all bool, seen map[fileKey]bool, depth, maxDepth int, apparent, oneFS bool, rootDev uint64) int64 {
	entries, err := os.ReadDir(root)
	if err != nil {
		fail(err)
	}
	// A directory occupies space of its own (4096 bytes on most filesystems)
	// and GNU counts it; without this the totals are one block per directory
	// short (acmesh-yd7).
	var total int64
	if info, lerr := os.Lstat(root); lerr == nil {
		total += usageOfB(info, root, apparent)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		full := duPath(root, e.Name())
		info, err := os.Lstat(full)
		if err != nil {
			fail(err)
			continue
		}
		if oneFS {
			if dev, ok := devOf(info); ok && dev != rootDev {
				continue // -x: stay on one filesystem
			}
		}
		if key, ok := keyOf(info); ok {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		if info.IsDir() {
			size := walkUsage(stdout, fail, full, format, summary, all, seen, depth+1, maxDepth, apparent, oneFS, rootDev)
			total += size
			// -d N prints children up to depth N; the root itself is depth 0.
			if !summary && (maxDepth < 0 || depth+1 <= maxDepth) {
				fmt.Fprintf(stdout, "%s\t%s\n", format(size), full)
			}
			continue
		}
		size := usageOfB(info, full, apparent)
		total += size
		if all && !summary && (maxDepth < 0 || depth+1 <= maxDepth) {
			fmt.Fprintf(stdout, "%s\t%s\n", format(size), full)
		}
	}
	return total
}

// duPath joins a child name without cleaning the path. filepath.Join turns
// "du ." into "sub/c.txt", but GNU prints "./sub/c.txt" and a script that greps
// for "^\." sees the difference.
func duPath(root, name string) string {
	if root == "" {
		return name
	}
	sep := string(os.PathSeparator)
	if strings.HasSuffix(root, sep) || strings.HasSuffix(root, "/") {
		return root + name
	}
	return root + sep + name
}

// hasAnyFlag reports whether one of the spellings is on the command line. It is
// used for switches whose meaning is not just a unit (-b measures differently).
func hasAnyFlag(args []string, names ...string) bool {
	for _, a := range args {
		if slices.Contains(names, a) {
			return true
		}
	}
	return false
}

// fileKey identifies a file for hard link detection.
type fileKey struct {
	Dev uint64
	Ino uint64
}
