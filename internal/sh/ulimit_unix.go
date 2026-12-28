//go:build !windows

package sh

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
	"mvdan.cc/sh/v3/interp"
)

// limits are the resources of ulimit, with the units ash and dash use.
var limits = []struct {
	flag byte
	res  int
	unit uint64
	name string
}{
	{'t', unix.RLIMIT_CPU, 1, "cpu time (seconds)"},
	{'f', unix.RLIMIT_FSIZE, 512, "file size (512-blocks)"},
	{'d', unix.RLIMIT_DATA, 1024, "data seg size (kb)"},
	{'s', unix.RLIMIT_STACK, 1024, "stack size (kb)"},
	{'c', unix.RLIMIT_CORE, 512, "core file size (512-blocks)"},
	{'m', unix.RLIMIT_RSS, 1024, "resident set size (kb)"},
	{'l', unix.RLIMIT_MEMLOCK, 1024, "locked memory (kb)"},
	{'p', unix.RLIMIT_NPROC, 1, "processes"},
	{'n', unix.RLIMIT_NOFILE, 1, "file descriptors"},
	{'v', unix.RLIMIT_AS, 1024, "address space (kb)"},
}

// ulimitCall answers the ulimit builtin, which mvdan/sh lists but does not
// have. Like umask it changes the process, so a subshell changes its parent too.
//
// shortcut: `ulimit -n` shows the soft limit as Go raised it at start (to the
// hard one), while programs still get the original; it needs a way to ask the
// runtime for it.
func ulimitCall(stderr io.Writer) interp.CallHandlerFunc {
	return func(ctx context.Context, args []string) ([]string, error) {
		if len(args) == 0 || args[0] != "ulimit" {
			return args, nil
		}
		if err := ulimit(args[1:], interp.HandlerCtx(ctx).Stdout); err != nil {
			fmt.Fprintf(stderr, "ulimit: %v\n", err)
			return []string{"false"}, nil
		}
		return []string{"true"}, nil
	}
}

func ulimit(args []string, out io.Writer) error {
	which, soft, hard, all, value := byte('f'), false, false, false, ""
	for _, a := range args {
		if len(a) < 2 || a[0] != '-' {
			if value != "" {
				return fmt.Errorf("too many arguments")
			}
			value = a
			continue
		}
		for _, c := range []byte(a[1:]) {
			switch {
			case c == 'S':
				soft = true
			case c == 'H':
				hard = true
			case c == 'a':
				all = true
			default:
				which = c
				if c == 'u' {
					which = 'p' // bash's name for it
				}
			}
		}
	}
	found := false
	for _, l := range limits {
		if !all && l.flag != which {
			continue
		}
		found = true
		var lim unix.Rlimit
		if err := unix.Getrlimit(l.res, &lim); err != nil {
			return err
		}
		if value == "" || all {
			v, text := lim.Cur, "unlimited"
			if hard && !soft {
				v = lim.Max
			}
			if v != unix.RLIM_INFINITY {
				text = strconv.FormatUint(v/l.unit, 10)
			}
			if all {
				text = fmt.Sprintf("-%c: %-30s %s", l.flag, l.name, text)
			}
			fmt.Fprintln(out, text)
			continue
		}
		v := uint64(unix.RLIM_INFINITY)
		if !strings.EqualFold(value, "unlimited") {
			n, err := strconv.ParseUint(value, 10, 53)
			if err != nil {
				return fmt.Errorf("bad number %q", value)
			}
			v = n * l.unit
		}
		if soft || !hard {
			lim.Cur = v
		}
		if hard || !soft {
			lim.Max = v
		}
		if err := unix.Setrlimit(l.res, &lim); err != nil {
			return fmt.Errorf("error setting limit: %v", err)
		}
	}
	if !found {
		return fmt.Errorf("unsupported option -%c, use -SHa and one of -tfdscmlpnv", which)
	}
	return nil
}
