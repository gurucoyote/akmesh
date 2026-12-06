#!/bin/sh
# go vet and go test for akmesh's own sources, run against the patched modules
# the build actually uses.
#
# Why not a plain "go vet ./..." on a fresh checkout: two dependencies carry a
# local patch (github.com/rwtodd/Go.Sed with NewQuietExtended, mvdan.cc/sh/v3
# with interp.JobControl). The published modules do not have those functions;
# the patched copies exist only in the vendor tree makebb generates. A bare
# checkout therefore cannot type-check internal/sedawk or internal/sh, and the
# CI failure that led here was exactly that (undefined: sed.NewQuietExtended).
#
# So this runs after a build and stages the patched sources as replacement
# modules: the code from the generated vendor tree, the go.mod from the module
# cache, wired in with -modfile. The main module's go.sum still applies, and
# the check never needs its own release to be published.
#
#	./scripts/build-bb.sh linux core   # once, to have .build/gen
#	./scripts/check-source.sh
set -u

cd "$(dirname "$0")/.." || exit 2

gen=.build/gen
work=.build/check

if [ ! -d "$gen/vendor" ]; then
	echo "no makebb tree in $gen; run ./scripts/build-bb.sh first" >&2
	exit 2
fi

rm -rf "$work"
mkdir -p "$work"

stage() {
	mod=$1
	vend=$2
	name=$3
	dst=$work/$name

	if [ ! -d "$gen/vendor/$vend" ]; then
		echo "missing $gen/vendor/$vend" >&2
		return 1
	fi
	cp -a "$gen/vendor/$vend" "$dst" || return 1
	chmod -R u+w "$dst"

	# The module metadata comes from the module cache: the vendor copy has no
	# go.mod of its own, and a replacement directory without one is refused.
	godir=$(go list -m -f '{{.Dir}}' "$mod" 2>/dev/null)
	if [ -z "$godir" ] || [ ! -f "$godir/go.mod" ]; then
		go mod download "$mod" >/dev/null 2>&1
		godir=$(go list -m -f '{{.Dir}}' "$mod" 2>/dev/null)
	fi
	if [ -z "$godir" ] || [ ! -f "$godir/go.mod" ]; then
		echo "no go.mod for $mod from the module cache" >&2
		return 1
	fi
	cp "$godir/go.mod" "$dst/go.mod"
}

stage github.com/rwtodd/Go.Sed github.com/rwtodd/Go.Sed gosed || exit 1
stage mvdan.cc/sh/v3 mvdan.cc/sh/v3 sh || exit 1

cp go.mod go.check.mod || exit 1
cp go.sum go.check.sum || exit 1
{
	printf '\nreplace github.com/rwtodd/Go.Sed => ./%s/gosed\n' "$work"
	printf 'replace mvdan.cc/sh/v3 => ./%s/sh\n' "$work"
} >>go.check.mod

status=0
go vet -modfile=go.check.mod ./... || status=1
go test -modfile=go.check.mod ./... || status=1

rm -f go.check.mod go.check.sum
exit $status
