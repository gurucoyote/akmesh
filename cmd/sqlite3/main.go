// Command sqlite3 is the SQLite shell of the akmesh binary.
//
// It imports only akmesh/internal/sqlite3 and not internal/tools: the table in
// internal/tools pulls every command we own into the binary, and the SQLite
// engine is 5 MB that a build without this command must not pay (same rule as
// acmesh-mq1 for comm).
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/sqlite3"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.RunIO("sqlite3", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, sqlite3.Run))
}
