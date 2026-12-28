//go:build !windows

package login

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gurucoyote/akmesh/internal/userdb"
)

// TestSuAsksUnlessRootCalled: in a set-uid binary the effective id is root for
// everybody. Only the real id says who called, or su opens every account.
func TestSuAsksUnlessRootCalled(t *testing.T) {
	h := hashCases[0]
	_, exec, _ := fakeSystem(t, "root:x:0:0::/:/bin/sh\n")
	withShadow(t, "root:"+h.hash+"::::::\n")

	asUID(t, 1000)
	var out, errb bytes.Buffer
	if code := RunSu("su", nil, strings.NewReader("falsch\n"), &out, &errb); code == 0 || len(*exec) != 0 {
		t.Fatalf("a wrong password got a shell: exit %d, %v", code, *exec)
	}
	if code := RunSu("su", nil, strings.NewReader(h.password+"\n"), &out, &errb); code != 0 || len(*exec) != 1 {
		t.Fatalf("exit %d, %v: %s", code, *exec, errb.String())
	}
	asUID(t, 0)
	if code := RunSu("su", nil, strings.NewReader(""), &out, &errb); code != 0 || len(*exec) != 2 {
		t.Fatalf("root was asked: exit %d, %s", code, errb.String())
	}
}

// TestSuCall pins what the shell gets: its own "-c", the arguments behind the
// user, the caller's directory without "-" and the home with it.
func TestSuCall(t *testing.T) {
	home := t.TempDir()
	_, exec, env := fakeSystem(t, "martin:x:1000:1000::"+home+":/bin/sh\n")
	asUID(t, 0)
	for _, name := range []string{"HOME", "USER", "LOGNAME", "SHELL"} {
		t.Setenv(name, "caller")
	}
	here, _ := os.Getwd()
	for _, c := range []struct {
		args []string
		argv []string
		dir  string
	}{
		{[]string{"-c", "echo hi", "martin", "x"}, []string{"/bin/sh", "-c", "echo hi", "x"}, here},
		{[]string{"martin"}, []string{"/bin/sh"}, here},
		{[]string{"-", "martin", "-c", "id"}, []string{"-sh", "-c", "id"}, home},
	} {
		var out, errb bytes.Buffer
		if code := RunSu("su", c.args, strings.NewReader(""), &out, &errb); code != 0 {
			t.Fatalf("%q: exit %d: %s", c.args, code, errb.String())
		}
		if got := (*exec)[len(*exec)-1]; !slices.Equal(got, c.argv) {
			t.Errorf("%q: argv %q, want %q", c.args, got, c.argv)
		}
		if dir, _ := os.Getwd(); dir != c.dir {
			t.Errorf("%q: directory %q, want %q", c.args, dir, c.dir)
		}
		if !slices.Contains(*env, "HOME="+home) || !slices.Contains(*env, "USER=martin") {
			t.Errorf("%q: the environment is the caller's", c.args)
		}
	}
}

// TestGroupsOf: a session has the groups /etc/group gives the account.
func TestGroupsOf(t *testing.T) {
	old := userdb.GroupFile
	defer func() { userdb.GroupFile = old }()
	userdb.GroupFile = filepath.Join(t.TempDir(), "group")
	if err := os.WriteFile(userdb.GroupFile, []byte("martin:x:1000:martin\ndocker:x:989:a,martin\nother:x:7:a\nbroken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := groupsOf(Account{Name: "martin", GID: 1000}); !slices.Equal(got, []int{1000, 989}) {
		t.Fatalf("groups %v, want [1000 989]", got)
	}
}
