// Command sign makes and checks a signature over a file.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/sign"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.Run("sign", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, sign.Run))
}
