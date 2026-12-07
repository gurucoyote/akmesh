# distro

The rootfs narwal carries inside akmesh.exe, built by narwal's own script:

    ../narwal/scripts/make-narwal-distro.sh --arch amd64 --out cmd/narwal/distro/narwal-wsl.tgz

build-bb.sh runs that itself when the build tags name narwal_distro. The tar is
build output and is not in git; without the tag, `akmesh narwal wsl-init` asks
for --tar and says so.
