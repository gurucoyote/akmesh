//go:build linux

package policy

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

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
//	         AKMESH_CONFINED=<policy path>. execve drops every other
//	         thread.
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
	if markedConfined(path) {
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
		env := append(cleanEnv(), confinedEnv+"="+path, policyJSON+"="+string(raw))
		if err := unix.Exec(self, os.Args, env); err != nil {
			failConfine(fmt.Errorf("policy: cannot restart the command: %w", err))
		}
		return
	}
	// Stage 0: leave the decision to a process image that can be confined
	// before its runtime starts.
	if err := unix.Exec(self, os.Args, append(cleanEnv(), confiningEnv+"=1")); err != nil {
		failConfine(fmt.Errorf("policy: cannot start the launcher stage: %w", err))
	}
}

// cleanEnv is the environment without the marks of an earlier launch, of which a
// lookup would find the old value first.
func cleanEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == confiningEnv || name == confinedEnv || name == policyJSON
	})
}

// markedConfined reports whether the launcher says it applied this very policy.
// Another one, set by a command inside the first, goes through the launcher too
// and is stacked on top.
func markedConfined(path string) bool { return os.Getenv(confinedEnv) == path }

// checkConfined makes sure that the mark is true, as anybody can set a variable:
// no_new_privs has to be on, and listing / has to fail unless the policy allows it.
// shortcut: with a policy that grants / only the first half can be checked.
func (p *Policy) checkConfined() error {
	errNotConfined := fmt.Errorf("%s is set, but the policy is not in force", confinedEnv)
	if on, err := unix.PrctlRetInt(unix.PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0); err != nil || on != 1 {
		return errNotConfined
	}
	root, err := os.Stat("/")
	if err != nil {
		return err
	}
	for _, path := range slices.Concat(p.read, p.write, p.exec) {
		if info, err := os.Stat(path); err == nil && os.SameFile(info, root) {
			return nil
		}
	}
	if dir, err := os.Open("/"); err == nil {
		dir.Close()
		return errNotConfined
	}
	return nil
}

func failConfine(err error) {
	fmt.Fprintf(os.Stderr, "akmesh: %v\n", err)
	os.Exit(1)
}

// Enter is a no-op on Linux: init has already applied the policy or ended the
// process. It stays so every per-command main can keep calling it.
func Enter() {}
