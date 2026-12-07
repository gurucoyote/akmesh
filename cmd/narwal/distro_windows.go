//go:build windows && narwal_distro

package main

import (
	_ "embed"

	"github.com/gurucoyote/narwal"
)

// The rootfs this binary carries, so `akmesh narwal wsl-init` needs no file
// beside the exe: /bin/narwal and the few files WSL wants, no shell. Built by
// narwal's script; build-bb.sh runs it when the tags name narwal_distro.
//
//go:embed distro/narwal-wsl.tgz
var distroTar []byte

func init() { narwal.SetDistroTar(distroTar) }
