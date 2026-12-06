// Command node is the same runtime as kuhl, under the name a harness looks for.
// It is a separate entry point because the dispatcher reaches every command
// through cmd/<name>; the table entry and the code behind both names are one.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/toolnode"
)

func main() {
	os.Exit(toolnode.Run("node"))
}
