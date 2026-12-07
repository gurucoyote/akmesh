//go:build linux

// Package mountwin mounts the Windows drives that WSL did not mount at start.
//
// WSL mounts the drives it finds when the distribution starts (in this setup
// only C:), so a stick that is plugged in later has no /mnt/d. The session
// shell is akmesh itself, and a shell loop over the letters did not hold up
// (acmesh-y3ej), so the loop lives here: one drvfs mount per letter through
// our own mount, and one line per drive that came up.
package mountwin

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gurucoyote/akmesh/internal/mount"
)

// mountsFile is read to know which points already exist; a test points it at a
// fixture.
var mountsFile = "/proc/self/mounts"

// runMount is mount.Run, replaceable so a test does not need a real drive.
var runMount = mount.Run

// mountedPoints returns the mount points listed in /proc/self/mounts.
func mountedPoints(path string) map[string]struct{} {
	points := make(map[string]struct{})
	data, err := os.ReadFile(path)
	if err != nil {
		return points
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			points[fields[1]] = struct{}{}
		}
	}
	return points
}

// letters turns the arguments into drive letters. Without arguments every
// letter C to Z is tried; an argument is "D:" or "d" and anything else is
// refused.
func letters(args []string) ([]byte, error) {
	if len(args) == 0 {
		var all []byte
		for c := byte('c'); c <= 'z'; c++ {
			all = append(all, c)
		}
		return all, nil
	}
	var out []byte
	for _, a := range args {
		s := strings.TrimSuffix(strings.TrimSpace(a), ":")
		if len(s) != 1 || !isLetter(s[0]) {
			return nil, fmt.Errorf("%q is not a drive letter", a)
		}
		out = append(out, byte(strings.ToLower(s)[0]))
	}
	return out, nil
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// run is the command body. It mounts every letter that is not mounted yet and
// prints one line per new drive; failures stay silent, because a drive that is
// not connected is the normal case.
func run(args []string, stdout, stderr io.Writer) int {
	wanted, err := letters(args)
	if err != nil {
		fmt.Fprintf(stderr, "mountwin: %v\n", err)
		fmt.Fprintln(stderr, "usage: mountwin [DRIVE...]")
		return 1
	}
	have := mountedPoints(mountsFile)
	mounted, failed := 0, 0
	sink, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintf(stderr, "mountwin: %v\n", err)
		return 1
	}
	defer sink.Close()
	for _, c := range wanted {
		letter := strings.ToUpper(string(c))
		point := "/mnt/" + string(c)
		if _, ok := have[point]; ok {
			continue
		}
		code := runMount([]string{"-t", "drvfs", letter + ":", point},
			nil, sink, sink)
		if code != 0 {
			failed++
			continue
		}
		mounted++
		fmt.Fprintf(stdout, "%s: at %s\n", letter, point)
	}
	if mounted == 0 {
		fmt.Fprintln(stderr, "mountwin: nothing new; a drive that is not connected stays out")
		if len(args) > 0 && failed > 0 {
			return 1
		}
	}
	return 0
}

// Run is the command: mountwin [-h] [DRIVE...].
func Run(args []string, stdin, stdout, stderr *os.File) int {
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Fprintln(stdout, "usage: mountwin [DRIVE...]")
			fmt.Fprintln(stdout, "       mountwin                  try every letter C to Z")
			fmt.Fprintln(stdout, "  mounts a Windows drive as drvfs on /mnt/<letter>; a drive that is")
			fmt.Fprintln(stdout, "  already mounted or not connected prints nothing")
			return 0
		}
	}
	return run(args, stdout, stderr)
}
