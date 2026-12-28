package sh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/term"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// The startup files. They are variables so tests can point them at a temporary
// directory instead of changing /etc/profile on the machine that runs them.
var (
	etcProfile = "/etc/profile"
	homeEnv    = os.Getenv
)

// invocation is what the arguments asked for, before anything runs.
type invocation struct {
	command     string
	scriptFile  string
	positional  []string
	interactive bool
	login       bool
	errexit     bool
	xtrace      bool
	setOpts     []string // passed on as they are: -u, -f, -a, -n, +e, -o NAME
	readStdin   bool     // -s: the script is stdin, the operands are parameters
	showHelp    bool
}

// Run runs the shell that the policy applies to. It is mvdan's shell, so the
// language is POSIX-ish bash, but every file it opens, every program it starts
// and every child those programs start lives inside the policy the process
// applied before this function ran.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return RunAs(os.Args[0], args, stdin, stdout, stderr)
}

// RunAs is Run with an explicit argv[0]. A name that starts with a dash ("-sh")
// is the classic way of asking for a login shell, and the tests need it.
func RunAs(argv0 string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	inv, ok := parseArgs(args, stdout, stderr)
	if !ok {
		return 2
	}
	if inv.showHelp {
		usage(stdout)
		return 0
	}
	if inv.command == "" && inv.scriptFile == "" && !inv.interactive && isTerminal(stdin) {
		inv.interactive = true
	}
	if inv.readStdin {
		if inv.scriptFile != "" {
			inv.positional = append([]string{inv.scriptFile}, inv.positional...)
		}
		inv.scriptFile = ""
	}
	base := filepath.Base(argv0)
	// A leading dash in argv[0] means a login shell, as in ash. A dispatcher that
	// strips the dash for name lookup passes it on through the environment.
	login := inv.login || strings.HasPrefix(base, "-") || os.Getenv("AKMESH_SH_LOGIN") == "1"
	bash := base == "bash" || base == "-bash"

	out := &switchWriter{w: stdout}
	// The shell gets the session's input itself, not a wrapper: interp wraps any
	// non-file reader in a pipe fed by io.Copy, and that copier reads ahead and
	// steals the lines the session was supposed to type (acmesh-51b). A *os.File
	// is used as it is, so the builtin `read` reads from the same place the
	// line loop does.
	shellIn := io.Reader(strings.NewReader(""))
	if _, isFile := stdin.(*os.File); isFile {
		// Only a file can be shared: anything else is wrapped in a pipe fed by
		// a copier that reads ahead.
		shellIn = stdin
	}
	if inv.command == "" && inv.scriptFile == "" && !inv.interactive {
		// The script is stdin and is read below, so the shell must not read it.
		shellIn = strings.NewReader("")
	}
	env := fillUserEnv(os.Environ())
	// $0 is the name the shell was called with; ash marks a login shell by a
	// leading dash. mvdan/sh takes $0 from the environment variable "0", which
	// the dispatcher never sets, so it read "gosh" (acmesh-51b).
	shellName := base
	if login && !strings.HasPrefix(shellName, "-") {
		shellName = "-" + shellName
	}
	switch {
	case inv.command != "" && len(inv.positional) > 0:
		// sh -c CMD NAME ARG...: the first operand is $0, not $1. The common
		// `xargs sh -c '... "$@"' _` lost its first argument otherwise.
		shellName = inv.positional[0]
		inv.positional = inv.positional[1:]
	case inv.scriptFile != "" && inv.scriptFile != "-":
		shellName = inv.scriptFile
	}
	env = append(env, "0="+shellName)
	if inv.interactive {
		// The parent process may export its own PS1; a shell must not inherit
		// it. Nothing is put in its place: promptString falls back to
		// defaultPrompt on every prompt, so the directory in it stays current
		// (measured 25.11.2026: with PS1 set once at startup, "cd /tmp" left
		// the prompt showing the old directory forever).
		env = withoutVar(env, "PS1")
	}
	// The tracer writes "+ " where ash writes PS4; the wrapper rewrites that
	// while xtrace is on (acmesh-89s9).
	var curRunner *interp.Runner
	traceErr := newPS4Writer(stderr, func() *interp.Runner { return curRunner })
	opts := []interp.RunnerOption{
		interp.StdIO(shellIn, out, traceErr),
		interp.Dir(workingDir()),
		interp.Env(expand.ListEnviron(env...)),
	}
	shellOpts := make([]string, 0, 2+len(inv.positional))
	if inv.errexit {
		shellOpts = append(shellOpts, "-e")
	}
	if inv.xtrace {
		shellOpts = append(shellOpts, "-x")
	}
	shellOpts = append(shellOpts, inv.setOpts...)
	if len(inv.positional) > 0 {
		shellOpts = append(append(shellOpts, "--"), inv.positional...)
	}
	if len(shellOpts) > 0 {
		opts = append(opts, interp.Params(shellOpts...))
	}
	if inv.interactive {
		// Interactive makes the shell behave like one: it keeps the last exit
		// status, does not stop at the first error and knows PS1.
		opts = append(opts, interp.Interactive(true))
	}
	// Two builtins are answered here, in-process, because mvdan/sh lists them
	// and then reports "unsupported builtin" or does only half: kill
	// (acmesh-oxw) and ulimit.
	// CallHandler holds one function, so they are chained.
	opts = append(opts, interp.CallHandler(chainCall(killCall, ulimitCall)))
	// This process is the shell and nothing else, so exec may replace it and
	// its signals belong to the script.
	traps := new(interp.Traps)
	opts = append(opts, interp.ReplaceProcess(true), interp.SignalTraps(traps))
	// Hand the terminal to a foreground program, when this shell leads the
	// session of a real terminal; otherwise this adds nothing (acmesh-1255).
	opts = append(opts, jobControlOptions(shellIn, stderr)...)
	runner, err := interp.New(opts...)
	curRunner = runner
	if err != nil {
		fmt.Fprintf(stderr, "sh: %v\n", err)
		return 1
	}

	// Startup files run in the same runner as the session, so what they export
	// is what the session sees.
	for _, path := range startupFiles(login, bash, inv.interactive) {
		if code, stop := runStartup(runner, path, stderr); stop {
			return code
		}
	}

	switch {
	case inv.command != "":
		return finish(runner, runScript(runner, inv.command), stderr)
	case inv.scriptFile != "" && inv.scriptFile != "-":
		data, err := os.ReadFile(inv.scriptFile)
		if err != nil {
			fmt.Fprintf(stderr, "sh: %v\n", err)
			return 127
		}
		return finish(runner, runScript(runner, string(data)), stderr)
	case inv.interactive:
		// Ctrl-C must end the line, not the shell (acmesh-43qq).
		it := newInterrupter()
		defer it.stop()
		// A cancelled statement leaves the runner marked as exiting, so the
		// session needs a fresh one after a Ctrl-C. It carries the variables,
		// the directory and the positional parameters; shell functions are
		// lost, which is the price of interrupting a builtin loop.
		rebuild := func(old *interp.Runner) (*interp.Runner, error) {
			env := make([]string, 0, len(old.Vars))
			for name, v := range old.Vars {
				if !v.Set || v.Kind == expand.Indexed || v.Kind == expand.Associative {
					continue
				}
				env = append(env, name+"="+v.Str)
			}
			opts := []interp.RunnerOption{
				interp.StdIO(shellIn, out, traceErr),
				interp.Dir(old.Dir),
				interp.Env(expand.ListEnviron(env...)),
				interp.Interactive(true),
				interp.CallHandler(chainCall(killCall, ulimitCall)),
				interp.ReplaceProcess(true),
				interp.SignalTraps(traps),
			}
			opts = append(opts, jobControlOptions(shellIn, stderr)...)
			if len(old.Params) > 0 {
				opts = append(opts, interp.Params(old.Params...))
			}
			return interp.New(opts...)
		}
		return interactiveLoop(runner, stdin, out, stderr, it, rebuild)
	default:
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "sh: %v\n", err)
			return 1
		}
		return finish(runner, runScript(runner, string(data)), stderr)
	}
}

// chainCall runs the handlers in order until one of them rewrites the command.
// A handler that answers a builtin returns another command ("true" or "false"),
// so the next handler sees that and leaves it alone.
func chainCall(handlers ...interp.CallHandlerFunc) interp.CallHandlerFunc {
	return func(ctx context.Context, args []string) ([]string, error) {
		for _, h := range handlers {
			next, err := h(ctx, args)
			if err != nil {
				return next, err
			}
			args = next
		}
		return args, nil
	}
}

// splitShortFlags expands a joined short-flag word ("-lc") into the flags it
// holds ("-l", "-c"), the way ash and bash accept them (acmesh-q9am). Only the
// letters this shell knows are split; a word with any other letter stays one
// word, so the error still names it as the caller typed it.
func splitShortFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if len(a) < 3 || a[0] != '-' || a[1] == '-' {
			out = append(out, a)
			continue
		}
		joined := true
		for _, c := range a[1:] {
			if !strings.ContainsRune("cilexufans", c) {
				joined = false
				break
			}
		}
		if !joined {
			out = append(out, a)
			continue
		}
		for _, c := range a[1:] {
			out = append(out, "-"+string(c))
		}
	}
	return out
}

// parseArgs understands the flags a login shell is called with. Anything else
// stays an error: a shell that swallows every typo hides what went wrong.
func parseArgs(args []string, stdout, stderr io.Writer) (invocation, bool) {
	var inv invocation
	// -c is a flag of its own: the command is the first operand, so that
	// `sh -c -e CMD` and `sh -c -- CMD` (which apt uses) are understood.
	command := false
	args = splitShortFlags(args)
	operands := func(rest []string) (invocation, bool) {
		switch {
		case command && len(rest) == 0:
			fmt.Fprintln(stderr, "sh: -c needs a command string")
			return inv, false
		case command:
			inv.command = rest[0]
			if inv.command == "" {
				inv.command = ":" // sh -c '' does nothing, it does not read stdin
			}
			inv.positional = rest[1:]
		case len(rest) > 0:
			inv.scriptFile = rest[0]
			inv.positional = rest[1:]
		}
		return inv, true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-c":
			command = true
		case a == "-s":
			inv.readStdin = true
		case a == "-o" || a == "+o":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "sh: %s needs an option name\n", a)
				return inv, false
			}
			i++
			inv.setOpts = append(inv.setOpts, a, args[i])
		case len(a) == 2 && (a[0] == '-' && strings.Contains("ufan", a[1:]) ||
			a[0] == '+' && strings.Contains("exufan", a[1:])):
			inv.setOpts = append(inv.setOpts, a)
		case a == "-i":
			inv.interactive = true
		case a == "-l" || a == "--login":
			inv.login = true
		case a == "-e":
			inv.errexit = true
		case a == "-x":
			inv.xtrace = true
		case a == "--":
			return operands(args[i+1:])
		case a == "--help" || a == "-h":
			inv.showHelp = true
			return inv, true
		case strings.HasPrefix(a, "-") && a != "-":
			fmt.Fprintf(stderr, "sh: unsupported option %q\n", a)
			return inv, false
		default:
			// Everything from the first operand on belongs to the script.
			return operands(args[i:])
		}
	}
	return operands(nil)
}

// usage answers --help. It also carries the one decision a reader will ask
// about: which startup file this shell reads.
func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: sh [-c COMMAND] [-i] [-l|--login] [-s] [-aefnux] [-o OPTION] [SCRIPT [ARGS...]]")
	fmt.Fprintln(w, "runs mvdan/sh inside the policy of this process")
	fmt.Fprintln(w, "short flags may be joined, as in sh -lc 'cmd' or sh -ec 'cmd'")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  -c COMMAND   run COMMAND and exit; the next operand is $0, the rest $1...")
	fmt.Fprintln(w, "  -i           interactive: read one statement per line")
	fmt.Fprintln(w, "  -l, --login  login shell: read /etc/profile, then the user profile")
	fmt.Fprintln(w, "               (.profile; .bash_profile only when called as bash)")
	fmt.Fprintln(w, "               $0 is -sh then; the dispatcher cannot call the shell as -sh,")
	fmt.Fprintln(w, "               so -l/--login is the way to a login shell")
	fmt.Fprintln(w, "  -e           exit on the first failing command (errexit)")
	fmt.Fprintln(w, "  -x           print each command to stderr before running it (xtrace)")
	fmt.Fprintln(w, "  -s           read the script from stdin, the operands are $1...")
	fmt.Fprintln(w, "  -u -f -a -n -o OPTION  as in the set builtin")
}

// systemProfile is the system-wide startup file. On a normal system that is
// /etc/profile. In the portable Windows bundle there is no /etc: the launcher
// names the file through AKMESH_PROFILE, and without that a profile.sh in
// <dir>/etc next to the binary (or one level above, for bin\sh.exe hardlinks)
// counts. (26.11.2026)
func systemProfile() string {
	if p := os.Getenv("AKMESH_PROFILE"); p != "" {
		return p
	}
	if _, err := os.Stat(etcProfile); err == nil {
		return etcProfile
	}
	exe, err := os.Executable()
	if err != nil {
		return etcProfile
	}
	dir := filepath.Dir(exe)
	for _, base := range []string{dir, filepath.Dir(dir)} {
		for _, name := range []string{"profile.sh", "profile"} {
			p := filepath.Join(base, "etc", name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return etcProfile
}

// startupFiles is the list of files a shell reads before its first command, in
// order. A login shell reads /etc/profile and then the user's file; an
// interactive shell that is not a login shell reads $ENV, as POSIX says. A
// plain script call reads nothing at all.
func startupFiles(login, bash, interactive bool) []string {
	var files []string
	if login {
		files = append(files, systemProfile())
		if home := homeEnv("HOME"); home != "" {
			name := ".profile"
			if bash {
				// bash's own convention; reading both would run the setup twice.
				name = ".bash_profile"
			}
			files = append(files, filepath.Join(home, name))
		}
		return files
	}
	if interactive {
		if env := homeEnv("ENV"); env != "" {
			files = append(files, env)
		}
	}
	return files
}

// runStartup runs one startup file. A missing file is not an error (a container
// has no /etc/profile), an unreadable one is reported but does not end the
// session, and "exit" in a profile really ends it.
func runStartup(r *interp.Runner, path string, stderr io.Writer) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(stderr, "sh: %v\n", err)
		}
		return 0, false
	}
	err = runSource(r, string(data), path)
	if r.Exited() {
		return exitCode(err), true
	}
	if err != nil {
		fmt.Fprintf(stderr, "sh: %v\n", err)
	}
	return 0, false
}

// interactiveLoop reads statements until EOF, prints the prompt before each
// one and keeps the session alive after a failing command. It reads lines
// itself instead of using the parser's sequence API: a test with a plain
// strings.Reader has to behave exactly like a terminal.
func interactiveLoop(r *interp.Runner, stdin io.Reader, out *switchWriter, stderr io.Writer, it *interrupter, rebuild func(*interp.Runner) (*interp.Runner, error)) int {
	// One byte at a time: a buffered reader would read past the line, and a
	// command like `read` would find the input already eaten (acmesh-51b).
	reader := &lineReader{r: stdin}
	var pending strings.Builder
	// At a real terminal the line editor takes over: cursor keys, history and
	// Ctrl-C work while typing. A pipe or a test reader keeps the plain reader,
	// so nothing about the non-interactive behaviour changes.
	f, editing := useEditor(stdin)
	var ed *editor
	if editing {
		ed = newEditor(f, out)
		// Completion looks where the session is and along its PATH, not where
		// this process started: both are asked of the runner.
		ed.dir = func() string { return shellValue(r, out, `pwd`) }
		ed.getenv = func(name string) string {
			return shellValue(r, out, `printf '%s' "${`+name+`}"`)
		}
	} else {
		out.WriteString(promptString(r, out))
	}
	for {
		var line string
		var readErr error
		if ed != nil {
			line, readErr = ed.readLine(promptString(r, out))
			if readErr == errLineCancelled {
				pending.Reset()
				continue
			}
		} else {
			line, readErr = reader.readLine()
		}
		if readErr != nil && it != nil && it.consume() {
			// Ctrl-C while typing: the terminal threw the line away, so start
			// a fresh one instead of ending the session.
			pending.Reset()
			out.WriteString("\n")
			if ed == nil {
				out.WriteString(promptString(r, out))
			}
			continue
		}
		if line == "" && readErr != nil {
			return 0
		}
		pending.WriteString(line)
		src := pending.String()
		file, err := syntax.NewParser().Parse(strings.NewReader(src), "<stdin>")
		if err != nil {
			if syntax.IsIncomplete(err) {
				if ed != nil {
					// The editor prints its own prompt on the next call: PS2, the
					// continuation prompt, not the main one (acmesh-89s9).
					if readErr != nil {
						return 0
					}
					pending.WriteString("\n")
					ed.setPrompt(promptString2(r, out))
					continue
				}
				out.WriteString(promptString2(r, out))
				if readErr != nil {
					return 0
				}
				continue
			}
			fmt.Fprintf(stderr, "sh: %v\n", err)
			pending.Reset()
			if ed == nil {
				out.WriteString(promptString(r, out))
			}
			if readErr != nil {
				return 0
			}
			continue
		}
		pending.Reset()
		ctx, done := context.Background(), func() bool { return false }
		if it != nil {
			ctx, done = it.begin()
		}
		runErr := runStatements(ctx, r, file)
		interrupted := done()
		if interrupted && r.Exited() && rebuild != nil {
			fresh, err := rebuild(r)
			if err != nil {
				fmt.Fprintf(stderr, "sh: %v\n", err)
				return 1
			}
			r = fresh
		}
		if r.Exited() {
			return exitCode(runErr)
		}
		if interrupted || interruptedBySignal(runErr) {
			// A newline, then a new prompt: the cancelled statement is not an
			// error to report, it is what the user asked for. $? is 130, the
			// status ash leaves after a Ctrl-C.
			if file, err := syntax.NewParser().Parse(strings.NewReader("(exit 130)"), "<interrupt>"); err == nil {
				_ = runStatements(context.Background(), r, file)
			}
			out.WriteString("\n")
		} else if runErr != nil && !isExitStatus(runErr) {
			// A command that ran and failed is not worth a line of its own: ash
			// is silent there, and "sh: exit status 1" after "cd: no such file"
			// says the same thing twice (measured 25.11.2026).
			fmt.Fprintf(stderr, "sh: %v\n", runErr)
		}
		// The line editor prints its own prompt on the next readLine, so only
		// the plain reader needs one here; otherwise the prompt appeared twice
		// per command (measured 25.11.2026 in a pty).
		if ed == nil {
			out.WriteString(promptString(r, out))
		}
		if readErr != nil {
			return 0
		}
	}
}

// holdStatus remembers $? and returns a function that puts it back. Building the
// prompt runs printf and pwd in the session, and those leave their own status
// behind; without this, `false` followed by `echo $?` printed 0 (measured
// 04.12.2026, acmesh-1255).
func holdStatus(r *interp.Runner, out *switchWriter) func() {
	before := shellValue(r, out, `printf '%s' "$?"`)
	return func() {
		if before == "" {
			return
		}
		_ = runSource(r, "(exit "+before+")", "<prompt-status>")
	}
}

// shellValue runs a small command in the session and returns what it printed,
// without letting the output reach the terminal.
func shellValue(r *interp.Runner, out *switchWriter, src string) string {
	var b strings.Builder
	prev := out.swap(&b)
	_ = runSource(r, src, "<complete>")
	out.swap(prev)
	return strings.TrimRight(b.String(), "\n")
}

// isExitStatus reports whether err is only a command's exit status, which the
// shell reports through $? and not as a message.
func isExitStatus(err error) bool {
	var status interp.ExitStatus
	return errors.As(err, &status)
}

// interruptedBySignal reports whether a command ended because the terminal
// sent it SIGINT. ash prints nothing there, only a new prompt.
func interruptedBySignal(err error) bool {
	var status interp.ExitStatus
	return errors.As(err, &status) && status == 130
}

// promptString is PS1 when the profile set one, otherwise the ash default. The
// value is expanded by the shell itself, so a profile can use $USER or $PWD.
// promptString2 is PS2, the prompt of a continued line (ash default "> ").
func promptString2(r *interp.Runner, out *switchWriter) string {
	// The prompt is built by running commands in the session, which would leave
	// their own status in $? - a stopped or failed command would be reported as
	// 0 on the next line. Hold the old status over the prompt and set it back.
	defer holdStatus(r, out)()
	var buf strings.Builder
	prevOut := out.swap(&buf)
	_ = runSource(r, `printf '%s' "$PS2"`, "<prompt>")
	out.swap(prevOut)
	if s := buf.String(); s != "" {
		return "\r" + promptText(expandPrompt(s))
	}
	return "> "
}

func promptString(r *interp.Runner, out *switchWriter) string {
	defer holdStatus(r, out)()
	var buf strings.Builder
	prevOut := out.swap(&buf)
	// printf writes to the buffer and reads no input, so the shell may keep the
	// session's reader here.
	_ = runSource(r, `printf '%s' "$PS1"`, "<prompt>")
	ps1 := buf.String()
	// Both prompts need the shell's own view: "cd" moves the runner, not this
	// process, so os.Getwd stays where the session started (measured
	// 25.11.2026: the prompt kept showing the first directory).
	buf.Reset()
	_ = runSource(r, `pwd; printf '%s\n%s' "$USER" "$HOME"`, "<prompt>")
	fields := buf.String()
	out.swap(prevOut)
	parts := strings.SplitN(fields, "\n", 3)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	// Every prompt leaves through here, so the raw-mode line break is fixed in one
	// place: a bare \n would not return to column 0 (see promptText).
	// "\r" first so the prompt starts at column 0 on every terminal, with or
	// without the console's own line break translation.
	if ps1 != "" {
		return "\r" + promptText(expandPromptIn(ps1, parts[0]))
	}
	return "\r" + promptText(defaultPrompt(parts[0], parts[1], parts[2]))
}

// expandPrompt turns the PS1 escapes ash understands into text. Without this a
// profile that sets PS1 to "\[..\]\u@\h:\w\$" shows that string literally.
func expandPrompt(p string) string { return expandPromptIn(p, "") }

// expandPromptIn is expandPrompt with the shell's current directory supplied:
// \w and \W then name where the session is, not where the process started.
func expandPromptIn(p, dir string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c == '\\' && i+1 < len(p) {
			i++
			switch p[i] {
			case 'u':
				b.WriteString(userName())
			case 'h':
				h, _ := os.Hostname()
				if k := strings.IndexByte(h, '.'); k > 0 {
					h = h[:k]
				}
				b.WriteString(h)
			case 'w':
				wd := dir
				if wd == "" {
					wd, _ = os.Getwd()
				}
				home := envOr("HOME", "")
				if home != "" && strings.HasPrefix(wd, home) {
					wd = "~" + wd[len(home):]
				}
				b.WriteString(wd)
			case 'W':
				wd := dir
				if wd == "" {
					wd, _ = os.Getwd()
				}
				if k := strings.LastIndexByte(wd, '/'); k >= 0 && k+1 < len(wd) {
					wd = wd[k+1:]
				}
				b.WriteString(wd)
			case '$':
				if isElevated() {
					b.WriteByte('#')
				} else {
					b.WriteByte('$')
				}
			case 'e':
				b.WriteByte(0x1b)
			case 'a':
				b.WriteByte(0x07)
			case 'n':
				b.WriteByte('\n')
			case '\\':
				b.WriteByte('\\')
			case '[', ']':
				// Readline markers: they carry no text.
			default:
				b.WriteByte(p[i])
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// fillUserEnv gives the shell a name for its user. Unix gets it from the login
// process; on Windows there is no USER at all, only USERNAME, and a session that
// called itself "root" while running as an ordinary Windows user was simply
// wrong (measured 26.11.2026: USER empty, USERNAME=Spernau).
func fillUserEnv(env []string) []string {
	lookup := func(name string) string {
		prefix := name + "="
		for _, kv := range env {
			if strings.HasPrefix(kv, prefix) {
				return kv[len(prefix):]
			}
		}
		return ""
	}
	name := lookup("USER")
	if name == "" {
		name = lookup("USERNAME")
	}
	if name == "" {
		name = lookup("LOGNAME")
	}
	if name == "" {
		return env
	}
	for _, key := range []string{"USER", "LOGNAME"} {
		if lookup(key) == "" {
			env = append(env, key+"="+name)
		}
	}
	return env
}

// userName is who the prompt and \u should name: the shell's own USER, on
// Windows the USERNAME, and root only when nothing else is known and the process
// really is root.
func userName() string {
	for _, key := range []string{"USER", "USERNAME", "LOGNAME"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	if os.Geteuid() == 0 {
		return "root"
	}
	return "unknown"
}

// isElevated is a variable so a test can ask both prompts without becoming
// root or holding an elevated token on Windows.
var isElevated = elevated

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// defaultPrompt is what the shell prints when no profile set PS1. ash prints a
// bare "$ ", which says nothing about who and where you are; a session that
// opens in /mnt/c/Users/... and shows "$ " is the reason this is not ash's
// answer any more (25.11.2026).
//
// Two lines, the shape Martin's own prompt has: the place first, then who and
// the sign, so the command line starts at the left edge under a short line
// instead of after a long one. The leading escape sequence sets the window
// title; a terminal swallows it, a screenreader never reads it.
func defaultPrompt(dir, user, home string) string {
	sign := "$ "
	if isElevated() {
		// On Windows this is the elevated token, not root: the sign says the
		// session can change the machine, nothing more (26.11.2026).
		sign = "# "
	}
	if user == "" {
		user = userName()
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	host, _ := os.Hostname()
	if k := strings.IndexByte(host, '.'); k > 0 {
		host = host[:k]
	}
	if home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		dir = "~" + dir[len(home):]
	}
	place := host + ":" + dir
	title := "\x1b]0;" + host + " " + dir + "\a"
	return title + place + "\n" + user + sign
}

// withoutVar returns the environment with every definition of name removed.
func withoutVar(env []string, name string) []string {
	prefix := name + "="
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return out
}

// runSource parses and runs one chunk of shell code.
func runSource(r *interp.Runner, src, name string) error {
	file, err := syntax.NewParser().Parse(strings.NewReader(src), name)
	if err != nil {
		return err
	}
	return runStatements(context.Background(), r, file)
}

// runScript runs a whole program, which ends the shell: its EXIT trap runs.
//
// Each line runs before a later one is found to be broken, as in every shell: an
// installer with its archive behind "exit 0" is a valid script.
func runScript(r *interp.Runner, src string) error {
	ctx := context.Background()
	var line []*syntax.Stmt // without a file name, $0 is what RunAs set
	run := func(nextLine uint) (err error, ended bool) {
		if len(line) == 0 || line[len(line)-1].End().Line() >= nextLine {
			return nil, false
		}
		err = runStatements(ctx, r, &syntax.File{Stmts: line})
		line = nil
		return err, r.Exited() || err != nil && !isExitStatus(err)
	}
	for stmt, parseErr := range syntax.NewParser().StmtsSeq(strings.NewReader(src)) {
		if parseErr != nil {
			if err, ended := run(errorLine(parseErr)); ended {
				return err
			}
			_ = r.Run(ctx, &syntax.File{}) // the EXIT trap
			return parseErr
		}
		if err, ended := run(stmt.Pos().Line()); ended {
			return err
		}
		line = append(line, stmt)
	}
	// Statement by statement, so that the tracer sees a PS4 the script sets. The
	// last one as a file: that ends the shell, and a program may replace it.
	last := max(len(line)-1, 0)
	err := runStatements(ctx, r, &syntax.File{Stmts: line[:last]})
	if r.Exited() || err != nil && !isExitStatus(err) {
		return err
	}
	return r.Run(ctx, &syntax.File{Stmts: line[last:]})
}

// errorLine is the line a parse error is on.
func errorLine(err error) uint {
	var parse syntax.ParseError
	var lang syntax.LangError
	switch {
	case errors.As(err, &parse):
		return parse.Pos.Line()
	case errors.As(err, &lang):
		return lang.Pos.Line()
	}
	return 0
}

// runStatements runs one statement at a time. Passing a whole *syntax.File to
// Runner.Run implies an exit - the runner is then spent, and the next line of
// an interactive session would do nothing. Statements keep the session alive,
// and the variables, options and directory with it.
func runStatements(ctx context.Context, r *interp.Runner, file *syntax.File) error {
	var last error
	for _, stmt := range file.Stmts {
		last = r.Run(ctx, stmt)
		if r.Exited() {
			return last
		}
		if last != nil {
			var st interp.ExitStatus
			if !errors.As(last, &st) {
				return last
			}
		}
	}
	return last
}

// finish turns the last error into the process exit code.
func finish(_ *interp.Runner, err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	var status interp.ExitStatus
	if errors.As(err, &status) {
		return int(status)
	}
	fmt.Fprintf(stderr, "sh: %v\n", err)
	var parse syntax.ParseError
	var lang syntax.LangError
	if errors.As(err, &parse) || errors.As(err, &lang) {
		return 2 // as every shell does for a syntax error
	}
	return 1
}

func exitCode(err error) int {
	var status interp.ExitStatus
	if errors.As(err, &status) {
		return int(status)
	}
	return 0
}

func workingDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "/"
	}
	return dir
}

// isTerminal decides whether a call without a command is interactive: a shell
// on a terminal waits for input, a shell on a pipe reads it to the end.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// switchWriter lets the shell's own output go somewhere else for a moment. The
// prompt is expanded by the shell, and that needs the same runner without
// leaking the output into the session.
type switchWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *switchWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func (s *switchWriter) WriteString(str string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = io.WriteString(s.w, str)
}

// UnderlyingFile lets a program write to the shell's own output directly.
func (s *switchWriter) UnderlyingFile() *os.File {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, _ := s.w.(*os.File)
	return f
}

func (s *switchWriter) swap(w io.Writer) io.Writer {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.w
	s.w = w
	return prev
}

// lineReader reads one line at a time and never past the newline, so the shell
// and the session can share one input without either stealing from the other.
type lineReader struct {
	r io.Reader
}

func (l *lineReader) readLine() (string, error) {
	var b strings.Builder
	var one [1]byte
	for {
		n, err := l.r.Read(one[:])
		if n > 0 {
			if one[0] == '\n' {
				return b.String(), nil
			}
			b.WriteByte(one[0])
		}
		if err != nil {
			if b.Len() > 0 {
				return b.String(), nil
			}
			return "", err
		}
	}
}
