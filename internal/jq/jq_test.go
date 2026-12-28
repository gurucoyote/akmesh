package jq

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// captureIn runs a command with the given stdin text and returns stdout plus
// the exit code.
func captureIn(t *testing.T, fn func([]string, *os.File, *os.File, *os.File) int, args []string, input string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "stdin")
	if err := os.WriteFile(in, []byte(input), 0o600); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	stdin, err := os.Open(in)
	if err != nil {
		t.Fatalf("open stdin: %v", err)
	}
	defer stdin.Close()
	out, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatalf("create stdout: %v", err)
	}
	defer out.Close()
	errFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatalf("create stderr: %v", err)
	}
	defer errFile.Close()
	code := fn(args, stdin, out, errFile)
	if _, err := out.Seek(0, 0); err != nil {
		t.Fatalf("seek: %v", err)
	}
	data, err := io.ReadAll(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data), code
}

// TestJqBasics covers the filters that show up in every pipeline.
func TestJqBasics(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		input string
		want  string
	}{
		{"field", []string{".a"}, `{"a":1}`, "1\n"},
		{"nested", []string{".a.b"}, `{"a":{"b":"tief"}}`, "\"tief\"\n"},
		{"array", []string{".a[]"}, `{"a":[1,2]}`, "1\n2\n"},
		{"object", []string{".a"}, `{"a":{"x":1}}`, "{\n  \"x\": 1\n}\n"},
		{"compact", []string{"-c", ".a"}, `{"a":{"x":1,"y":2}}`, `{"x":1,"y":2}` + "\n"},
		{"raw", []string{"-r", ".a"}, `{"a":"ohne Anfuehrungszeichen"}`, "ohne Anfuehrungszeichen\n"},
		{"raw-plus", []string{"-rc", ".a"}, `{"a":"x"}`, "x\n"},
		{"slurp", []string{"-s", "length"}, `1 2 3`, "3\n"},
		{"multi-document", []string{".a"}, `{"a":1}{"a":2}`, "1\n2\n"},
		{"null-input", []string{"-n", `{"x":1}`}, "", "{\n  \"x\": 1\n}\n"},
		{"select", []string{`.[] | select(. > 1)`}, `[1,2,3]`, "2\n3\n"},
		{"map", []string{"map(. * 2)"}, `[1,2]`, "[\n  2,\n  4\n]\n"},
		{"len", []string{`length`}, `[1,2,3]`, "3\n"},
	}
	for _, c := range cases {
		got, code := captureIn(t, Run, c.args, c.input)
		if code != 0 {
			t.Fatalf("%s: exit %d, output %q", c.name, code, got)
		}
		if got != c.want {
			t.Fatalf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestJqVariables checks --arg, --argjson and --slurpfile, which is how a script
// avoids building a filter by string concatenation.
func TestJqVariables(t *testing.T) {
	got, _ := captureIn(t, Run, []string{"-r", "--arg", "name", "Martin", ".x + $name"}, `{"x":"Hallo "}`)
	if got != "Hallo Martin\n" {
		t.Fatalf("--arg gave %q", got)
	}
	got, _ = captureIn(t, Run, []string{"--argjson", "n", "5", ".a + $n"}, `{"a":2}`)
	if got != "7\n" {
		t.Fatalf("--argjson gave %q", got)
	}

	dir := t.TempDir()
	extra := filepath.Join(dir, "extra.json")
	if err := os.WriteFile(extra, []byte(`{"b":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ = captureIn(t, Run, []string{"-c", "--slurpfile", "e", extra, ".a + ($e[0].b)"}, `{"a":1}`)
	if got != "3\n" {
		t.Fatalf("--slurpfile gave %q", got)
	}
}

// TestJqExitStatus pins -e, because a script branching on jq relies on it.
func TestJqExitStatus(t *testing.T) {
	if _, code := captureIn(t, Run, []string{"-e", ".a"}, `{"a":true}`); code != 0 {
		t.Fatalf("truthy value gave %d, want 0", code)
	}
	if _, code := captureIn(t, Run, []string{"-e", ".a"}, `{"a":false}`); code != 1 {
		t.Fatalf("false gave %d, want 1", code)
	}
	if _, code := captureIn(t, Run, []string{"-e", ".a"}, `{"a":null}`); code != 1 {
		t.Fatalf("null gave %d, want 1", code)
	}
	if _, code := captureIn(t, Run, []string{"-e", "empty"}, `{"a":1}`); code != 4 {
		t.Fatalf("no output gave %d, want 4", code)
	}
}

// TestJqRawInput checks -R and -R -s, the usual way to treat text as lines.
func TestJqRawInput(t *testing.T) {
	got, _ := captureIn(t, Run, []string{"-R", "-r", ". + \"!\""}, "eins\nzwei\n")
	if got != "eins!\nzwei!\n" {
		t.Fatalf("-R gave %q", got)
	}
	got, _ = captureIn(t, Run, []string{"-R", "-s", "-r", "split(\"\\n\") | length"}, "a\nb\nc\n")
	if got != "4\n" {
		t.Fatalf("-R -s gave %q (three lines plus the trailing empty one)", got)
	}
}

// TestJqErrors checks that a broken filter and broken input fail loudly with
// different codes.
func TestJqErrors(t *testing.T) {
	if _, code := captureIn(t, Run, []string{".a |"}, `{"a":1}`); code != jqExitCompile {
		t.Fatalf("broken filter gave %d, want %d", code, jqExitCompile)
	}
	if _, code := captureIn(t, Run, []string{".a"}, `{"a":}`); code != 2 {
		t.Fatalf("broken input gave %d, want 2", code)
	}
	if _, code := captureIn(t, Run, []string{"-Z"}, `{}`); code != 2 {
		t.Fatalf("unknown flag gave %d, want 2", code)
	}
}

// TestJqFiles checks reading from a named file instead of stdin.
func TestJqFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "in.json")
	if err := os.WriteFile(path, []byte(`{"a":[1,2]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, code := captureIn(t, Run, []string{"-c", ".a", path}, "")
	if code != 0 || got != "[1,2]\n" {
		t.Fatalf("file input gave %q, exit %d", got, code)
	}
	got, _ = captureIn(t, Run, []string{"-c", ".a"}, `{"a":[]}`)
	if !strings.Contains(got, "[]") {
		t.Fatalf("empty array gave %q", got)
	}
}

// TestJqInputs: what reaches the filter, and what a failing input costs. The
// expected values are jq 1.7's.
func TestJqInputs(t *testing.T) {
	dir := t.TempDir()
	file := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	two := file("two", "{\"a\":1}\n{\"a\":2}\n")
	missing := filepath.Join(dir, "missing")
	long := strings.Repeat("x", 9<<20)
	for _, c := range []struct {
		name  string
		args  []string
		input string
		want  string
		code  int
	}{
		{"numbers as written", []string{"-c", "."}, `[12345678901234567890,1.10,1e1000]`, "[12345678901234567890,1.10,1e1000]\n", 0},
		{"argjson number", []string{"-n", "--argjson", "x", "9007199254740993", "$x"}, "", "9007199254740993\n", 0},
		{"raw keeps CR", []string{"-R", "."}, "x\r\ny", "\"x\\r\"\n\"y\"\n", 0},
		{"raw without input", []string{"-R", "."}, "", "", 0},
		{"raw long line", []string{"-R", "length"}, long, "9437184\n", 0},
		{"error costs one input", []string{".+1"}, `1 "x" 3`, "2\n4\n", 5},
		{"values before broken JSON", []string{"."}, "1 2 {bad", "1\n2\n", 2},
		{"missing file", []string{"-c", ".", missing, two}, "", "{\"a\":1}\n{\"a\":2}\n", 2},
		{"file before -f", []string{two, "-f", file("p.jq", ".a")}, "", "1\n2\n", 0},
		{"inputs", []string{"-nc", "[inputs.a]", two}, "", "[1,2]\n", 0},
		{"input", []string{"-c", "[.a,input.a]", two}, "", "[1,2]\n", 0},
		{"halt", []string{"-n", "1,halt,2"}, "", "1\n", 0},
		{"halt_error", []string{"-n", `"x"|halt_error(3)`}, "", "", 3},
	} {
		if got, code := captureIn(t, Run, c.args, c.input); got != c.want || code != c.code {
			t.Errorf("%s: code %d, %.80q, want %d, %.80q", c.name, code, got, c.code, c.want)
		}
	}
	t.Setenv("AKMESH_JQ_TEST", "da")
	if got, _ := captureIn(t, Run, []string{"-n", "env.AKMESH_JQ_TEST, $ENV.AKMESH_JQ_TEST"}, ""); got != "\"da\"\n\"da\"\n" {
		t.Errorf("env: %q", got)
	}
}

// TestJqStreams: a value is answered when it arrives, not at the end of input.
func TestJqStreams(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int)
	go func() { done <- Run([]string{"-c", "."}, inR, outW, os.Stderr) }()
	inW.WriteString("{\"a\":1}\n")
	outR.SetReadDeadline(time.Now().Add(10 * time.Second))
	line, err := bufio.NewReader(outR).ReadString('\n')
	if err != nil || line != "{\"a\":1}\n" {
		t.Errorf("before the end of input: %q, %v", line, err)
	}
	inW.Close()
	go io.Copy(io.Discard, outR)
	<-done
}
