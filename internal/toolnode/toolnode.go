// Package toolnode carries the JavaScript runtime: kuhl under its own name and
// under the name a harness expects, node.
//
// The code does not live here: it is the module github.com/gurucoyote/kuhl, a
// repository of its own that also builds a standalone binary. This package is
// the whole adapter - a table entry and two calls into kuhl.Command.
//
// Why its own block: goja plus the runtime is about 15 MB stripped, the largest
// single addition this binary could get (measured 06.12.2026). A build that
// does not offer a script runtime must not pay for it, which is what the block
// split is for (acmesh-58me). The full profile excludes the block by id
// ("exclude-group scripts") and keeps its size.
package toolnode

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/cmdrun"
	"github.com/gurucoyote/kuhl"
)

// Commands is the table of this block. Both names run the same code; the name
// only changes what the usage text and the error lines say.
var Commands = map[string]cmdrun.Func{
	"kuhl": runKuhl,
	"node": runNode,
}

// Run is the entry point for cmd/<name>/main.go.
func Run(name string) int { return cmdrun.Run(Commands, name) }

func runKuhl(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return kuhl.Command(args, stdin, stdout, stderr, "kuhl")
}

func runNode(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return kuhl.Command(args, stdin, stdout, stderr, "node")
}
