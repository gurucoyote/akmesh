// Package netcmd is the command table of akmesh-net: the commands that talk to
// a network, from curl to the certificate checks.
//
// Why its own binary: TLS (utls, x/crypto), brotli and the compression
// libraries are the most expensive block after the document writers, and a
// harness that only reads files should not pay for them (docs/design/split.md).
package netcmd

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/certinfo"
	"github.com/gurucoyote/akmesh/internal/certverify"
	"github.com/gurucoyote/akmesh/internal/cmdrun"
	"github.com/gurucoyote/akmesh/internal/httpd"
	"github.com/gurucoyote/akmesh/internal/keycrypt"
	"github.com/gurucoyote/akmesh/internal/mkcert"
	"github.com/gurucoyote/akmesh/internal/multicall"
	"github.com/gurucoyote/akmesh/internal/net"
	"github.com/gurucoyote/akmesh/internal/sign"
	"github.com/gurucoyote/akmesh/internal/usage"
)

// viaNet adapts the one Run that serves curl, wget, ssh and scp.
func viaNet(name string) cmdrun.Func {
	return func(args []string, stdin, stdout, stderr *os.File) int {
		return net.Run(name, args, stdin, stdout, stderr)
	}
}

var Prog = multicall.Prog{
	Name: "akmesh-net",
	Commands: map[string]cmdrun.Func{
		"curl": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("curl", args, stdin, stdout, stderr, viaNet("curl"))
		},
		"wget": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("wget", args, stdin, stdout, stderr, viaNet("wget"))
		},
		"ssh": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("ssh", args, stdin, stdout, stderr, viaNet("ssh"))
		},
		"scp": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("scp", args, stdin, stdout, stderr, viaNet("scp"))
		},
		"httpd": httpd.Run,
		"keycrypt": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("keycrypt", args, stdin, stdout, stderr, keycrypt.Run)
		},
		"sign": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("sign", args, stdin, stdout, stderr, sign.Run)
		},
		"mkcert": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("mkcert", args, stdin, stdout, stderr, mkcert.Run)
		},
		"verify": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("verify", args, stdin, stdout, stderr, certverify.Run)
		},
		"certinfo": func(args []string, stdin, stdout, stderr *os.File) int {
			return usage.Run("certinfo", args, stdin, stdout, stderr, certinfo.Run)
		},
	},
	Others: []string{"akmesh", "akmesh-docs", "akmesh-write", "akmesh-shell"},
}

// Main is the entry point of the binary, called from cmd/akmesh-net.
func Main() int { return Prog.Main() }

// Run is the dispatch without the policy, so a test sees what a caller sees.
func Run(argv []string, stdin, stdout, stderr *os.File) int {
	return Prog.Run(argv, stdin, stdout, stderr)
}

// Names lists this binary's commands.
func Names() []string { return Prog.Names() }
