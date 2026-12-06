// Package toolkpm carries kpm, the package manager from the kuhl module
// (github.com/gurucoyote/kuhl/kpm).
//
// It is a package of its own, next to toolnode, and that is the point: a
// single adapter package would link every command it names into every binary
// that imports it. kpm brings esbuild and 4,3 MB, so a build that only wants
// to run scripts must not import it. The profiles decide which main files are
// generated (scripts/profiles/kuhl.txt and kpm.txt).
package toolkpm

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/cmdrun"
	"github.com/gurucoyote/kuhl/kpm"
)

// Commands is the table of this block.
var Commands = map[string]cmdrun.Func{
	"kpm": runKPM,
}

// Run is the entry point for cmd/kpm/main.go.
func Run(name string) int { return cmdrun.Run(Commands, name) }

func runKPM(args []string, _ *os.File, stdout, stderr *os.File) int {
	return kpm.Main(args, stdout, stderr)
}
