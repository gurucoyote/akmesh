//go:build linux

package policy_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/akmesh/internal/policy"
)

// TestEnforcementHoldsForPipelineStages pins the fix for acmesh-ztjc. Landlock
// restricts one thread, and the Go runtime already has several when main runs,
// so before the launcher stage a pipeline's first stage could land on an
// unconfined thread and read a forbidden path. The test builds the shell binary,
// confines it with a policy that allows only one directory, and runs a pipeline
// whose first stage reads a file from another one - repeatedly, because the bug
// was a scheduling race.
func TestEnforcementHoldsForPipelineStages(t *testing.T) {
	if ok, why := policy.Supported(); !ok {
		t.Skipf("landlock not available: %s", why)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not in PATH")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "akmesh-shell")
	build := exec.Command(goBin, "build", "-o", bin, "./cmd/akmesh-shell")
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Skipf("cannot build the shell for this test: %v\n%s", err, out)
	}

	allowed := t.TempDir()
	forbidden := t.TempDir()
	secret := filepath.Join(forbidden, "secret.txt")
	if err := os.WriteFile(secret, []byte("do not read me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pol := filepath.Join(t.TempDir(), "policy.json")
	body := fmt.Sprintf(`{"version":1,"read":["%s"],"write":["%s"]}`, allowed, allowed)
	if err := os.WriteFile(pol, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(script string) (string, string, error) {
		cmd := exec.Command(bin, "sh", "-c", script)
		cmd.Env = append(os.Environ(), "AKMESH_POLICY="+pol)
		var stdout, stderr strings.Builder
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	for i := 0; i < 20; i++ {
		out, errOut, _ := run("cat " + secret + " | head -1")
		if strings.Contains(out, "do not read me") {
			t.Fatalf("run %d: the pipeline read a forbidden file (out=%q)", i, out)
		}
		if !strings.Contains(strings.ToLower(errOut), "denied") {
			t.Fatalf("run %d: expected a denial, got stderr %q", i, errOut)
		}
	}
	if err := os.WriteFile(filepath.Join(allowed, "ok.txt"), []byte("fine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, err := run("cat " + filepath.Join(allowed, "ok.txt")); err != nil || out != "fine\n" {
		t.Fatalf("the allowed path must stay readable: out=%q err=%v", out, err)
	}

	// 2>/dev/null is in every other script.
	if out, errOut, err := run("echo a >/dev/null && echo b 2>/dev/null"); err != nil || out != "b\n" {
		t.Fatalf("/dev/null is not writable: out=%q stderr=%q err=%v", out, errOut, err)
	}

	// The mark of the launcher in a process nobody confined must not count.
	cmd := exec.Command(bin, "sh", "-c", "cat "+secret)
	cmd.Env = append(os.Environ(), "AKMESH_POLICY="+pol, "AKMESH_CONFINED="+pol)
	if out, err := cmd.CombinedOutput(); err == nil || strings.Contains(string(out), "do not read me") {
		t.Fatalf("a forged AKMESH_CONFINED turned the policy off: %q", out)
	}
	cmd.Env[len(cmd.Env)-1] = "AKMESH_CONFINED=1"
	cmd = &exec.Cmd{Path: cmd.Path, Args: cmd.Args, Env: cmd.Env}
	if out, err := cmd.CombinedOutput(); err == nil || strings.Contains(string(out), "do not read me") {
		t.Fatalf("AKMESH_CONFINED=1 turned the policy off: %q", out)
	}

	// A tighter policy set inside the first one holds as well.
	inner := filepath.Join(allowed, "inner.json")
	sub := filepath.Join(allowed, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inner, []byte(fmt.Sprintf(`{"version":1,"read":["%s"]}`, sub)), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, err := run("AKMESH_POLICY=" + inner + " " + bin + " sh -c 'cat " + filepath.Join(allowed, "ok.txt") + "'"); err == nil || out != "" {
		t.Fatalf("the inner policy is not enforced: out=%q err=%v", out, err)
	}
}
