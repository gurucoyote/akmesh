# Release numbering

akmesh is pre-1.0 and says so. The number a build reports is the number of the
tree it came from, and every binary of that tree answers the same one:

    $ akmesh --version
    akmesh v0.2.0
    $ akmesh-docs -V
    akmesh-docs v0.2.0

A build without `AKMESH_VERSION` prints `dev`, so a binary from a working copy
cannot be mistaken for a release.

## The scheme

`vMAJOR.MINOR.PATCH`, all releases tagged `v...` in git, which is what starts
`.github/workflows/release.yaml`.

While MAJOR is 0:

- **MINOR** goes up when a user can see a difference: a command is added or
  removed, a flag changes meaning, a documented output changes, or the capability
  cut of a download changes. Adding a command counts even when nothing breaks,
  because the command list is the product.
- **PATCH** is everything else that is shipped: bug fixes, documentation, tests,
  build changes, and measurement corrections. A patch release must not change
  the command list.
- MAJOR stays 0 until the command set has survived one full section without a
  removal and the profiles in `scripts/profiles/` are settled. Then 1.0 means:
  the command list may still grow, but a name that exists keeps working, and a
  release removes nothing without a major bump.

After 1.0 the usual rule applies: MAJOR for removals or changed meaning, MINOR
for additions, PATCH for fixes.

## What a release is

A tag, not a branch. `git tag -a v0.2.0 -m "..."` after the tree is clean and the
batteries pass, then push the tag. The workflow checks the same batteries, builds
the cuts, and publishes the archives with one checksum file; a failed check
publishes nothing.

The tag carries the history of what changed, so a release never needs a second
version string in a file:

- The number appears once, in the tag. `scripts/package-release.sh` passes it to
  the build (`AKMESH_VERSION`), and the build puts it into the binaries.
- The tag message names the release in one line and the user-visible changes
  below it, plus the command that proves each number that changed (size, battery
  count).
- Split binaries and the full binary share the number. A cut is a property of the
  release, not a version of its own.

## Prehistory

There was no 0.1 release. Around the time sqlite3 landed, narwal still lived
inside the akmesh repository, so the tree was not one product and nothing was
published from it. 0.2 is the first number a download is allowed to carry
(decision Martin, 07.12.2026). Everything before it is history in
`progress.txt` and `docs/measurements.md`.

## Publishing when a tag push is missed

A moved tag does not reliably start the workflow, and a failed run leaves a tag
that never published. `release.yaml` therefore has a manual entry as well:
`gh workflow run release -f version=v0.2.0` publishes the tag by name, with the
same checks and the same artifacts. Use it instead of inventing a number to get
a push event.

The workflow runs every check on every cut, and it starts the binaries it
packaged: linux directly, arm64 through qemu (`docker/setup-qemu-action`), and
the Windows binaries on `windows-latest`, where they ship. Wine on a Linux runner
was tried first and answered nothing, so every name looked absent; a foreign
binary is checked where it runs, not through an emulator that stays silent.

## When the number is not enough

Two builds of the same tag must be identical in what they can do but need not be
identical byte for byte (the module cache and the toolchain differ). For a
support question, ask for `--version` first: it separates a release build from
`dev`, and `docs/measurements.md` says what each release measured.
