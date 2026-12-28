//go:build linux

package sh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain lets the test binary be the shell. exec and signals change the whole
// process, so those tests need a real one.
func TestMain(m *testing.M) {
	if os.Getenv("AKMESH_TEST_SHELL") == "1" {
		os.Exit(RunAs("sh", os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func shell(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "AKMESH_TEST_SHELL=1", "SHELL_UNDER_TEST="+os.Args[0])
	cmd.Dir = t.TempDir()
	return cmd
}

// TestScripts compares with what dash and bash print for the same call.
func TestScripts(t *testing.T) {
	c := func(script string, args ...string) []string { return append([]string{"-c", script}, args...) }
	for _, tc := range []struct {
		name string
		args []string
		out  string
		code int
	}{
		{"dollar zero is the first operand", c(`echo "$0|$1|$#"`, "name", "a", "b"), "name|a|2\n", 0},
		{"options end before the command", []string{"-c", "--", "echo ok"}, "ok\n", 0},
		{"option after -c", []string{"-c", "-e", "false; echo no"}, "", 1},
		{"joined -eu", []string{"-eu", "-c", `echo "$NOPE"; echo no`}, "", 1},
		{"-o name", []string{"-o", "errexit", "-c", "false; echo no"}, "", 1},
		{"syntax error", c(`if`), "", 2},
		{"empty command", c(``), "", 0},
		{"set -C", c("set -C; echo a >f; echo b >f || echo kept; cat f; echo c >|f; cat f; echo x >/dev/null; echo d >>f; set +C; echo e >f; cat f"), "kept\na\nc\ne\n", 0},
		{"alias in a script", c("alias trim=\"sed 's/ *$//'\"\nf() { x=$(echo 'a  ' | trim); }\nf\necho \"$x|\""), "a|\n", 0},
		{"bytes that are not UTF-8", c("# \xfc\nx=\xfc\xe4; cat <<E\n$x\xdf\nE\necho a\xfcb'\xf6'"), "\xfc\xe4\xdf\na\xfcb\xf6\n", 0},

		{"printf precision", c(`printf '%.2f|%.3s|%*d|%g\n' 3.14159 abcdef 5 42 0.5`), "3.14|abc|   42|0.5\n", 0},

		{"trap 0", c(`trap 'echo bye' 0; echo a`), "a\nbye\n", 0},
		{"trap EXIT without exit", c(`trap 'echo bye' EXIT; echo a`), "a\nbye\n", 0},
		{"exit in EXIT trap", c(`trap 'echo t; exit 6; echo no' EXIT; exit 1`), "t\n", 6},
		{"EXIT trap of a subshell", c(`(trap 'echo sub' EXIT; echo in); echo out`), "in\nsub\nout\n", 0},
		{"trap TERM", c(`trap 'echo t; exit 5' TERM; kill -TERM $$; echo no`), "t\n", 5},
		{"trap keeps status", c(`trap 'true' USR1; false; kill -USR1 $$; (exit 3); echo $?`), "3\n", 0},
		{"trap by number and list", c(`trap 'echo t' 15 SIGINT; trap`), "trap -- 'echo t' INT\ntrap -- 'echo t' TERM\n", 0},
		{"ignored signal", c(`trap '' TERM; kill -TERM $$; echo alive`), "alive\n", 0},
		{"restored default", c(`trap '' TERM; trap - TERM; kill -TERM $$; echo no`), "", -1},
		{"trap interrupts wait", c(`trap 'echo t; exit 0' TERM; (sleep 0.2; kill -TERM $$) & sleep 1 & wait; echo no`), "t\n", 0},

		{"exec keeps the pid", c(`echo $$ >a; exec sh -c 'echo $$ >b; cmp a b && echo same'`), "same\n", 0},
		{"exec in a subshell", c(`(exec echo sub); x=$(exec echo cap); exec echo pipe | cat; echo "main $x"`), "sub\npipe\nmain cap\n", 0},
		{"exec with heredoc", c("exec cat <<X\nbody\nX"), "body\n", 0},
		{"exec leaves background code running", c(`(sleep 0.1; echo bg) & exec sh -c 'echo fg; sleep 0.4'`), "fg\nbg\n", 0},
		{"exec swaps streams", c(`exec sh -c 'echo out; echo err >&2' 3>&1 1>/dev/null 2>&3`), "err\n", 0},

		{"fd 3", c(`exec 3>&1 1>f; echo file; echo term >&3; cat f >&3`), "term\nfile\n", 0},
		{"fd 3 in a program", c(`sh -c 'echo inner >&3' 3>&1`), "inner\n", 0},
		{"fd 3 of a parent", c(`"$SHELL_UNDER_TEST" -c 'echo own >&3' 3>&1`), "own\n", 0},
		{"exec in braces keeps the fd", c(`{ exec 4>f; } 2>/dev/null; echo m >&4; cat f`), "m\n", 0},
		{"closing a fd gives up the lock", c(`exec 9>l; flock 9; exec 9>&-; flock -n l echo free`), "free\n", 0},
		{"unknown fd", c(`echo x >&7 2>/dev/null; echo $?`), "1\n", 0},

		{"errexit ignores a tested failure in a group", c(`set -e; if :; then false && :; fi; { false && :; }; for i in 1; do false && :; done; case a in a) ! :;; esac; echo ok; { false; }; echo no`), "ok\n", 1},
		{"errexit counts a failed redirection of a group", c(`set -e; { :; } </no/such; echo no`), "", 1},
		{"return without a number", c(`f() { (exit 4); return; }; f; echo $?`), "4\n", 0},
		{"unused word is not run", c(`e=; v=1; r() { echo ran >&2; echo w; }; exec 2>&1
echo "${e:+$(r)}" ${e:+$(r)} "${v:-$(r)}" ${v:-$(r)} "${v:=$(r)}" "${v?$(r)}" "${v=$(r)}"; set -- a; echo "${@:-$(r)}"; echo "${e:-$(r)}"`), " 1 1 1 1 1\na\nran\nw\n", 0},
		{"missing interpreter", c("echo '#!/no/such' >s; chmod +x s; ./s || echo $?; exec ./s"), "127\n", 127},
		{"trap set by an earlier line", c("trap 'echo bye' EXIT\nfalse\necho $?"), "1\nbye\n", 0},
		{"exit on an earlier line", c("trap 'echo bye' EXIT\nexit 3\necho no"), "bye\n", 3},

		{"ulimit", c(`ulimit -n 100; ulimit -n; sh -c 'ulimit -n'; ulimit -c 0; ulimit -Hc; ulimit -n 40; exec sh -c "ulimit -n"`), "100\n100\n0\n40\n", 0},

		{"empty fields", c(`IFS=:; x=a::c; set -- $x; echo $#; x=:b:; set -- $x; echo $#`), "3\n2\n", 0},
		{"blanks around a delimiter", c(`IFS=' :'; x=' a : b::c '; set -- $x; printf '<%s>' "$@"`), "<a><b><><c>", 0},
		{"quotes in an operand", c(`printf '<%s>' ${u:-"a  b" c}; set -- "a b" c; printf '<%s>' ${1+"$@"}`), "<a  b><c><a b><c>", 0},
		{"quoted nothing after a split", c(`x='a '; set -- $x""; echo $#`), "2\n", 0},

		{"-a, -o and !", c(`[ ! -f /x -a -f /y ]; echo $?; [ ! -d / -o -d / ]; echo $?; [ a = b -a c = d -o e = e ]; echo $?`), "1\n0\n0\n", 0},
		{"test of any text", c(`for x in '(' ! -f -a -o ')'; do [ "$x" = y ]; printf $?; [ "$x" = "$x" ]; printf $?; done`), "101010101010", 0},
		{"test with few arguments", c(`[ ! ]; echo $?; [ -f ]; echo $?; [ ! a ]; echo $?; [ -a -a -a ]; echo $?; [ ! a = a ]; echo $?; [ '(' a = b ')' -o a = a ]; echo $?`), "0\n0\n1\n0\n1\n0\n", 0},

		{"write error", c(`echo a 2>/dev/null >/dev/full; echo $?; printf a 2>/dev/null >/dev/full; echo $?`), "1\n1\n", 0},
		{"nobody reads any more", c(`while :; do echo y; done | head -n 1; echo z`), "y\nz\n", 0},
		{"PIPE ignored", c(`trap '' PIPE; { while echo y; do :; done 2>/dev/null; echo $? >f; } | head -n 1; cat f`), "y\n0\n", 0},

		{"umask in a substitution", c(`umask 027; x=$(umask); echo "[$x]"; umask -S; umask u=rwx,g=,o=; umask`), "[0027]\nu=rwx,g=rx,o=\n0077\n", 0},
		{"umask of a subshell", c(`umask 022; (umask 077; : >a; touch b); : >c; umask; stat -c %a a b c`), "0022\n600\n600\n644\n", 0},
		{"kill in silence", c(`kill -0 99999999 2>/dev/null; echo $?`), "1\n", 0},
		{"kill a group", c(`setsid sleep 20 & p=$!; sleep 0.2; kill -9 -$p; echo $?; wait $p; echo $?`), "0\n137\n", 0},

		{"-e below !", []string{"-e", "-c", `f() { false; echo in; }; ! f; ! { false; }; echo z; false; echo no`}, "in\nz\n", 1},
		{"-e in a subshell condition", []string{"-e", "-c", `if (false; true); then echo t; fi; (false; echo a) || echo no; (false; echo no); echo no`}, "t\na\n", 1},

		{"-- and cd options", c(`printf -- '-%s\n' a; cd -- / && pwd; cd -P / && pwd`), "-a\n/\n/\n", 0},
		{"clobber", c(`echo a >|f; cat f`), "a\n", 0},
		{"trap list is a script", c(`trap 'echo "it'"'"'s"' EXIT; trap`), "trap -- 'echo \"it'\\''s\"' EXIT\nit's\n", 0},
		{"not a program", c(`mkdir d; ./d 2>&1 | grep -c '^\./d'; : >f; ./f 2>/dev/null; echo $?; ./no 2>/dev/null; echo $?`), "1\n126\n127\n", 0},
		{"wait for a stranger", c(`wait 99999999 2>/dev/null; echo $?`), "127\n", 0},

		{"text after exit", c("echo a\nexit 3\n)( not a script"), "a\n", 3},
		{"late syntax error", c("trap 'echo bye' EXIT\necho a\nfi"), "a\nbye\n", 2},
		{"syntax error in the same line", c("echo a; fi"), "", 2},
		{"read keeps bytes", c(`printf 'f\374r\0  \344x\n' | { read a b; printf %s "$a$b" | od -An -tx1; }`), " 66 fc 72 e4 78\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := shell(t, tc.args...)
			out, _ := cmd.Output()
			if string(out) != tc.out || cmd.ProcessState.ExitCode() != tc.code {
				t.Errorf("got %q, exit %d; want %q, exit %d", out, cmd.ProcessState.ExitCode(), tc.out, tc.code)
			}
		})
	}
}

// TestSingleCommandReplacesTheShell: CMD ./app in a Dockerfile is `sh -c ./app`,
// without an exec, and has to get the signals as well.
func TestSingleCommandReplacesTheShell(t *testing.T) {
	cmd := shell(t, "-c", `sh -c 'echo $$'`)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := strconv.Itoa(cmd.Process.Pid) + "\n"; string(out) != want {
		t.Errorf("program ran as pid %q, the shell was %q", out, want)
	}
}

// TestTraceUsesPS4OfTheScript: the script is run line by line, because the
// tracer reads the variables of the lines before.
func TestTraceUsesPS4OfTheScript(t *testing.T) {
	out, _ := shell(t, "-c", "PS4='T> '\nset -x\necho hi").CombinedOutput()
	if want := "T> echo hi\nhi\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestScriptFileIsDollarZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.sh")
	writeFile(t, path, `echo "$0|$*"`)
	out, _ := shell(t, path, "-x", "y").Output()
	if want := path + "|-x y\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// TestTermReachesTheProgram is `docker stop` on CMD ["sh", "-c", "exec ./app"]:
// the program gets to shut down, whether it replaced the shell or, because
// shell code still runs in the background, is its child.
func TestTermReachesTheProgram(t *testing.T) {
	app := `trap 'echo down; exit 42' TERM; echo up; while :; do sleep 0.05; done`
	for name, script := range map[string]string{
		"replaced": `exec dash -c "$APP"`,
		"child":    `while :; do sleep 1; done & exec dash -c "$APP"`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := exec.LookPath("dash"); err != nil {
				t.Skip("no dash")
			}
			cmd := shell(t, "-c", script)
			cmd.Env = append(cmd.Env, "APP="+app)
			var out strings.Builder
			ready := make(chan struct{})
			cmd.Stdout = writerFunc(func(p []byte) (int, error) {
				if out.Len() == 0 {
					close(ready)
				}
				return out.Write(p)
			})
			cmd.WaitDelay = 300 * time.Millisecond
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			<-ready
			cmd.Process.Signal(syscall.SIGTERM)
			cmd.Wait()
			if out.String() != "up\ndown\n" || cmd.ProcessState.ExitCode() != 42 {
				t.Errorf("got %q, exit %d", out.String(), cmd.ProcessState.ExitCode())
			}
		})
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// TestDescriptorOfTheRuntime: a script's descriptor may have the number of the
// Go runtime's epoll, which must not be taken away before the last command.
func TestDescriptorOfTheRuntime(t *testing.T) {
	for range 100 {
		cmd := shell(t, "-c", "exec 3<>a 4<>b 5<>c 6<>d 7<>e; echo hi >&5; cat c")
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != "hi\n" {
			t.Fatalf("%v, %q", err, out)
		}
	}
}
