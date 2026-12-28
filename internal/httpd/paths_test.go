package httpd

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, name, text string) string {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// TestPrefixEndsAtASlash: /img must not open /imgsecret in the mapped directory,
// and the redirect of a mapped directory stays on this host.
func TestPrefixEndsAtASlash(t *testing.T) {
	s, _ := newServer(t)
	mapped := t.TempDir()
	write(t, filepath.Join(mapped, "secret"), "inside")
	s.conf = []confEntry{{prefix: "*", dir: s.opts.Home}, {prefix: "/i", dir: mapped}, {prefix: "/img", dir: mapped}}
	for path, want := range map[string]int{"/img/secret": 200, "/i/secret": 200, "/imgsecret": 404, "/img": 301, "/a.css": 200} {
		r := get(t, s, path)
		if r.StatusCode != want {
			t.Errorf("%s: %d, want %d", path, r.StatusCode, want)
		}
		if loc := r.Header.Get("Location"); want == 301 && loc != "/img/" {
			t.Errorf("%s leads to %q", path, loc)
		}
	}
}

// TestNamesArriveAsTheyAre: decoding twice made "a%20b" unreachable, the redirect
// lost its escaping, and a file name could be a script.
func TestNamesArriveAsTheyAre(t *testing.T) {
	s, dir := newServer(t)
	write(t, filepath.Join(dir, "a%20b"), "literal")
	if err := os.Mkdir(filepath.Join(dir, "x y"), 0o700); err != nil {
		t.Fatal(err)
	}
	if r := get(t, s, "/a%2520b"); r.StatusCode != 200 {
		t.Errorf("a%%20b: %d", r.StatusCode)
	}
	if loc := get(t, s, "/x%20y").Header.Get("Location"); loc != "/x%20y/" {
		t.Errorf("redirect to %q", loc)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "javascript:alert(1)"), nil, 0o600); err != nil {
		t.Skip(err) // Windows
	}
	body, _ := io.ReadAll(get(t, s, "/sub/").Body)
	if strings.Contains(string(body), `href="javascript:`) {
		t.Errorf("the listing links to a script: %s", body)
	}
}

// TestLogIsOneLinePerRequest: %0a in the path wrote lines of its own.
func TestLogIsOneLinePerRequest(t *testing.T) {
	s, dir := newServer(t)
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	s.stderr, s.opts.Verbose = log, 1
	get(t, s, "/a%0Ahttpd:%20forged")
	if data, _ := os.ReadFile(log.Name()); strings.Count(string(data), "\n") != 1 {
		t.Errorf("%q", data)
	}
}

// TestConfErrorsStopTheServer: each of these started a server without the
// protection the file or the option asks for, or claimed a start that failed.
func TestConfErrorsStopTheServer(t *testing.T) {
	dir := t.TempDir()
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	addr := taken.Addr().String() // a server that gets this far fails here
	if _, err := loadConf(write(t, filepath.Join(dir, "good"), "# c\n\n*:/srv\n/img:/x\nA:u:p:w\n")); err != nil {
		t.Errorf("good file: %v", err)
	}
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	run := func(args ...string) string {
		t.Helper()
		stderr.Truncate(0)
		stderr.Seek(0, 0)
		if code := Run(args, nil, stderr, stderr); code != 1 {
			t.Errorf("%v: exit %d", args, code)
		}
		out, _ := os.ReadFile(stderr.Name())
		return string(out)
	}
	for _, line := range []string{"A:user", "A:192.168.", "D:*", "/admin:user:pass", "nonsense", "H:/srv"} {
		conf := write(t, filepath.Join(dir, "conf"), line+"\n")
		if out := run("-f", "-p", addr, "-h", dir, "-c", conf); !strings.Contains(out, "conf:1:") {
			t.Errorf("%q: %s", line, out)
		}
	}
	if out := run("-f", "-p", addr, "-h", dir, "-c", filepath.Join(dir, "none")); !strings.Contains(out, "none") {
		t.Errorf("missing -c file: %s", out)
	}
	if out := run("-f", "-p", addr, "-h", filepath.Join(dir, "none")); !strings.Contains(out, "none") {
		t.Errorf("missing home: %s", out)
	}
	if out := run("-p", addr, "-h", dir, "-c", filepath.Join(dir, "good")); !strings.Contains(out, "in use") && !strings.Contains(out, "bind") {
		t.Errorf("port taken, background: %s", out)
	}
}
