// Command keycrypt opens, seals and describes a private key file.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/keycrypt"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.Run("keycrypt", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, keycrypt.Run))
}
