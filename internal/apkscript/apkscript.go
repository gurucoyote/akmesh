// Package apkscript runs the install scripts of an apk package with akmesh's own
// shell interpreter instead of handing them to a host shell.
//
// Two properties matter:
//
//   - No root needed. Every path the script uses is mapped into the target
//     root, so "/etc/foo" from the script becomes "<root>/etc/foo" on disk. The
//     script cannot touch the host by writing absolute paths.
//   - Root only where it is unavoidable. A script that calls an external binary
//     (ldconfig, update-ca-certificates) needs that binary and its view of the
//     filesystem; that still runs through chroot, which needs root. Without
//     root such a call fails with a clear message instead of silently running
//     against the host.
package apkscript

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/gurucoyote/akmesh/internal/apkcore"
	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// Script is one install script as it travels in a package.
type Script struct {
	Kind    string // ".post-install", ".pre-upgrade", ...
	Body    []byte
	Package string
	Version string
	Args    []string // $1 and on; nil means the version
}

// Run executes one script against the target root.
func Run(s Script, root string, stdout, stderr io.Writer) error {
	file, err := syntax.NewParser().Parse(strings.NewReader(string(s.Body)), s.Kind)
	if err != nil {
		return fmt.Errorf("%s: %v", s.Kind, err)
	}
	if root == "" {
		root = "/"
	}
	root = filepath.Clean(root)
	// A script run in the target expects the usual empty layout (busybox's
	// post-install links into /usr/bin, many scripts write /tmp). Create what is
	// missing; a device node only as root.
	PrepareRoot(root)
	args := s.Args
	if args == nil {
		args = []string{s.Version} // apk passes the package version as $1
	}

	// Paths are mapped where they are used - open, stat, access, globbing and the
	// arguments of programs - and nowhere else: the text of the script stays as it
	// is, so "echo /bin/ash >> /etc/shells" writes /bin/ash.
	r, err := interp.New(
		interp.StdIO(strings.NewReader(""), stdout, stderr),
		interp.Dir(root),
		interp.Env(expand.ListEnviron(
			"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			"AKMESH_ROOT="+root,
			"PKG_NAME="+s.Package,
			"PKG_VERSION="+s.Version,
		)),
		interp.OpenHandler(rooted(root)),
		interp.StatHandler(func(ctx context.Context, name string, follow bool) (fs.FileInfo, error) {
			real, err := resolve(root, interp.HandlerCtx(ctx).Dir, name, follow)
			if err != nil {
				return nil, err
			}
			return os.Lstat(real)
		}),
		interp.AccessHandler(func(ctx context.Context, name string, mode interp.AccessMode) error {
			real, err := resolve(root, interp.HandlerCtx(ctx).Dir, name, true)
			if err != nil {
				return err
			}
			return interp.DefaultAccessHandler()(ctx, real, mode)
		}),
		interp.ReadDirHandler2(func(ctx context.Context, name string) ([]fs.DirEntry, error) {
			real, err := resolve(root, interp.HandlerCtx(ctx).Dir, name, true)
			if err != nil {
				return nil, err
			}
			return os.ReadDir(real)
		}),
		// ExecHandlers ist die Nachfolge-API: die alte ExecHandler-Option ist
		// abgekuendigt und ersetzt den Handler, statt ihn zu umschliessen.
		interp.ExecHandlers(func(next interp.ExecHandlerFunc) interp.ExecHandlerFunc {
			return chrootExec(root, stderr)
		}),
		interp.Params(append([]string{"--"}, args...)...),
	)
	if err != nil {
		return err
	}
	if err := r.Run(context.Background(), file); err != nil {
		return fmt.Errorf("%s: %v", s.Kind, err)
	}
	return nil
}

// rooted maps a path from the script into the target root and refuses anything
// that would climb out of it.
func rooted(root string) interp.OpenHandlerFunc {
	return func(ctx context.Context, path string, flag int, perm os.FileMode) (io.ReadWriteCloser, error) {
		// A target tree rarely has device nodes yet (they need root and mknod),
		// but package scripts redirect to /dev/null all the time. Those names
		// point at the host's device instead of failing.
		if root != "/" && strings.HasPrefix(path, root+"/") {
			path = strings.TrimPrefix(path, root)
		}
		switch path {
		case "/dev/null":
			return os.OpenFile(os.DevNull, flag, perm)
		case "/dev/zero":
			return os.OpenFile("/dev/zero", flag, perm)
		}
		real, err := resolve(root, interp.HandlerCtx(ctx).Dir, path, true)
		if err != nil {
			return nil, err
		}
		return os.OpenFile(real, flag, perm)
	}
}

// PrepareRoot creates the standard directory skeleton a chroot needs.
func PrepareRoot(root string) {
	if root == "" || root == "/" {
		return
	}
	for _, d := range []string{"bin", "sbin", "usr/bin", "usr/sbin", "usr/lib", "etc", "var/tmp", "tmp"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.Chmod(filepath.Join(root, "tmp"), 0o1777)
	os.MkdirAll(filepath.Join(root, "dev"), 0o755)
	null := filepath.Join(root, "dev/null")
	if _, err := os.Stat(null); err != nil && os.Geteuid() == 0 {
		if f, err := os.OpenFile(null, os.O_CREATE, 0o666); err == nil {
			f.Close()
		}
		if err := mknodNull(null); err != nil {
			os.Remove(null)
		}
	}
}

// OwnTool runs a command from akmesh's own table for a package script, in the
// host directory dir and with the paths in args already mapped. It is set by the
// command table (package tools), because apkscript cannot import it: tools imports
// the apk command, which imports this package. nil means "not available".
//
// A script's mkdir/cp/ln/rm are programs, not builtins of any shell. On Linux a
// chroot runs the target's own copy; without root or on Windows there is none, and
// this is the way out (acmesh-3vco).
var OwnTool func(name string, args []string, dir string, stdin io.Reader, stdout, stderr io.Writer) (int, bool)

// inTarget is a script path as the target tree names it: absolute, with slashes.
// A path that carries the root already (the shell starts there, and our own find
// prints such paths) loses it.
func inTarget(root, cwd, name string) string {
	if root != "/" {
		// Clean first: on Windows such a path may mix "/" and "\" (24.11.2026).
		if rest, ok := strings.CutPrefix(filepath.Clean(name), root); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
			return path.Clean("/" + filepath.ToSlash(rest))
		}
	}
	name = filepath.ToSlash(name)
	if !strings.HasPrefix(name, "/") {
		name = inTarget(root, "/", cwd) + "/" + name
	}
	return path.Clean("/" + name)
}

// resolve turns a script path into a host path, as a chroot into root would see
// it: absolute paths and links count from the root, and ".." ends there. follow
// also resolves a link that is the last element.
func resolve(root, cwd, name string, follow bool) (string, error) {
	target := inTarget(root, cwd, name)
	if !follow {
		return apkcore.InRoot(root, target)
	}
	inside, err := apkcore.InRoot(root, target+"/x")
	return filepath.Dir(inside), err
}

// patternTools take a program or a pattern, which may look like a path
// ("/^x/d"); textTools never open what they are given.
var (
	patternTools = map[string]bool{"sed": true, "awk": true, "grep": true, "rg": true, "jq": true, "tr": true, "cut": true}
	textTools    = map[string]bool{"echo": true, "basename": true, "dirname": true, "seq": true, "true": true, "false": true, "hostname": true}
)

// mapArgs maps the paths among the arguments of one of our own tools.
func mapArgs(root, cwd, tool string, args []string) ([]string, error) {
	out := slices.Clone(args)
	if textTools[tool] {
		return out, nil
	}
	for i, arg := range args {
		opt := ""
		if strings.HasPrefix(arg, "--") {
			if name, val, ok := strings.Cut(arg, "="); ok {
				opt, arg = name+"=", val
			}
		}
		// "ln -s /usr/lib/x /usr/bin/x": what the link says is text.
		if tool == "ln" && i < len(args)-1 && slices.ContainsFunc(args, func(a string) bool {
			return a == "--symbolic" || strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "s")
		}) {
			continue
		}
		if arg == "" || strings.HasPrefix(arg, "-") || !strings.HasPrefix(arg, "/") && !strings.Contains(arg, "/") && arg != ".." {
			continue
		}
		real, err := resolve(root, cwd, arg, false)
		if err != nil {
			return nil, err
		}
		if patternTools[tool] {
			if _, err := os.Lstat(real); err != nil {
				continue
			}
		}
		if strings.HasSuffix(arg, "/") {
			real += string(filepath.Separator)
		}
		out[i] = opt + real
	}
	return out, nil
}

// chrootExec runs external commands inside the target root. That needs root; as
// a normal user the call is refused with a message that names the command, so a
// script fails loudly instead of touching the host.
func chrootExec(root string, stderr io.Writer) interp.ExecHandlerFunc {
	return func(ctx context.Context, args []string) error {
		hc := interp.HandlerCtx(ctx)
		if root == "" || root == "/" {
			cmd := exec.Command(args[0], args[1:]...)
			cmd.Dir, cmd.Env = hc.Dir, exported(hc.Env)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = hc.Stdin, hc.Stdout, hc.Stderr
			if err := cmd.Run(); err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					return error(interp.ExitStatus(uint8(ee.ExitCode())))
				}
				return err
			}
			return nil
		}
		bin := args[0]
		if strings.Contains(bin, "/") {
			bin = inTarget(root, hc.Dir, bin)
		}
		if !strings.HasPrefix(bin, "/") {
			// PATH lookup inside the target, as a shell in that tree would do.
			found := ""
			for _, dir := range []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
				real, err := resolve(root, "/", dir+"/"+bin, true)
				if err != nil {
					continue
				}
				if st, err := os.Stat(real); err == nil && !st.IsDir() {
					found = dir + "/" + bin
					break
				}
			}
			bin = found
		}
		// The target has no such program (or we cannot start it here): our own
		// command table takes over, with the paths already mapped into the tree.
		if bin == "" || runtime.GOOS == "windows" {
			if OwnTool != nil {
				own, err := mapArgs(root, hc.Dir, args[0], args[1:])
				if err != nil {
					return err
				}
				dir, err := resolve(root, "/", hc.Dir, true)
				if err != nil {
					return err
				}
				if code, ok := OwnTool(args[0], own, dir, hc.Stdin, hc.Stdout, hc.Stderr); ok {
					if code != 0 {
						return error(interp.ExitStatus(uint8(code)))
					}
					return nil
				}
			}
			if runtime.GOOS == "windows" {
				fmt.Fprintf(stderr, "apkscript: %s: running the target's own programs is not supported on Windows (there is no chroot); use --no-scripts to install the files only\n", args[0])
			} else {
				fmt.Fprintf(stderr, "apkscript: %s is not in the target root's PATH, so the script cannot run it; use --no-scripts to install the files only\n", args[0])
			}
			return error(interp.ExitStatus(uint8(127)))
		}
		if os.Geteuid() != 0 {
			fmt.Fprintf(stderr, "apkscript: %s is not a shell builtin, running it needs root (chroot into %s); use --no-scripts to install the files only\n", args[0], root)
			return error(interp.ExitStatus(uint8(127)))
		}
		full, err := resolve(root, "/", bin, true)
		if err != nil {
			fmt.Fprintf(stderr, "apkscript: %v\n", err)
			return error(interp.ExitStatus(uint8(127)))
		}
		if _, err := os.Stat(full); err != nil {
			fmt.Fprintf(stderr, "apkscript: %s is not part of the target root, so the script cannot run it; use --no-scripts to install the files only\n", args[0])
			return error(interp.ExitStatus(uint8(127)))
		}
		cmd := exec.Command(bin, args[1:]...)
		setChroot(cmd, root)
		cmd.Dir, cmd.Env = inTarget(root, "/", hc.Dir), exported(hc.Env)
		cmd.Stdin = hc.Stdin
		cmd.Stdout = hc.Stdout
		cmd.Stderr = hc.Stderr
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return error(interp.ExitStatus(uint8(ee.ExitCode())))
			}
			return err
		}
		return nil
	}
}

// exported lists the variables a program gets to see.
func exported(env expand.Environ) []string {
	var out []string
	for name, v := range env.Each {
		if v.Exported && v.Kind == expand.String {
			out = append(out, name+"="+v.Str)
		}
	}
	return out
}
