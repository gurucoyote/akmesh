package env

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/gurucoyote/akmesh/internal/shared"
)

// runEnv implements env [-i] [-u NAME]... [NAME=VALUE]... [COMMAND [ARG]...].
//
// Without a command it prints the environment; with one it starts the command
// with the adjusted environment and returns its exit code. This is the one
// command here that starts another process, so it passes the standard streams
// through untouched.
func Run(args []string, stdin *os.File, stdout, stderr *os.File) int {
	var (
		clearEnv bool
		unset    []string
		assigns  []string
		command  []string
	)
	end := "\n"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-i" || a == "--ignore-environment" || a == "-":
			clearEnv = true
		case a == "-0" || a == "--null":
			end = "\x00"
		case a == "-u" || a == "--unset":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "env: -u needs a name")
				return 2
			}
			i++
			unset = append(unset, args[i])
		case strings.HasPrefix(a, "-u") && len(a) > 2:
			unset = append(unset, a[2:])
		case strings.HasPrefix(a, "--unset="):
			unset = append(unset, strings.TrimPrefix(a, "--unset="))
		case a == "--":
			// Assignments still count after it.
			for i++; i < len(args) && strings.Contains(args[i], "="); i++ {
				assigns = append(assigns, args[i])
			}
			command = args[min(i, len(args)):]
			i = len(args)
		case strings.HasPrefix(a, "-") && a != "-":
			fmt.Fprintf(stderr, "env: unknown option %q\n", a)
			return 2
		case strings.Contains(a, "="):
			assigns = append(assigns, a)
		default:
			command = append(command, args[i:]...)
			i = len(args)
		}
	}
	base := os.Environ()
	var result []string
	if !clearEnv {
		for _, kv := range base {
			name, _, _ := strings.Cut(kv, "=")
			if contains(unset, name) {
				continue
			}
			result = append(result, kv)
		}
	}
	for _, kv := range assigns {
		name, _, _ := strings.Cut(kv, "=")
		result = append(result, kv)
		// A later assignment to the same name replaces the earlier one.
		result = dedupeEnv(result, name)
	}

	if len(command) == 0 {
		for _, kv := range result {
			fmt.Fprint(stdout, kv, end)
		}
		return 0
	}

	if end != "\n" {
		fmt.Fprintln(stderr, "env: cannot specify --null (-0) with command")
		return 125
	}
	// The command is looked up in the PATH it will get, not in ours.
	for _, kv := range result {
		if name, value, _ := strings.Cut(kv, "="); name == "PATH" {
			os.Setenv(name, value)
		}
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = result
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			fmt.Fprintf(stderr, "env: %v\n", err)
		}
	}
	return shared.ChildStatus(err)
}

func contains(list []string, name string) bool {
	return slices.Contains(list, name)
}

// dedupeEnv keeps only the last entry for name, which is the one we just added.
func dedupeEnv(env []string, name string) []string {
	last := ""
	seenLast := false
	for _, e := range slices.Backward(env) {
		key, _, _ := strings.Cut(e, "=")
		if key == name && !seenLast {
			last = e
			seenLast = true
			break
		}
	}
	if !seenLast {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if key, _, _ := strings.Cut(kv, "="); key == name {
			continue
		}
		out = append(out, kv)
	}
	return append(out, last)
}
