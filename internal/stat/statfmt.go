package stat

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gurucoyote/akmesh/internal/ls"
)

// statFields is everything an agent asks stat for, gathered once per file.
// The numbers that Windows cannot provide stay zero; the text fields say
// "unknown" rather than inventing a value.
type statFields struct {
	name  string
	info  os.FileInfo
	extra fileStatExtra
}

// expandStatFormat replaces the % directives GNU stat knows. It walks the
// string once so that "%%" works and a directive is never mistaken for text.
func expandStatFormat(format string, d statFields) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 >= len(format) {
			b.WriteByte(c)
			continue
		}
		// Flags, width and precision stand between the "%" and the directive.
		end := i + 1
		for end < len(format) && strings.IndexByte("-+ #0123456789.", format[end]) >= 0 {
			end++
		}
		if end == len(format) {
			b.WriteString(format[i:])
			break
		}
		b.WriteString(pad(format[i+1:end], format[end], statDirective(format[end], d)))
		i = end
	}
	return b.String()
}

// pad applies the flags and the width of a directive: "%5s", "%-10n", "%#a".
func pad(spec string, directive byte, value string) string {
	digits := strings.TrimLeft(spec, "-+ #0")
	flags := spec[:len(spec)-len(digits)]
	if directive == 'a' && strings.Contains(flags, "#") {
		value = "0" + value
	}
	digits, _, _ = strings.Cut(digits, ".")
	width, _ := strconv.Atoi(digits)
	fill := width - utf8.RuneCountInString(value)
	switch {
	case fill <= 0:
		return value
	case strings.Contains(flags, "-"):
		return value + strings.Repeat(" ", fill)
	case strings.Contains(flags, "0"):
		return strings.Repeat("0", fill) + value
	}
	return strings.Repeat(" ", fill) + value
}

func statDirective(c byte, d statFields) string {
	info, ex := d.info, d.extra
	switch c {
	case '%':
		return "%"
	case 'n':
		return d.name
	case 'N':
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(d.name); err == nil {
				return "'" + d.name + "' -> '" + target + "'"
			}
		}
		return "'" + d.name + "'"
	case 's':
		return strconv.FormatInt(info.Size(), 10)
	case 'a':
		return strconv.FormatUint(uint64(ls.UnixPerm(info.Mode())), 8)
	case 'A':
		return ls.ModeString(info.Mode())
	case 'f':
		return strconv.FormatUint(uint64(rawMode(info)), 16)
	case 'F':
		return fileTypeOf(info)
	case 'i':
		return strconv.FormatUint(ex.Inode, 10)
	case 'h':
		return strconv.FormatUint(ex.Links, 10)
	case 'u':
		return strconv.FormatUint(ex.UID, 10)
	case 'g':
		return strconv.FormatUint(ex.GID, 10)
	case 'U':
		return userName(ex.UID)
	case 'G':
		return groupName(ex.GID)
	case 'b':
		return strconv.FormatUint(ex.Blocks, 10)
	case 'B':
		return "512"
	case 'o':
		return strconv.FormatUint(ex.IOBlock, 10)
	case 'd':
		return strconv.FormatUint(ex.Device, 10)
	case 'D':
		return strconv.FormatUint(ex.Device, 16)
	case 't':
		return strconv.FormatUint(ex.RdevMajor, 16)
	case 'T':
		return strconv.FormatUint(ex.RdevMinor, 16)
	case 'x':
		return ex.Atime.Format("2006-01-02 15:04:05.000000000 -0700")
	case 'X':
		return strconv.FormatInt(ex.Atime.Unix(), 10)
	case 'y':
		return info.ModTime().Format("2006-01-02 15:04:05.000000000 -0700")
	case 'Y':
		return strconv.FormatInt(info.ModTime().Unix(), 10)
	case 'z':
		return ex.Ctime.Format("2006-01-02 15:04:05.000000000 -0700")
	case 'Z':
		return strconv.FormatInt(ex.Ctime.Unix(), 10)
	case 'w':
		return "-"
	case 'W':
		return "0"
	case 'm':
		return mountPoint(d.name)
	default:
		return "%" + string(c)
	}
}

// rawMode is the unix st_mode word; on Windows only the portable bits exist.
func rawMode(info os.FileInfo) uint32 {
	mode := ls.UnixPerm(info.Mode())
	switch m := info.Mode(); {
	case m.IsDir():
		return mode | 0o040000
	case m&os.ModeSymlink != 0:
		return mode | 0o120000
	case m&os.ModeNamedPipe != 0:
		return mode | 0o010000
	case m&os.ModeSocket != 0:
		return mode | 0o140000
	case m&os.ModeCharDevice != 0:
		return mode | 0o020000
	case m&os.ModeDevice != 0:
		return mode | 0o060000
	}
	return mode | 0o100000
}

// terseStat is GNU stat -t: one line, space separated, no labels.
func terseStat(d statFields) string {
	fields := []string{
		d.name,
		strconv.FormatInt(d.info.Size(), 10),
		strconv.FormatUint(d.extra.Blocks, 10),
		// GNU stat -t prints %f and %D in hex, not decimal.
		strconv.FormatUint(uint64(rawMode(d.info)), 16),
		strconv.FormatUint(d.extra.UID, 10),
		strconv.FormatUint(d.extra.GID, 10),
		strconv.FormatUint(d.extra.Device, 16),
		strconv.FormatUint(d.extra.Inode, 10),
		strconv.FormatUint(d.extra.Links, 10),
		strconv.FormatUint(d.extra.RdevMajor, 16),
		strconv.FormatUint(d.extra.RdevMinor, 16),
		strconv.FormatInt(d.extra.Atime.Unix(), 10),
		strconv.FormatInt(d.info.ModTime().Unix(), 10),
		strconv.FormatInt(d.extra.Ctime.Unix(), 10),
		"0",
		strconv.FormatUint(d.extra.IOBlock, 10),
	}
	return strings.Join(fields, " ") + "\n"
}

// statTimeFormat is the timestamp shape GNU prints in the default block: the
// nanoseconds and the offset are part of it, an agent may parse either.
const statTimeFormat = "2006-01-02 15:04:05.000000000 -0700"

// statTime prints a timestamp, or "-" when the platform does not know it. GNU
// prints "-" for an unknown birth time, so an agent checks the same thing.
func statTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format(statTimeFormat)
}

// deviceParts splits a dev_t the way the Linux kernel does. It lives here
// because the default block shows the device number on every platform.
func deviceParts(dev uint64) (uint64, uint64) {
	major := (dev >> 8) & 0xfff
	major |= (dev >> 32) &^ 0xfff
	minor := (dev & 0xff) | ((dev >> 12) &^ 0xff)
	return major, minor
}

// defaultStat is what stat prints without -c: the block GNU prints, with the
// labels an agent looks for. The birth time stays "-" because no target of ours
// reports it.
func defaultStat(d statFields) string {
	info, ex := d.info, d.extra
	major, minor := deviceParts(ex.Device)
	var b strings.Builder
	fmt.Fprintf(&b, "  File: %s\n", d.name)
	fmt.Fprintf(&b, "  Size: %-10d\tBlocks: %-10d IO Block: %-6d %s\n",
		info.Size(), ex.Blocks, ex.IOBlock, fileTypeOf(info))
	fmt.Fprintf(&b, "Device: %d,%d\tInode: %-10d  Links: %d\n", major, minor, ex.Inode, ex.Links)
	fmt.Fprintf(&b, "Access: (%04o/%s)  Uid: (%5d/%8s)   Gid: (%5d/%8s)\n",
		ls.UnixPerm(info.Mode()), ls.ModeString(info.Mode()), ex.UID, userName(ex.UID), ex.GID, groupName(ex.GID))
	fmt.Fprintf(&b, "Access: %s\n", statTime(ex.Atime))
	fmt.Fprintf(&b, "Modify: %s\n", info.ModTime().Format(statTimeFormat))
	fmt.Fprintf(&b, "Change: %s\n", statTime(ex.Ctime))
	b.WriteString(" Birth: -\n")
	return b.String()
}

// expandFsFormat fills the directives of stat -f. An unknown directive prints
// "?" as GNU does, so a typo in a format is visible instead of silent.
func expandFsFormat(format string, fs map[byte]string) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 >= len(format) {
			b.WriteByte(c)
			continue
		}
		i++
		if format[i] == '%' {
			b.WriteByte('%')
			continue
		}
		if v, ok := fs[format[i]]; ok {
			b.WriteString(v)
		} else {
			b.WriteString("?")
		}
	}
	return b.String()
}

// defaultFsStat is the block GNU stat -f prints without -c, reduced to the
// lines an agent reads: name, type, block size and the free space.
func defaultFsStat(name string, fs map[byte]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  File: %q\n", name)
	fmt.Fprintf(&b, "    ID: %s Namelen: %s     Type: %s\n", fsID(fs), fs['l'], fs['T'])
	fmt.Fprintf(&b, "Block size: %s       Fundamental block size: %s\n", fs['s'], fs['S'])
	fmt.Fprintf(&b, "Blocks: Total: %s      Free: %s      Available: %s\n", fs['b'], fs['f'], fs['a'])
	fmt.Fprintf(&b, "Inodes: Total: %s      Free: %s\n", fs['c'], fs['d'])
	return b.String()
}

// fsID prints the file system id in hex, as GNU does. The value comes from the
// kernel, so the digits differ from host to host; the shape does not.
func fsID(fs map[byte]string) string {
	id := fs['i']
	if id == "" {
		return "?"
	}
	if n, err := strconv.ParseUint(id, 10, 64); err == nil {
		return strconv.FormatUint(n, 16)
	}
	return id
}

// terseFsStat is stat -f -t: one line in the field order GNU uses, so an agent
// that splits on spaces reads the same positions.
func terseFsStat(name string, fs map[byte]string) string {
	fields := []string{name, fsID(fs), fs['l'], fs['T'], fs['s'], fs['S'],
		fs['b'], fs['f'], fs['a'], fs['c'], fs['d']}
	return strings.Join(fields, " ") + "\n"
}

// unescapePrintf turns the backslash escapes GNU accepts in --printf into the
// characters they mean. -c does not do this, which is why the caller only
// passes a --printf format here.
func unescapePrintf(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'v':
			b.WriteByte('\v')
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '0', '1', '2', '3', '4', '5', '6', '7':
			// up to three octal digits: "%n\0" is what feeds "xargs -0"
			end := i
			for end < len(s) && end < i+3 && s[end] >= '0' && s[end] <= '7' {
				end++
			}
			n, _ := strconv.ParseUint(s[i:end], 8, 16)
			b.WriteByte(byte(n))
			i = end - 1
		default:
			// Unknown escape: GNU keeps it verbatim.
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
