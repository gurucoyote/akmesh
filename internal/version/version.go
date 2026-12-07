// Package version carries the release number a build reports.
//
// Version is a var so the build can set it at link time:
//
//	go build -ldflags "-X github.com/gurucoyote/akmesh/internal/version.Version=v0.2.0"
//
// The dispatcher prints it for --version and -V in every binary, including the
// split ones, because the release number belongs to the source tree and not to
// one cut of it (docs/design/release.md).
package version

import "fmt"

// Version is the release this build was cut from; "dev" means an unstamped
// build, which is what a local build is until the tree carries a tag.
var Version = "dev"

// Line is what --version prints: the name the binary answers to, then the
// version. A dev build says so instead of pretending to be a release.
func Line(name string) string {
	return fmt.Sprintf("%s %s", name, Version)
}
