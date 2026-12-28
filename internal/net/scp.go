//go:build !nonet

package net

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// runScp copies files over the same connection rules as ssh. It speaks the scp
// protocol, so the remote side only needs the scp that comes with OpenSSH.
func runScp(args []string, stdin *os.File, stdout, stderr *os.File) int {
	opts := sshOptions{Port: "22", ConfigFile: defaultSSHConfigPath(), BatchMode: true}
	recursive := false
	preserve := false
	quiet := false
	var paths []string
	overrides := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func(what string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "scp: %s needs a value\n", what)
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "--help" || a == "-h":
			printScpHelp(stdout)
			return 0
		case a == "-p":
			// As in OpenSSH scp: -p preserves times, -P sets the port.
			preserve = true
		case a == "-P":
			v, ok := next("-P")
			if !ok {
				return 1
			}
			opts.Port = v
		case a == "-i":
			v, ok := next("-i")
			if !ok {
				return 1
			}
			opts.Keys = append(opts.Keys, v)
		case a == "-F":
			v, ok := next("-F")
			if !ok {
				return 1
			}
			opts.ConfigFile = v
		case a == "-o":
			v, ok := next("-o")
			if !ok {
				return 1
			}
			name, value, ok := strings.Cut(v, "=")
			if !ok {
				fmt.Fprintf(stderr, "scp: -o needs Key=Value, got %q\n", v)
				return 1
			}
			overrides[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
		case a == "-r":
			recursive = true
		case a == "-rp" || a == "-pr":
			recursive = true
			preserve = true
		case a == "-q":
			quiet = true
		case a == "-v":
			opts.Verbose = true
		case a == "-C":
			// The channel compression of OpenSSH is not implemented in
			// x/crypto/ssh, and the scp protocol itself has none.
			fmt.Fprintln(stderr, "scp: -C (compression) is not supported, the ssh library cannot negotiate it")
			return 1
		case a == "-l":
			fmt.Fprintln(stderr, "scp: -l (bandwidth limit) is not supported")
			return 1
		case strings.HasPrefix(a, "-") && len(a) > 1:
			fmt.Fprintf(stderr, "scp: unsupported option %q\n", a)
			return 1
		default:
			paths = append(paths, a)
		}
	}
	_ = quiet
	if len(paths) < 2 {
		fmt.Fprintln(stderr, "usage: scp [options] SOURCE... DEST")
		return 1
	}
	dst := paths[len(paths)-1]
	srcs := paths[:len(paths)-1]

	dstHost, dstPath := splitRemote(dst)
	if dstHost == "" {
		// Local destination: every source must be remote.
		if info, err := os.Stat(dstPath); len(srcs) > 1 && (err != nil || !info.IsDir()) {
			fmt.Fprintf(stderr, "scp: %s: not a directory\n", dstPath)
			return 1
		}
		for _, src := range srcs {
			host, remotePath := splitRemote(src)
			if host == "" {
				fmt.Fprintf(stderr, "scp: %s: local to local copy makes no sense here\n", src)
				return 1
			}
			// A copy: port and keys of one host are not for the next.
			hostOpts := opts
			if err := applyHostOptions(&hostOpts, host, overrides); err != nil {
				fmt.Fprintf(stderr, "scp: %v\n", err)
				return 1
			}
			if code := downloadOne(hostOpts, remotePath, dstPath, recursive, preserve, stderr); code != 0 {
				return code
			}
		}
		return 0
	}
	for _, src := range srcs {
		if host, _ := splitRemote(src); host != "" {
			fmt.Fprintln(stderr, "scp: remote to remote is not supported, copy through this machine")
			return 1
		}
	}
	if err := applyHostOptions(&opts, dstHost, overrides); err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	if opts.Verbose {
		fmt.Fprintf(stderr, "scp: %s@%s:%s\n", opts.User, opts.Host, opts.Port)
	}
	client, err := buildSSHClient(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	defer client.Close()
	for _, src := range srcs {
		if code := uploadOne(client, src, dstPath, recursive, preserve, len(srcs) > 1, stderr); code != 0 {
			return code
		}
	}
	return 0
}

// applyHostOptions resolves config and -o for one destination host.
func applyHostOptions(opts *sshOptions, remote string, overrides map[string]string) error {
	if opts.Port == "" {
		opts.Port = "22"
	}
	// Each host resolves its own user: a user@ from the previous host must not
	// carry over, and the config of this host decides when the destination names
	// none (acmesh-lyd0.5).
	opts.User = ""
	opts.userSet = false
	if err := applyDestination(opts, remote); err != nil {
		return err
	}
	if err := applyConfig(opts); err != nil {
		return err
	}
	applyOverrides(opts, overrides, os.Stderr)
	applyDefaultUser(opts)
	return nil
}

// splitRemote separates "user@host:path" from a local path. A colon inside the
// first component means remote, as in scp; a path such as ./a:b is local. The
// user stays attached, so the same parsing as ssh decides it.
func splitRemote(arg string) (remote, p string) {
	if idx := strings.Index(arg, ":"); idx > 0 {
		head := arg[:idx]
		if !strings.Contains(head, "/") && !strings.Contains(head, string(os.PathSeparator)) {
			return head, arg[idx+1:]
		}
	}
	return "", arg
}

// uploadOne sends a file, or a tree with -r, to the remote directory.
func uploadOne(client *ssh.Client, src, dstDir string, recursive, preserve, several bool, stderr *os.File) int {
	info, err := os.Stat(src)
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	if info.IsDir() && !recursive {
		fmt.Fprintf(stderr, "scp: %s is a directory, use -r\n", src)
		return 1
	}
	session, err := client.NewSession()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	defer session.Close()
	writer, err := session.StdinPipe()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	reader, err := session.StdoutPipe()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	session.Stderr = stderr
	remote := "scp -t "
	if recursive {
		// The sink refuses directories unless it was told they may come.
		remote = "scp -t -r "
	}
	if preserve {
		remote += "-p "
	}
	if several {
		// The target must be a directory, or each file replaces the one before.
		remote += "-d "
	}
	if err := session.Start(remote + remoteArg(dstDir)); err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	ack := newScpAck(reader)
	if err := ack.read(); err != nil {
		fmt.Fprintf(stderr, "scp: remote refused: %v\n", err)
		return 1
	}
	skipped, err := sendTree(writer, ack, src, preserve, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	writer.Close()
	if err := session.Wait(); err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	if skipped {
		return 1
	}
	return 0
}

// sendTree writes the C and D records for one path and its children. What cannot
// be sent is named on stderr and skipped, as in scp; an error ends the transfer.
func sendTree(w io.Writer, ack *scpAck, src string, preserve bool, stderr *os.File) (skipped bool, err error) {
	skip := func(why any) (bool, error) {
		fmt.Fprintf(stderr, "scp: %v\n", why)
		return true, nil
	}
	if strings.Contains(filepath.Base(src), "\n") {
		return skip(fmt.Sprintf("%q: the protocol has no way to send a line break in a name", src))
	}
	// Stat, not the directory entry: a link is sent as the file it points to, and
	// its own size would cut the content.
	info, err := os.Stat(src)
	if err != nil {
		return skip(err)
	}
	var f *os.File
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return skip(src + ": not a regular file")
		}
		if f, err = os.Open(src); err != nil {
			return skip(err)
		}
		defer f.Close()
	}
	if preserve {
		// A T record announces the times of the entry that follows.
		atime := info.ModTime()
		if st, ok := statTimes(info); ok {
			atime = st.atime
		}
		if _, err := fmt.Fprintf(w, "T%d 0 %d 0\n", info.ModTime().Unix(), atime.Unix()); err != nil {
			return false, err
		}
		if err := ack.read(); err != nil {
			return false, err
		}
	}
	if info.IsDir() {
		entries, err := os.ReadDir(src)
		if err != nil {
			skipped, _ = skip(err)
		}
		if _, err := fmt.Fprintf(w, "D%04o 0 %s\n", info.Mode().Perm(), filepath.Base(src)); err != nil {
			return false, err
		}
		if err := ack.read(); err != nil {
			return false, err
		}
		for _, entry := range entries {
			missed, err := sendTree(w, ack, filepath.Join(src, entry.Name()), preserve, stderr)
			if err != nil {
				return false, err
			}
			skipped = skipped || missed
		}
		if _, err := io.WriteString(w, "E\n"); err != nil {
			return false, err
		}
		return skipped, ack.read()
	}
	if _, err := fmt.Fprintf(w, "C%04o %d %s\n", info.Mode().Perm(), info.Size(), filepath.Base(src)); err != nil {
		return false, err
	}
	if err := ack.read(); err != nil {
		return false, err
	}
	written, err := io.Copy(w, io.LimitReader(f, info.Size()))
	if err != nil {
		return false, err
	}
	if written != info.Size() {
		return false, fmt.Errorf("%s: read %d of %d bytes", src, written, info.Size())
	}
	if _, err := w.Write([]byte{0}); err != nil {
		return false, err
	}
	return false, ack.read()
}

// downloadOne fetches a file or tree from the remote side.
func downloadOne(opts sshOptions, remotePath, localPath string, recursive, preserve bool, stderr *os.File) int {
	if opts.Verbose {
		fmt.Fprintf(stderr, "scp: %s@%s:%s\n", opts.User, opts.Host, opts.Port)
	}
	client, err := buildSSHClient(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	defer session.Close()
	stdinPipe, err := session.StdinPipe()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	session.Stderr = stderr
	sourceCmd := "scp -f "
	if preserve {
		// The source announces times only when it was asked to preserve them.
		sourceCmd = "scp -f -p "
	}
	if recursive {
		sourceCmd += "-r "
	}
	if err := session.Start(sourceCmd + remoteArg(remotePath)); err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	complete, err := receiveTree(bufio.NewReader(stdoutPipe), newScpAckFromWriter(stdinPipe), remotePath, localPath, recursive, preserve, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	if err := session.Wait(); err != nil {
		fmt.Fprintf(stderr, "scp: %v\n", err)
		return 1
	}
	if !complete {
		return 1
	}
	return 0
}

// scpDir is a directory whose entries are arriving. Mode and times are set when
// it is complete: earlier, a read-only mode would lock us out and every new entry
// would change the time again.
type scpDir struct {
	path  string
	mode  os.FileMode
	chmod bool
	times *scpTimes
}

// receiveTree is the sink of the scp protocol. The names come from the server,
// which must not be able to choose what gets written: only the entry that was
// asked for, and below it only plain names (CVE-2018-20685, CVE-2019-6111).
// complete is false when the server reported a file it could not send.
func receiveTree(reader *bufio.Reader, ack *scpAckFromWriter, remotePath, localPath string, recursive, preserve bool, stderr *os.File) (complete bool, err error) {
	complete = true
	// The remote source waits for one acknowledgement before it sends anything.
	if err := ack.send(); err != nil {
		return false, err
	}
	if localPath == "" {
		localPath = "."
	}
	info, err := os.Stat(localPath)
	intoDir := err == nil && info.IsDir()
	var dirs []scpDir
	var pending *scpTimes
	warn := func() {
		message, _ := reader.ReadString('\n')
		fmt.Fprintf(stderr, "scp: remote: %s\n", strings.TrimSpace(message))
		complete = false
	}
	for {
		code, err := reader.ReadByte()
		if err == io.EOF {
			if len(dirs) > 0 {
				return false, fmt.Errorf("the connection ended inside %s", dirs[len(dirs)-1].path)
			}
			return complete, nil
		}
		if err != nil {
			return false, err
		}
		switch code {
		case 0, '\n', '\r':
			// A stray newline shows up after the last record of a recursive
			// transfer; it carries nothing.
			continue
		case 1:
			// One file failed; the others still follow.
			warn()
			continue
		case 2:
			warn()
			return false, nil
		case 'T', 'D', 'E', 'C':
		default:
			return false, fmt.Errorf("unexpected protocol byte %q", code)
		}
		header, err := reader.ReadString('\n')
		if err != nil {
			return false, err
		}
		if code == 'T' {
			pending = parseScpTimes(header)
			if err := ack.send(); err != nil {
				return false, err
			}
			continue
		}
		if code == 'E' {
			if len(dirs) == 0 {
				return false, fmt.Errorf("unexpected end of directory")
			}
			done := dirs[len(dirs)-1]
			dirs = dirs[:len(dirs)-1]
			if done.chmod {
				if err := os.Chmod(done.path, done.mode); err != nil {
					return false, err
				}
			}
			if done.times != nil {
				applyScpTimes(done.path, done.times)
			}
			if err := ack.send(); err != nil {
				return false, err
			}
			continue
		}

		// "MODE SIZE NAME", and the name may contain blanks.
		fields := strings.SplitN(strings.TrimSuffix(header, "\n"), " ", 3)
		if len(fields) != 3 {
			return false, fmt.Errorf("bad header %q", header)
		}
		rawMode, err := strconv.ParseUint(fields[0], 8, 32)
		if err != nil {
			return false, fmt.Errorf("bad mode %q", fields[0])
		}
		size, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || size < 0 {
			return false, fmt.Errorf("bad size %q", fields[1])
		}
		mode, name := os.FileMode(rawMode)&0o777, fields[2]
		if code == 'D' && !recursive {
			return false, fmt.Errorf("the server sent the directory %q without -r", name)
		}
		if !acceptScpName(name, remotePath, len(dirs) == 0) {
			return false, fmt.Errorf("the server sent the unexpected name %q", name)
		}
		local := localPath
		if len(dirs) > 0 {
			local = filepath.Join(dirs[len(dirs)-1].path, name)
		} else if intoDir {
			local = filepath.Join(localPath, name)
		}
		times := pending
		pending = nil

		if code == 'D' {
			// Writable while we fill it; the announced mode follows at the end.
			err := os.Mkdir(local, mode|0o700)
			created := err == nil
			if info, serr := os.Stat(local); err != nil && (serr != nil || !info.IsDir()) {
				return false, err
			}
			chmod := preserve
			if created && mode&0o700 != 0o700 {
				chmod = true
			}
			dirs = append(dirs, scpDir{local, mode, chmod, times})
			if err := ack.send(); err != nil {
				return false, err
			}
			continue
		}

		f, err := os.OpenFile(local, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return false, err
		}
		if err := ack.send(); err != nil {
			f.Close()
			return false, err
		}
		_, err = io.CopyN(f, reader, size)
		if err == nil && preserve {
			// The mode of OpenFile is cut by the umask and ignored for a file
			// that already exists.
			err = f.Chmod(mode)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return false, fmt.Errorf("%s: %w", local, err)
		}
		if times != nil {
			applyScpTimes(local, times)
		}
		status, err := reader.ReadByte()
		if err != nil {
			return false, err
		}
		if status != 0 {
			warn()
		}
		if err := ack.send(); err != nil {
			return false, err
		}
	}
}

// acceptScpName decides whether the server may use this name. At the top it has
// to be the one asked for; the path goes out quoted, so the far shell cannot
// have turned it into anything else.
func acceptScpName(name, remotePath string, top bool) bool {
	if name == "" || name == ".." || strings.ContainsAny(name, "/\x00") || !filepath.IsLocal(name) {
		return false
	}
	if filepath.Separator == '\\' && strings.Contains(name, `\`) {
		return false
	}
	if !top {
		return name != "."
	}
	return name == path.Base(remotePath) || name == path.Base(strings.ReplaceAll(remotePath, `\`, "/"))
}

// remoteArg quotes a path for the remote scp. An empty one is the home directory,
// and a leading dash must not become an option.
func remoteArg(name string) string {
	switch {
	case name == "":
		return "."
	case strings.HasPrefix(name, "-"):
		return "-- " + shellQuote(name)
	}
	return shellQuote(name)
}

// scpAck reads the one byte acknowledgements of the scp protocol.
type scpAck struct {
	reader *bufio.Reader
}

func newScpAck(r io.Reader) *scpAck { return &scpAck{reader: bufio.NewReader(r)} }

func (a *scpAck) read() error {
	code, err := a.reader.ReadByte()
	if err != nil {
		return err
	}
	if code == 0 {
		return nil
	}
	message, _ := a.reader.ReadString('\n')
	return fmt.Errorf("%s", strings.TrimSpace(message))
}

// scpAckFromWriter sends the acknowledgements for the download side.
type scpAckFromWriter struct {
	writer io.Writer
}

func newScpAckFromWriter(w io.Writer) *scpAckFromWriter { return &scpAckFromWriter{writer: w} }

func (a *scpAckFromWriter) send() error {
	_, err := a.writer.Write([]byte{0})
	return err
}

// shellQuote wraps a path for the remote shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func printScpHelp(stdout *os.File) {
	fmt.Fprint(stdout, `usage: scp [options] SOURCE... DEST

  -P PORT         port, as in OpenSSH scp
  -i KEY          private key
  -o Key=Value    same keys as ssh
  -F FILE         config file
  -p              preserve times and permissions
  -r              recursive
  -q              quiet
  -v              verbose

A path with a colon before the first slash is remote: host:file, user@host:file.
`)
}
