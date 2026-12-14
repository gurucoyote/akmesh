package toolnet

import (
	"os"

	"github.com/gurucoyote/akmesh/internal/certinfo"
	"github.com/gurucoyote/akmesh/internal/certverify"
	"github.com/gurucoyote/akmesh/internal/keycrypt"
	"github.com/gurucoyote/akmesh/internal/mkcert"
	"github.com/gurucoyote/akmesh/internal/sign"
)

// The certificate commands live in their own packages (acmesh-vcl, acmesh-pav,
// acmesh-0kh); these wrappers keep them in the command table.
func runCertinfo(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return certinfo.Run(args, stdin, stdout, stderr)
}

func runMkcert(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return mkcert.Run(args, stdin, stdout, stderr)
}

// runKeycrypt is the fourth key command: it opens, seals and describes a key
// file, with the reader mkcert uses.
func runKeycrypt(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return keycrypt.Run(args, stdin, stdout, stderr)
}

// runSign makes and checks a signature over a file, with the keys the other
// key tools write.
func runSign(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return sign.Run(args, stdin, stdout, stderr)
}

func runVerify(args []string, stdin *os.File, stdout, stderr *os.File) int {
	return certverify.Run(args, stdin, stdout, stderr)
}
