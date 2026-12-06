// Package toolsqlite is the block table for the SQLite shell.
//
// Why a block of its own: the engine adds several megabytes and must stay out
// of every binary that does not carry the command (docs/design/split.md,
// acmesh-s1hn). cmd/sqlite3 imports internal/sqlite3 directly for the same
// reason the other blocks do not go through internal/tools.
package toolsqlite

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/cmdrun"
	"github.com/gurucoyote/akmesh/internal/sqlite3"
)

// Commands is this block's table.
var Commands = map[string]cmdrun.Func{
	"sqlite3": runSQLite3,
}

func runSQLite3(args []string, stdin, stdout, stderr *os.File) int {
	return sqlite3.Run(args, stdin, stdout, stderr)
}

// Run is the entry point for a cmd/<name>/main.go that dispatches by table.
func Run(name string) int { return cmdrun.Run(Commands, name) }
