// Command envsubst is the envsubst tool from internal/tools, reachable as its own command
// inside the akmesh binary. The implementation sits in the tools table, like
// every command of ours that needs no package of its own (see acmesh-mq1).
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/tools"

	"github.com/gurucoyote/akmesh/internal/policy"
)

func main() {
	policy.Enter()
	os.Exit(tools.Run("envsubst"))
}
