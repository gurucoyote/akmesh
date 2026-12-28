//go:build !linux

package policy

import (
	"fmt"
	"os"
	"sync"
)

var enterOnce sync.Once

// Enter applies the policy from AKMESH_POLICY before any command runs, once per
// process. A broken policy ends the process instead of letting it run
// unconfined: a typo in the policy file must never silently mean "no policy".
//
// On Linux the policy is applied by the launcher stage in confine_linux.go,
// which replaces Enter; there it is a no-op because init already acted.
func Enter() {
	enterOnce.Do(func() {
		if err := InitFromEnv(); err != nil {
			fmt.Fprintf(os.Stderr, "akmesh: %v\n", err)
			os.Exit(1)
		}
	})
}

// markedConfined is always false: only the Linux launcher sets the mark.
func markedConfined(string) bool { return false }

func (p *Policy) checkConfined() error { return p.Enforce() }
