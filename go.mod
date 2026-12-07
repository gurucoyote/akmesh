module github.com/gurucoyote/akmesh

go 1.27.4

require (
	git.site.quack-lab.dev/dave/gripgrep v0.17.3
	github.com/benhoyt/goawk v1.31.0
	github.com/bluekeyes/go-gitdiff v0.9.0
	github.com/creack/pty v1.1.24
	github.com/go-opentype/fonts v0.14.0
	github.com/go-regexp/pcre2 v0.1.0
	github.com/gurucoyote/kuhl v0.0.0
	github.com/gurucoyote/narwal v0.0.0
	github.com/itchyny/gojq v0.12.20
	github.com/phpdave11/gofpdf v1.4.3
	github.com/refraction-networking/utls v1.8.2
	github.com/robfig/cron/v3 v3.0.1
	github.com/rwtodd/Go.Sed v0.0.0-20250326002959-ba712dc84b62
	github.com/stephenafamo/goldmark-pdf v0.4.2
	github.com/yuin/goldmark v1.8.7
	golang.org/x/crypto v0.59.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	modernc.org/libc v1.80.1
	modernc.org/sqlite v1.64.0
	mvdan.cc/sh/v3 v3.15.0
)

require (
	github.com/alecthomas/chroma/v2 v2.19.0 // indirect
	github.com/andybalholm/brotli v1.2.7 // indirect
	github.com/dlclark/regexp2 v1.11.5 // indirect
	github.com/dlclark/regexp2/v2 v2.11.0 // indirect
	github.com/dop251/base64dec v0.0.0-20231022112746-c6c9f9a96217 // indirect
	github.com/dop251/goja v0.0.0-20261203221755-2444fb574d84 // indirect
	github.com/dop251/goja_nodejs v0.0.0-20261204204235-85041cb04762 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/evanw/esbuild v0.28.2 // indirect
	github.com/go-sourcemap/sourcemap v2.1.4+incompatible // indirect
	github.com/go-swiss/fonts v0.0.0-20230807175105-90067c2f5042 // indirect
	github.com/google/pprof v0.0.0-20261202234627-4b15199a2382 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/grafana/regexp v0.0.0-20250905101755-5eb4f3acbf71 // indirect
	github.com/itchyny/timefmt-go v0.1.9 // indirect
	github.com/jellydator/ttlcache/v3 v3.4.0 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/petar-dambovaliev/aho-corasick v0.0.0-20250424160509-463d218d4745 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/vishvananda/netlink v1.3.0 // indirect
	github.com/vishvananda/netns v0.0.4 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

// The script runtime is a repository of its own (with its own binary and its
// own tests). Locally replaced because nothing here has a remote yet: a
// published path would need one. scripts/build-bb.sh puts the same directory
// into the build's go.work, which is what makebb needs.
replace github.com/gurucoyote/kuhl => ../kuhl

// The container command is a repository of its own as well (own tests, own
// history). Only the Windows forwarding stays here, in cmd/narwal, because it
// names akmesh artefacts. Same rule as with kuhl: no remote yet, local replace,
// and scripts/build-bb.sh puts the same directory into the build's go.work.
replace github.com/gurucoyote/narwal => ../narwal
