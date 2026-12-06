//go:build windows

package main

import (
	"github.com/gurucoyote/akmesh/internal/wslrun"
	"github.com/gurucoyote/narwal"
)

// akmesh' route into a distribution: on Windows a box cannot run, so the call
// goes to /bin/akmesh inside WSL (acmesh-4uu2). The route names the
// distribution, its /bin/akmesh and the image script - akmesh artefacts, which
// is why it lives here and not in the narwal module. The module only asks for
// the route; without one it refuses the call honestly.
func init() {
	narwal.SetForward(wslrun.Run)
}
