package nl

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// TestMatchesGNU: the values are the output of GNU nl 9.4.
func TestMatchesGNU(t *testing.T) {
	name := t.TempDir() + "/f"
	if err := os.WriteFile(name, []byte("x\ny"), 0o644); err != nil {
		t.Fatal(err)
	}
	const pages = "\\:\\:\\:\nh\n\\:\\:\nb\n\\:\nf\n\\:\\:\nb2\n"
	cases := []struct {
		args     []string
		in, want string
	}{
		// numbers go on in the next file, a missing final newline is added
		{[]string{"-w1", "-s ", name, name}, "", "1 x\n2 y\n3 x\n4 y\n"},
		// the sections: three delimiters header, two body, one footer
		{[]string{"-w1", "-s ", "-ha", "-fn"}, pages, "\n1 h\n\n1 b\n\n  f\n\n1 b2\n"},
		{[]string{"-w1", "-s ", "-p"}, pages, "\n  h\n\n1 b\n\n  f\n\n2 b2\n"},
		{[]string{"-w1", "-s ", "-ba", "-l2"}, "a\n\n\nb\n\nc\n", "1 a\n  \n2 \n3 b\n  \n4 c\n"},
		{[]string{"-w2", "-s::"}, "a\n\n", " 1::a\n    \n"},
		{[]string{"-w3", "-nrz", "-v-2"}, "a\n", "-02\ta\n"},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		if code := Run(c.args, strings.NewReader(c.in), &out, &errOut); code != 0 || out.String() != c.want {
			t.Errorf("nl %q = %d, %q, %s; want %q", c.args, code, out.String(), errOut.String(), c.want)
		}
	}
	var out, errOut strings.Builder
	if code := Run([]string{t.TempDir()}, nil, &out, &errOut); code != 1 || errOut.Len() == 0 {
		t.Errorf("directory: exit %d, %q", code, errOut.String())
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left") }

// TestWriteErrorFails: output that is lost must not end with status 0.
func TestWriteErrorFails(t *testing.T) {
	var errOut strings.Builder
	if code := Run(nil, strings.NewReader("a\n"), fullDisk{}, &errOut); code != 1 || errOut.Len() == 0 {
		t.Fatalf("exit %d, %q", code, errOut.String())
	}
}
