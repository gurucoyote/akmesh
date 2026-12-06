// Command kpm is the package manager from the kuhl module, reachable as its
// own command inside the akmesh binary. The code is not in this repository: see
// internal/toolnode for where it comes from.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/toolnode"
)

func main() {
	os.Exit(toolnode.Run("kpm"))
}
