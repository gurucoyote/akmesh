package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvsubstReplacesAndKeepsUnknown(t *testing.T) {
	t.Setenv("HOST", "db.local")
	t.Setenv("PORT", "5432")
	out, code := captureIn(t, runEnvsubst, nil, "dsn=postgres://$HOST:${PORT}/x unset=$NOPE\n")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if want := "dsn=postgres://db.local:5432/x unset=\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestEnvsubstOnlyNamedVariables(t *testing.T) {
	t.Setenv("HOST", "db.local")
	t.Setenv("PORT", "5432")
	// Only HOST is named: ${PORT} must stay untouched, as the original does.
	out, code := captureIn(t, runEnvsubst, []string{"$HOST"}, "$HOST ${PORT}\n")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if want := "db.local ${PORT}\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestEnvsubstListsVariables(t *testing.T) {
	out, code := captureIn(t, runEnvsubst, []string{"-v"}, "a=$AAA b=${BBB}\n")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if want := "AAA\nBBB\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestYqReadsPath(t *testing.T) {
	doc := "services:\n  web:\n    image: nginx:1.27\n    ports:\n      - 8080\n"
	out, code := captureIn(t, runYq, []string{".services.web.image"}, doc)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if strings.TrimSpace(out) != "nginx:1.27" {
		t.Errorf("got %q", out)
	}
}

func TestYqConvertsToJSON(t *testing.T) {
	doc := "a: 1\nb:\n  - x\n  - y\n"
	out, code := captureIn(t, runYq, []string{"-o", "json", "."}, doc)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if strings.TrimSpace(out) != `{"a":1,"b":["x","y"]}` {
		t.Errorf("got %q", out)
	}
}

func TestYqRejectsBadFilter(t *testing.T) {
	_, code := captureIn(t, runYq, []string{".a |"}, "a: 1\n")
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestYqExitStatusOnEmpty(t *testing.T) {
	_, code := captureIn(t, runYq, []string{"-e", ".missing"}, "a: 1\n")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
}

func TestTreeListsAndCounts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := captureIn(t, runTree, []string{dir}, "")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"|-- a.txt", "`-- sub", "    `-- b.txt", "1 directory, 2 files"} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
}

func TestTreeDepthLimit(t *testing.T) {
	dir := t.TempDir()
	deep := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "c.txt"), []byte("c"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := captureIn(t, runTree, []string{"-L", "1", dir}, "")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(out, "c.txt") {
		t.Errorf("depth 1 should not reach c.txt:\n%s", out)
	}
}

func TestZstdRoundTrip(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(name, []byte("hallo akmesh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := captureIn(t, runZstd, []string{name}, ""); code != 0 {
		t.Fatalf("compress exit %d", code)
	}
	if _, err := os.Stat(name); err != nil {
		t.Fatalf("zstd keeps the source, unlike gzip: %v", err)
	}
	if _, code := captureIn(t, runZstd, []string{"--rm", "-f", name}, ""); code != 0 {
		t.Fatalf("compress --rm exit %d", code)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("source should be gone after --rm (got err=%v)", err)
	}
	if _, code := captureIn(t, runZstd, []string{"-d", name + ".zst"}, ""); code != 0 {
		t.Fatalf("decompress exit %d", code)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hallo akmesh\n" {
		t.Errorf("round trip gave %q", data)
	}
}

func TestZstdKeepsSourceWithK(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := captureIn(t, runZstd, []string{"-k", name}, ""); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(name); err != nil {
		t.Errorf("source should still be there with -k: %v", err)
	}
	if _, err := os.Stat(name + ".zst"); err != nil {
		t.Errorf("compressed file missing: %v", err)
	}
}

// TestEnvsubstFormat: measured with gettext's envsubst.
func TestEnvsubstFormat(t *testing.T) {
	t.Setenv("HOST", "db.local")
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "a$db.local\n"},                       // $$ is no escape
		{[]string{""}, "a$$HOST\n"},                 // names nothing, so nothing changes
		{[]string{"-v", "$B ${HOST}"}, "B\nHOST\n"}, // the names of the format
	} {
		if out, code := captureIn(t, runEnvsubst, c.args, "a$$HOST\n"); code != 0 || out != c.want {
			t.Errorf("envsubst %q: got %q, exit %d, want %q", c.args, out, code, c.want)
		}
	}
}
