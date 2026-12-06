// Package toolnode carries the JavaScript runtime: kuhl, from the module
// github.com/gurucoyote/kuhl. Its package manager kpm comes from the same
// module and gets a table entry of its own, so both are separate commands
// rather than one command with a flag.
//
// The code does not live here: kuhl is a repository of its own that also builds
// standalone binaries. This package is the whole adapter - one table entry and
// one call per command.
//
// The runtime answers as "kuhl" only (Martin, 06.12.2026). A harness that looks
// for "node" gets an alias or a wrapper on its side; docs/design/akmesh.md has
// the two lines. A second table entry would not be an alias anyway: the
// dispatcher looks a command up by the name the binary was started as.
//
// Why its own block: the runtime adds 10,4 MB stripped to this binary (measured
// 06.12.2026, acmesh-duda). A build that does not offer a script runtime must
// not pay for it, which is what the block split is for (acmesh-58me). The full
// profile excludes the block by id ("exclude-group scripts").
package toolnode

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/cmdrun"
	"github.com/gurucoyote/kuhl"
)

// Commands is the table of this block.
var Commands = map[string]cmdrun.Func{
	"kuhl": runKuhl,
	"kpm":  runKPM,
}

// Run is the entry point for cmd/<name>/main.go.
func Run(name string) int { return cmdrun.Run(Commands, name) }

func runKuhl(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return kuhl.Command(args, stdin, stdout, stderr, "kuhl")
}

func runKPM(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return kuhl.KPMCommand(args, stdout, stderr)
}

