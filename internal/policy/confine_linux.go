//go:build linux

package policy

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

// Landlock restricts the calling thread and every thread created after it.
// The Go runtime already has several threads before main runs, so a ruleset
// applied in main leaves those threads unconfined; work that lands on them (a
// pipeline's first stage, for instance) escapes (acmesh-ztjc).
//
// The way out is a launcher stage that replaces the process image twice:
//
//	stage 0  policy set, nothing applied: exec self with AKMESH_CONFINING=1
//	stage 1  apply the ruleset on a locked thread, then exec self with
//	         AKMESH_CONFINED=1. execve drops every other thread.
//	stage 2  the command itself: the kernel already confines it, and its
//	         runtime threads inherit the domain.
//
// This runs in init, before main and before any dispatcher resolves a command
// name, so it covers the full binary, the split binaries and the per-command
// mains alike. No argument is added: argv stays the command's own.
const (
	confiningEnv = "AKMESH_CONFINING"
	confinedEnv  = "AKMESH_CONFINED"
	policyJSON   = "AKMESH_POLICY_JSON"
)

func init() {
	path := os.Getenv("AKMESH_POLICY")
	if path == "" {
		return
	}
	if os.Getenv(confinedEnv) != "" {
		// Stage 2: the domain came with the exec, InitFromEnv only has to
		// publish it (it skips Enforce under this marker).
		if err := InitFromEnv(); err != nil {
			failConfine(err)
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		failConfine(fmt.Errorf("policy: cannot find own binary: %w", err))
	}
	if os.Getenv(confiningEnv) != "" {
		p, err := LoadFile(path)
		if err != nil {
			failConfine(err)
		}
		// Read the text before the ruleset goes on: afterwards the policy file
		// is usually outside the granted paths, and the final image needs the
		// text to publish the policy without reading it again.
		raw, err := os.ReadFile(path)
		if err != nil {
			failConfine(err)
		}
		// The thread that execs must be the one carrying the ruleset.
		runtime.LockOSThread()
		if err := p.Enforce(); err != nil {
			failConfine(fmt.Errorf("policy %s: %w", path, err))
		}
		env := []string{}
		for _, kv := range os.Environ() {
			if len(kv) > len(confiningEnv) && kv[:len(confiningEnv)+1] == confiningEnv+"=" {
				continue
			}
			env = append(env, kv)
		}
		env = append(env, confinedEnv+"=1", policyJSON+"="+string(raw))
		if err := unix.Exec(self, os.Args, env); err != nil {
			failConfine(fmt.Errorf("policy: cannot restart the command: %w", err))
		}
		return
	}
	// Stage 0: leave the decision to a process image that can be confined
	// before its runtime starts.
	if err := unix.Exec(self, os.Args, append(os.Environ(), confiningEnv+"=1")); err != nil {
		failConfine(fmt.Errorf("policy: cannot start the launcher stage: %w", err))
	}
}

func failConfine(err error) {
	fmt.Fprintf(os.Stderr, "akmesh: %v\n", err)
	os.Exit(1)
}

// Enter is a no-op on Linux: init has already applied the policy or ended the
// process. It stays so every per-command main can keep calling it.
func Enter() {}
