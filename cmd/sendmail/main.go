// Command sendmail is the sendmail(1) interface over SMTP submission,
// reachable as its own command inside the akmesh binary.
package main

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/policy"
	"github.com/gurucoyote/akmesh/internal/sendmail"
	"github.com/gurucoyote/akmesh/internal/usage"
)

func main() {
	policy.Enter()
	os.Exit(usage.Run("sendmail", os.Args[1:], os.Stdin, os.Stdout, os.Stderr, sendmail.Run))
}
