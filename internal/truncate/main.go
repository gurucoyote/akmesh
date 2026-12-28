// Package truncate implements truncate, growing or shrinking a file to a size.

package truncate

import (
	"github.com/gurucoyote/akmesh/internal/shared"

	"fmt"
	"os"
	"strconv"
	"strings"
)

func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	size := ""
	reference := ""
	noCreate := false
	var files []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-r" || args[i] == "--reference":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "truncate: option '-r' needs a file")
				return 2
			}
			i++
			reference = args[i]
			continue
		case strings.HasPrefix(args[i], "--reference="):
			reference = strings.TrimPrefix(args[i], "--reference=")
			continue
		case strings.HasPrefix(args[i], "-r") && len(args[i]) > 2:
			reference = args[i][2:]
			continue
		}
		switch args[i] {
		case "-s", "--size":
			if i+1 >= len(args) {
				return 2
			}
			i++
			size = args[i]
		case "-c", "--no-create":
			noCreate = true
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				fmt.Fprintf(stderr, "truncate: unknown option %q\n", args[i])
				return 2
			}
			files = append(files, args[i])
		}
	}
	base := int64(-1) // the size a relative -s starts from, -1 for the file's own
	if reference != "" {
		// -r takes the size from another file instead of -s.
		info, err := os.Stat(reference)
		if err != nil {
			fmt.Fprintf(stderr, "truncate: %v\n", err)
			return 1
		}
		switch {
		case size == "":
			size = strconv.FormatInt(info.Size(), 10)
		case size[0] == '+' || size[0] == '-':
			base = info.Size()
		default:
			fmt.Fprintln(stderr, "truncate: you must specify a relative '--size' with '--reference'")
			return 1
		}
	}
	if size == "" || len(files) == 0 {
		fmt.Fprintln(stderr, "usage: truncate -s SIZE FILE...")
		return 2
	}
	// Checked before the first file is created or cut.
	if _, err := shared.ParseSize(size, 0); err != nil {
		fmt.Fprintf(stderr, "truncate: %v\n", err)
		return 1
	}
	code := 0
	for _, name := range files {
		if err := truncateTo(name, size, base, noCreate); err != nil {
			fmt.Fprintf(stderr, "truncate: %v\n", err)
			code = 1
		}
	}
	return code
}

func truncateTo(name, size string, base int64, noCreate bool) error {
	info, err := os.Stat(name)
	if err != nil {
		if noCreate {
			// GNU: -c says "do not create", and a missing file is then not an
			// error either - it exits 0 and stays quiet.
			return nil
		}
		// GNU truncate creates the file unless -c was given.
		f, cerr := os.OpenFile(name, os.O_CREATE|os.O_WRONLY, 0o644)
		if cerr != nil {
			return err
		}
		f.Close()
		info, err = os.Stat(name)
		if err != nil {
			return err
		}
	}
	cur := info.Size()
	if base < 0 {
		base = cur
	}
	target, err := shared.ParseSize(size, base)
	if err != nil {
		return err
	}
	target = max(target, 0) // "-s -100" on a shorter file empties it
	if target > cur {
		f, err := os.OpenFile(name, os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := f.Truncate(target); err != nil {
			return err
		}
		return f.Sync()
	}
	return os.Truncate(name, target)
}
