package tools

import (
	"os"
	"path/filepath"
	"testing"
)

// TestYqKeepsValues: what goes through yq unchanged has to come out with the
// same value, in both formats.
func TestYqKeepsValues(t *testing.T) {
	const doc = "big: 12345678901234567890\nday: 2024-01-02\nhex: 0x10\ntext: \"1.10\"\nversion: 1.10\n"
	for _, c := range []struct{ name, filter, format, want string }{
		{"yaml", ".", "yaml", "big: 12345678901234567890\nday: \"2024-01-02\"\nhex: 16\ntext: \"1.10\"\nversion: 1.10\n"},
		{"json", ".", "json", `{"big":12345678901234567890,"day":"2024-01-02","hex":16,"text":"1.10","version":1.10}` + "\n"},
		{"computed", ".big+1, .version*2, .day[:4]", "yaml", "12345678901234567891\n2.2\n\"2024\"\n"},
	} {
		if got, code := captureIn(t, runYq, []string{"-o", c.format, c.filter}, doc); got != c.want || code != 0 {
			t.Errorf("%s: code %d\ngot  %q\nwant %q", c.name, code, got, c.want)
		}
	}
	if got, _ := captureIn(t, runYq, []string{"-o", "json", "."}, "a: <&>\nb: .inf\n"); got != `{"a":"<&>","b":1.7976931348623157e+308}`+"\n" {
		t.Errorf("json: %q", got)
	}
}

// TestYqKeepsDocumentsApart: a stream of documents stays one.
func TestYqKeepsDocumentsApart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f.yaml")
	const doc = "a: 1\n---\na: 2\n"
	if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := captureIn(t, runYq, []string{"-i", ".", file}, ""); code != 0 {
		t.Fatalf("code %d", code)
	}
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Errorf("got %q, want %q", got, doc)
	}
}

// TestYqInPlaceNeverEmptiesFile: a file of comments has no document.
func TestYqInPlaceNeverEmptiesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f.yaml")
	const doc = "# only a comment\n"
	if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, code := captureIn(t, runYq, []string{"-i", ".a = 1", file}, ""); code == 0 {
		t.Error("the change was lost with exit 0")
	}
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Errorf("got %q, want %q", got, doc)
	}
}
