package apkcmd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/akmesh/internal/apkcore"
)

// The fixtures build a real repository on disk: two gzip streams per package
// and a signed-shape index. Nothing here is mocked, so a wrong format shows up
// as a failing install instead of a passing test.

func gzTar(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type pkgSpec struct {
	name, version string
	depends       []string
	files         map[string]string
	extra         string // further index lines ("r:other\n")
}

// writeRepo writes <dir>/<arch>/ with the packages and an index that carries
// the real Q1 checksums, which is what makes the add path realistic.
func writeRepo(t *testing.T, dir string, specs []pkgSpec) {
	t.Helper()
	archDir := filepath.Join(dir, "x86_64")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var index strings.Builder
	var totalData int64
	for _, s := range specs {
		data := gzTar(t, s.files)
		dataSum := sha256.Sum256(data)
		control := gzTar(t, map[string]string{
			".PKGINFO": fmt.Sprintf("pkgname = %s\npkgver = %s\npkgdesc = test %s\nsize = %d\narch = x86_64\ndatahash = %x\n",
				s.name, s.version, s.name, len(data), dataSum),
		})
		apk := append(append([]byte{}, control...), data...)
		sum := sha1.Sum(control)
		hash := "Q1" + base64.StdEncoding.EncodeToString(sum[:])
		fileName := fmt.Sprintf("%s-%s.apk", s.name, s.version)
		if err := os.WriteFile(filepath.Join(archDir, fileName), apk, 0o644); err != nil {
			t.Fatal(err)
		}
		var installed int64
		for _, body := range s.files {
			installed += int64(len(body))
		}
		totalData += installed
		fmt.Fprintf(&index, "C:%s\nP:%s\nV:%s\nA:x86_64\nS:%d\nI:%d\nT:test %s\n",
			hash, s.name, s.version, len(apk), installed, s.name)
		if len(s.depends) > 0 {
			fmt.Fprintf(&index, "D:%s\n", strings.Join(s.depends, " "))
		}
		index.WriteString(s.extra + "\n")
	}
	idx := gzTar(t, map[string]string{"APKINDEX": index.String()})
	if err := os.WriteFile(filepath.Join(archDir, "APKINDEX.tar.gz"), idx, 0o644); err != nil {
		t.Fatal(err)
	}
}

// newRoot prepares an empty target tree.
func newRoot(t *testing.T) string {
	t.Helper()
	t.Setenv("AKMESH_APK_ARCH", "x86_64") // what writeRepo writes, on any host
	root := t.TempDir()
	for _, d := range []string{"etc/apk", "lib/apk/db"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runApk(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	full := append([]string{"--root", root}, args...)
	code := Run("apk", full, strings.NewReader(""), &out, &errb)
	return code, out.String(), errb.String()
}

// TestAddInstallsFilesAndRecords: the plain case, with an unsigned index that
// the caller has to allow explicitly.
func TestAddInstallsFilesAndRecords(t *testing.T) {
	repo := t.TempDir()
	writeRepo(t, repo, []pkgSpec{{name: "hello", version: "0.0.1-r0", files: map[string]string{"usr/bin/hello": "hallo\n"}}})
	root := newRoot(t)

	code, _, errText := runApk(t, root, "-X", repo, "add", "hello")
	if code == 0 || !strings.Contains(errText, "UNTRUSTED signature") {
		t.Fatalf("unsigned index was accepted: %d %q", code, errText)
	}
	code, out, errText := runApk(t, root, "-X", repo, "--allow-untrusted", "add", "hello")
	if code != 0 {
		t.Fatalf("add failed: %d %q", code, errText)
	}
	if !strings.Contains(out, "(1/1) Installing hello (0.0.1-r0)") {
		t.Fatalf("progress line wrong: %q", out)
	}
	if !strings.Contains(out, "OK: ") {
		t.Fatalf("summary missing: %q", out)
	}
	body, err := os.ReadFile(filepath.Join(root, "usr/bin/hello"))
	if err != nil || string(body) != "hallo\n" {
		t.Fatalf("file not installed: %v %q", err, body)
	}
	world, _ := os.ReadFile(filepath.Join(root, "etc/apk/world"))
	if strings.TrimSpace(string(world)) != "hello" {
		t.Fatalf("world wrong: %q", world)
	}
	db, _ := os.ReadFile(filepath.Join(root, "lib/apk/db/installed"))
	for _, want := range []string{"P:hello", "V:0.0.1-r0", "R:hello", "a:0:0:755"} {
		if !strings.Contains(string(db), want) {
			t.Fatalf("installed db misses %q:\n%s", want, db)
		}
	}
}

// TestAddPullsDependencies: b before a, and both end up in the database.
func TestAddPullsDependencies(t *testing.T) {
	repo := t.TempDir()
	writeRepo(t, repo, []pkgSpec{
		{name: "libbase", version: "1.0-r0", files: map[string]string{"usr/lib/libbase.so": "x"}},
		{name: "tool", version: "2.0-r0", depends: []string{"libbase"}, files: map[string]string{"usr/bin/tool": "y"}},
	})
	root := newRoot(t)
	code, out, errText := runApk(t, root, "-X", repo, "--allow-untrusted", "add", "tool")
	if code != 0 {
		t.Fatalf("add with dependency failed: %d %q", code, errText)
	}
	if !strings.Contains(out, "(1/2) Installing libbase (1.0-r0)") || !strings.Contains(out, "(2/2) Installing tool (2.0-r0)") {
		t.Fatalf("dependency order wrong:\n%s", out)
	}
	code, out, _ = runApk(t, root, "info")
	if code != 0 || !strings.Contains(out, "libbase") || !strings.Contains(out, "tool") {
		t.Fatalf("info: %d %q", code, out)
	}
	world, _ := os.ReadFile(filepath.Join(root, "etc/apk/world"))
	if strings.TrimSpace(string(world)) != "tool" {
		t.Fatalf("only the requested name belongs in world: %q", world)
	}
}

// TestDelRemovesFilesAndRefusesNeededOnes.
func TestDelRemovesFilesAndRefusesNeededOnes(t *testing.T) {
	repo := t.TempDir()
	writeRepo(t, repo, []pkgSpec{
		{name: "libbase", version: "1.0-r0", files: map[string]string{"usr/lib/libbase.so": "x"}},
		{name: "tool", version: "2.0-r0", depends: []string{"libbase"}, files: map[string]string{"usr/bin/tool": "y"}},
	})
	root := newRoot(t)
	runApk(t, root, "-X", repo, "--allow-untrusted", "add", "tool")

	code, _, errText := runApk(t, root, "del", "libbase")
	if code == 0 || !strings.Contains(errText, "libbase is required by tool") {
		t.Fatalf("dependency not protected: %d %q", code, errText)
	}
	code, out, errText := runApk(t, root, "del", "tool")
	if code != 0 {
		t.Fatalf("del failed: %d %q", code, errText)
	}
	if !strings.Contains(out, "Purging tool (2.0-r0)") {
		t.Fatalf("purging line wrong: %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "usr/bin/tool")); !os.IsNotExist(err) {
		t.Fatal("file survived the purging")
	}
	world, _ := os.ReadFile(filepath.Join(root, "etc/apk/world"))
	if strings.TrimSpace(string(world)) != "" {
		t.Fatalf("world not cleared: %q", world)
	}
	code, out, _ = runApk(t, root, "info")
	if code != 0 || strings.TrimSpace(out) != "libbase" {
		t.Fatalf("info after del: %q", out)
	}
}

// TestChecksumMismatchIsRefused: a corrupted package must not install.
func TestChecksumMismatchIsRefused(t *testing.T) {
	repo := t.TempDir()
	writeRepo(t, repo, []pkgSpec{{name: "hello", version: "1.0-r0", files: map[string]string{"usr/bin/hello": "x"}}})
	path := filepath.Join(repo, "x86_64", "hello-1.0-r0.apk")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Flip a byte in the data segment: the control hash stays valid, the
	// datahash in .PKGINFO must catch it.
	data[len(data)-5] ^= 0xff
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	root := newRoot(t)
	code, _, errText := runApk(t, root, "-X", repo, "--allow-untrusted", "add", "hello")
	if code == 0 || !strings.Contains(errText, "data mismatch") {
		t.Fatalf("corrupted package was accepted: %d %q", code, errText)
	}
}

// TestReplacesTakesFilesNotPackages: "replaces" lets a package take over files,
// the replaced package stays (apk 2.14 and 3.0). It used to be deleted, which on
// Alpine cost alpine-baselayout with the first package anybody installed.
func TestReplacesTakesFilesNotPackages(t *testing.T) {
	repo, root := t.TempDir(), newRoot(t)
	writeRepo(t, repo, []pkgSpec{
		{name: "old", version: "1-r0", files: map[string]string{"usr/shared": "old\n", "usr/onlyold": "x\n"}},
		{name: "new", version: "1-r0", files: map[string]string{"usr/shared": "new\n"}, extra: "r:old\n"},
	})
	if code, _, errText := runApk(t, root, "-X", repo, "--allow-untrusted", "add", "old", "new"); code != 0 {
		t.Fatal(errText)
	}
	if _, out, _ := runApk(t, root, "info"); out != "new\nold\n" {
		t.Fatalf("installed: %q", out)
	}
	if code, _, errText := runApk(t, root, "del", "old"); code != 0 {
		t.Fatal(errText)
	}
	if body, _ := os.ReadFile(filepath.Join(root, "usr/shared")); string(body) != "new\n" {
		t.Fatalf("the taken file went with the old package: %q", body)
	}
	if _, err := os.Stat(filepath.Join(root, "usr/onlyold")); err == nil {
		t.Fatal("the old package's own file stayed")
	}
}

// TestUpgradeKeepsEditsAndDropsLeftovers: an edited file below /etc survives an
// upgrade and a removal, a file the new version no longer has goes away.
func TestUpgradeKeepsEditsAndDropsLeftovers(t *testing.T) {
	repo, root := t.TempDir(), newRoot(t)
	writeRepo(t, repo, []pkgSpec{
		{name: "p", version: "1-r0", files: map[string]string{"etc/edited": "v1\n", "etc/plain": "v1\n", "usr/gone": "x\n"}},
		{name: "p", version: "2-r0", files: map[string]string{"etc/edited": "v2\n", "etc/plain": "v2\n"}},
	})
	add := func(spec string) {
		t.Helper()
		if code, _, errText := runApk(t, root, "-X", repo, "--allow-untrusted", "add", spec); code != 0 {
			t.Fatal(errText)
		}
	}
	read := func(name string) string {
		body, _ := os.ReadFile(filepath.Join(root, name))
		return string(body)
	}
	add("p=1-r0")
	if err := os.WriteFile(filepath.Join(root, "etc/edited"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	add("p=2-r0")
	if read("etc/edited") != "mine\n" || read("etc/edited.apk-new") != "v2\n" || read("etc/plain") != "v2\n" || read("usr/gone") != "" {
		t.Fatalf("edited %q, new %q, plain %q, gone %q", read("etc/edited"), read("etc/edited.apk-new"), read("etc/plain"), read("usr/gone"))
	}
	if code, _, errText := runApk(t, root, "del", "p"); code != 0 {
		t.Fatal(errText)
	}
	if read("etc/edited") != "mine\n" || read("etc/plain") != "" {
		t.Fatalf("after del: edited %q, plain %q", read("etc/edited"), read("etc/plain"))
	}
}

// TestFailureLeavesNoStrayPackage: what was unpacked before a later package
// failed is on record, so it can be removed again.
func TestFailureLeavesNoStrayPackage(t *testing.T) {
	repo, root := t.TempDir(), newRoot(t)
	writeRepo(t, repo, []pkgSpec{
		{name: "a", version: "1-r0", files: map[string]string{"usr/a": "a\n"}},
		{name: "b", version: "1-r0", files: map[string]string{"usr/b": "b\n"}},
	})
	if err := os.WriteFile(filepath.Join(repo, "x86_64/b-1-r0.apk"), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runApk(t, root, "-X", repo, "--allow-untrusted", "add", "a", "b"); code == 0 {
		t.Fatal("a broken package was installed")
	}
	if _, out, _ := runApk(t, root, "info"); out != "a\n" {
		t.Fatalf("installed: %q", out)
	}
}

// TestResolveLikeApk runs the cases measured against apk 2.14 and 3.0 on
// 28.12.2026: each step works on the tree the steps before it left.
func TestResolveLikeApk(t *testing.T) {
	stable, testing_ := t.TempDir(), t.TempDir()
	f := func(name string) map[string]string { return map[string]string{"usr/" + name: name} }
	writeRepo(t, stable, []pkgSpec{
		{name: "foo", version: "1.0-r0", files: f("foo")},
		{name: "fuz", version: "3.5-r0", files: f("fuz")},
		{name: "lib", version: "1.0-r0", files: f("lib"), extra: "p:so:libx.so.1=1.4\n"},
		{name: "user", version: "1.0-r0", files: f("user"), depends: []string{"so:libx.so.1"}},
		{name: "user2", version: "1.0-r0", files: f("user2"), depends: []string{"so:libx.so.1"}},
		{name: "needsold", version: "1.0-r0", files: f("needsold"), depends: []string{"foo<2"}},
		{name: "conflold", version: "1.0-r0", files: f("conflold"), depends: []string{"!lib<0.5"}},
		{name: "conflicter", version: "1.0-r0", files: f("conflicter"), depends: []string{"!lib"}},
	})
	writeRepo(t, testing_, []pkgSpec{
		{name: "foo", version: "2.0-r0", files: f("foo")},
		{name: "bar", version: "1.0-r0", files: f("bar")},
		{name: "needsbar", version: "1.0-r0", files: f("needsbar"), depends: []string{"bar"}},
	})
	root := newRoot(t)
	if err := os.WriteFile(apkcore.RepoFilePath(root), []byte(stable+"\n@t "+testing_+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args string
		code int
		want string // part of the output
	}{
		{"add bar", 1, "only in the tagged repository @t"},
		{"add foo", 0, "Installing foo (1.0-r0)"},
		{"upgrade", 0, "nothing to upgrade"}, // 2.0 is in @t only
		{"add fuz~3.5", 0, "Installing fuz (3.5-r0)"},
		{"add fuz=~3.4", 1, "no package satisfies"},
		{"add user", 0, "(1/2) Installing lib"},
		{"add user2", 0, "(1/1) Installing user2"}, // the installed lib is not installed again
		{"del lib", 1, "lib is required by user"},
		{"add conflold", 0, "Installing conflold"},
		{"add conflicter", 1, "conflicter conflicts with it"},
		{"add needsold", 0, "Installing needsold"},
		{"add foo@t", 1, "needsold would be left without foo<2"},
		{"del needsold", 0, "Purging needsold"},
		{"add foo@t", 0, "Upgrading foo (1.0-r0 -> 2.0-r0)"},
		{"del foo", 0, "Purging foo"},
		{"add foo=2.0-r0", 1, "only in the tagged repository @t"},
		{"add foo@t=2.0-r0", 0, "Installing foo (2.0-r0)"},
		{"upgrade", 0, "nothing to upgrade"},
		{"add needsbar@t", 0, "(1/2) Installing bar"},
		{"add lib", 0, "nothing to do"},
		{"del lib user user2", 0, "Purging lib"},
	} {
		code, out, errText := runApk(t, root, append([]string{"--allow-untrusted"}, strings.Fields(c.args)...)...)
		if code != c.code || !strings.Contains(out+errText, c.want) {
			t.Fatalf("apk %s = %d %q %q, want %d and %q", c.args, code, out, errText, c.code, c.want)
		}
		if c.args == "add lib" {
			world, _ := apkcore.ReadWorld(root)
			if got := strings.Join(world, " "); got != "fuz~3.5 user user2 conflold foo@t=2.0-r0 needsbar@t lib" {
				t.Fatalf("world: %s", got)
			}
		}
	}
}

// TestUpgradeRespectsWorld: a pin holds, and a dependency that is upgraded does
// not become a wanted package.
func TestUpgradeRespectsWorld(t *testing.T) {
	repo, root := t.TempDir(), newRoot(t)
	spec := func(name, version string, deps ...string) pkgSpec {
		return pkgSpec{name: name, version: version, depends: deps, files: map[string]string{"usr/" + name: version}}
	}
	first := []pkgSpec{spec("pinned", "1-r0"), spec("app", "1-r0", "dep"), spec("dep", "1-r0")}
	writeRepo(t, repo, first)
	run := func(args ...string) string {
		t.Helper()
		code, out, errText := runApk(t, root, append([]string{"-X", repo, "--no-cache", "--allow-untrusted"}, args...)...)
		if code != 0 {
			t.Fatal(errText)
		}
		return out
	}
	run("add", "pinned=1-r0", "app")
	writeRepo(t, repo, append(first, spec("pinned", "2-r0"), spec("dep", "2-r0")))
	if out := run("upgrade"); strings.Contains(out, "pinned") || !strings.Contains(out, "Upgrading dep (1-r0 -> 2-r0)") {
		t.Fatalf("upgrade: %q", out)
	}
	if world, _ := apkcore.ReadWorld(root); strings.Join(world, " ") != "pinned=1-r0 app" {
		t.Fatalf("world: %q", world)
	}
}

// TestUpdateRefreshesTheIndex: the cached index was read before the repository
// was asked, by "apk update" as well, so a client never saw a new version again.
func TestUpdateRefreshesTheIndex(t *testing.T) {
	repo, root := t.TempDir(), newRoot(t)
	srv := httptest.NewServer(http.FileServer(http.Dir(repo)))
	defer srv.Close()
	run := func(args ...string) string {
		t.Helper()
		code, out, errText := runApk(t, root, append([]string{"-X", srv.URL, "--allow-untrusted"}, args...)...)
		if code != 0 {
			t.Fatal(errText)
		}
		return out
	}
	files := map[string]string{"usr/p": "x"}
	writeRepo(t, repo, []pkgSpec{{name: "p", version: "1-r0", files: files}})
	run("add", "p")
	writeRepo(t, repo, []pkgSpec{{name: "p", version: "2-r0", files: files}})
	run("update")
	if out := run("upgrade"); !strings.Contains(out, "(1-r0 -> 2-r0)") {
		t.Fatalf("upgrade after update: %q", out)
	}
}

// TestVersionCompare covers the forms a repository of ours will carry.
func TestVersionCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0-r0", "1.0-r0", 0},
		{"1.0-r1", "1.0-r0", 1},
		{"1.10", "1.9", 1},
		{"2.0", "2.0.1", -1},
		{"1.0_alpha", "1.0", -1},
		{"0.9", "1.0", -1},
	}
	for _, c := range cases {
		got := apkcore.CompareVersions(c.a, c.b)
		if got != c.want {
			t.Errorf("compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
