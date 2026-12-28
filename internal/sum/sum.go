// Package sum implements md5sum, sha1sum, sha256sum and sha512sum, plus the
// -c form that checks a list of checksums against the files it names.
//
// The checksum family lives in its own package so that a build which carries
// one of them carries only this code (acmesh-mq1). The commands used to be one
// entry in internal/tools, whose table pulls in every other tool.
package sum

import (
	"bufio"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"

	"github.com/gurucoyote/akmesh/internal/textout"
	"github.com/gurucoyote/akmesh/internal/usage"
)

// RunCommand is Run for a command name such as "sha256sum": the name carries
// the algorithm, the file names start after it (used by cmd/sha256sum and the
// other three).
func RunCommand(name string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return Run(strings.TrimSuffix(name, "sum"), args, stdin, stdout, stderr)
}

// Run executes one checksum command. kind is "md5", "sha1", "sha256" or
// "sha512"; the output format is "<hex>  <name>", with "-" for standard input.
func Run(kind string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var files []string
	check := false
	quiet, status := false, false
	for _, a := range args {
		switch a {
		case "-c", "--check":
			check = true
		case "-b", "--binary", "-t", "--text":
			// text and binary mode are the same here
		case "--quiet":
			quiet = true
		case "--status":
			status = true
		default:
			if len(a) > 0 && a[0] == '-' && a != "-" {
				// GNU: "unrecognized option '--bogus'", a Try line, exit 1 (acmesh-4qw).
				return usage.BadOption(kind+"sum", a, stderr, 1)
			}
			files = append(files, a)
		}
	}
	if check {
		if len(files) == 0 {
			files = []string{"-"}
		}
		out := bufio.NewWriter(stdout)
		messages := stderr
		var results io.Writer = out
		if status {
			messages, results = io.Discard, io.Discard
		}
		code := checkFiles(kind, files, stdin, results, messages, quiet)
		return textout.Finish(out, kind+"sum", stderr, code, 1)
	}
	if len(files) == 0 {
		files = []string{"-"}
	}
	code := 0
	out := bufio.NewWriter(stdout)
	for _, name := range files {
		sum, err := fileSum(kind, name, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "%ssum: %v\n", kind, err)
			code = 1
			continue
		}
		if escaped := escapeName.Replace(name); escaped != name {
			// GNU marks such a line, or a name could forge a second one.
			sum, name = `\`+sum, escaped
		}
		fmt.Fprintf(out, "%s  %s\n", sum, name)
	}
	return textout.Finish(out, kind+"sum", stderr, code, 1)
}

var (
	escapeName   = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)
	unescapeName = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\r`, "\r")
)

// checkFiles reads "hex  name" lines and verifies them. It prints the same
// three words GNU prints and exits 1 when a checksum did not match, so a script
// that checks `sha256sum -c` behaves the same as with the real tool.
func checkFiles(kind string, lists []string, stdin io.Reader, stdout, stderr io.Writer, quiet bool) int {
	failed := 0
	unreadable := 0
	checked := 0
	code := 0
	for _, list := range lists {
		var r io.Reader = stdin
		if list != "-" {
			f, err := os.Open(list)
			if err != nil {
				fmt.Fprintf(stderr, "%ssum: %v\n", kind, err)
				code = 1
				continue
			}
			defer f.Close()
			r = f
		}
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		before := checked
		for scanner.Scan() {
			// The end stays as it is: a file name may end with a blank.
			line := strings.TrimLeft(scanner.Text(), " \t")
			if line == "" || line[0] == '#' {
				continue
			}
			want, name, ok := splitLine(kind, line)
			if !ok {
				fmt.Fprintf(stderr, "%ssum: %s: improperly formatted checksum line\n", kind, list)
				continue
			}
			checked++
			got, err := fileSum(kind, name, stdin)
			if err != nil {
				// An unreadable file is not a wrong checksum: GNU counts the
				// two apart and says which it was.
				fmt.Fprintf(stdout, "%s: FAILED open or read\n", name)
				fmt.Fprintf(stderr, "%ssum: %s: %s\n", kind, name, gnuMessage(err))
				unreadable++
				continue
			}
			if !strings.EqualFold(got, want) {
				fmt.Fprintf(stdout, "%s: FAILED\n", name)
				failed++
				continue
			}
			if !quiet {
				fmt.Fprintf(stdout, "%s: OK\n", name)
			}
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintf(stderr, "%ssum: %v\n", kind, err)
			code = 1
		}
		// GNU names the list that had no usable line: "sha256sum: file: no
		// properly formatted checksum lines found", and 'standard input' for
		// stdin (quoted, because it carries a space).
		if checked == before {
			code = 1
			fmt.Fprintf(stderr, "%ssum: %s: no properly formatted checksum lines found\n", kind, listName(list))
		}
	}
	if failed > 0 {
		fmt.Fprintf(stderr, "%ssum: WARNING: %d computed checksum%s did NOT match\n",
			kind, failed, plural(failed))
	}
	if unreadable > 0 {
		fmt.Fprintf(stderr, "%ssum: WARNING: %d listed file%s could not be read\n",
			kind, unreadable, pluralS(unreadable))
	}
	if failed > 0 || unreadable > 0 {
		return 1
	}
	return code
}

// listName renders the list the way GNU does in its messages: the file as
// given, and 'standard input' (with quotes) when the list came from stdin.
func listName(list string) string {
	if list == "-" {
		return "'standard input'"
	}
	if strings.ContainsAny(list, " 	'\"") {
		return "'" + list + "'"
	}
	return list
}

// splitLine reads one line of a checksum list: the digest in the length of its
// kind, a blank, a blank or "*" (binary mode), the name. A backslash in front
// says that the name is escaped.
func splitLine(kind, line string) (string, string, bool) {
	line, escaped := strings.CutPrefix(line, `\`)
	h, err := newHash(kind)
	if err != nil {
		return "", "", false
	}
	n := 2 * h.Size()
	if len(line) < n+3 || line[n] != ' ' || (line[n+1] != ' ' && line[n+1] != '*') {
		return "", "", false
	}
	if _, err := hex.DecodeString(line[:n]); err != nil {
		return "", "", false
	}
	name := line[n+2:]
	if escaped {
		name = unescapeName.Replace(name)
	}
	return line[:n], name, true
}

// gnuMessage renders an open error the way GNU does: "name: No such file or
// directory" instead of Go's "open name: no such file or directory".
func gnuMessage(err error) string {
	if os.IsNotExist(err) {
		return "No such file or directory"
	}
	if os.IsPermission(err) {
		return "Permission denied"
	}
	return err.Error()
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func fileSum(kind, name string, stdin io.Reader) (string, error) {
	var r io.Reader = stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer f.Close()
		r = f
	}
	h, err := newHash(kind)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func newHash(kind string) (hash.Hash, error) {
	switch kind {
	case "md5":
		return md5.New(), nil
	case "sha1":
		return sha1.New(), nil
	case "sha256":
		return sha256.New(), nil
	case "sha512":
		return sha512.New(), nil
	}
	return nil, fmt.Errorf("unknown hash %q", kind)
}
