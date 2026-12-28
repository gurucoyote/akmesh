package net

import (
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newOutputServer(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/dir/name.txt", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "0123456789") })
	mux.HandleFunc("/two", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "second") })
	mux.HandleFunc("/ranges", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "x.txt", time.Time{}, strings.NewReader("0123456789"))
	})
	mux.HandleFunc("/gz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		z := gzip.NewWriter(w)
		fmt.Fprint(z, "plain")
		z.Close()
	})
	mux.HandleFunc("/short", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10")
		fmt.Fprint(w, "abc")
	})
	mux.HandleFunc("/hang", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "abc")
		w.(http.Flusher).Flush()
		time.Sleep(time.Second)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// TestCurlOutputAndExitCodes compares with what curl 8.5 answers.
func TestCurlOutputAndExitCodes(t *testing.T) {
	u := newOutputServer(t).URL
	t.Chdir(t.TempDir())
	for _, c := range []struct {
		args []string
		out  string
		code int
	}{
		{[]string{"-sf", "-w", "%{http_code}", u + "/none"}, "404", 22},
		{[]string{"-s", "-m", "0.2", "-w", " %{http_code}", u + "/hang"}, "abc 200", 28},
		{[]string{"-s", "--fail-with-body", u + "/none"}, "404 page not found\n", 22},
		{[]string{"-s", u + "/short"}, "abc", 18},
		{[]string{"-s", "-o", "no/such/dir", u + "/two"}, "", 23},
		{[]string{"-s", "-O", u + "/"}, "", 23},
		{[]string{"-s", "--compressed", u + "/gz"}, "plain", 0},
		{[]string{"-s", u + "/dir/name.txt", u + "/two"}, "0123456789second", 0},
		{[]string{"-s", u + "/dir/name.txt", "-o", "a", "-O", u + "/two"}, "", 0},
		{[]string{"-sI", "-o", "head", "-w", "%{http_code}", u + "/two"}, "200", 0},
	} {
		out, code := capture(t, runCurl, c.args)
		if out != c.out || code != c.code {
			t.Errorf("%v: %q exit %d, want %q exit %d", c.args[:len(c.args)-1], out, code, c.out, c.code)
		}
	}
	for name, want := range map[string]string{"a": "0123456789", "two": "second"} {
		if got, _ := os.ReadFile(name); string(got) != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	if head, _ := os.ReadFile("head"); len(head) < 15 || string(head[:15]) != "HTTP/1.1 200 OK" {
		t.Errorf("-I -o wrote %q", head)
	}
	// Compressed content that nobody asked for stays as the server sent it.
	if out, _ := capture(t, runCurl, []string{"-s", u + "/gz"}); out == "plain" {
		t.Error("the file was unpacked without --compressed")
	}
}

// TestCurlUntrustedCertificate: 60 is the code scripts test for.
func TestCurlUntrustedCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	if _, code := capture(t, runCurl, []string{"-s", server.URL}); code != 60 {
		t.Errorf("exit %d, want 60", code)
	}
}

// TestWgetFiles: the file, the resumed file and the error answer.
func TestWgetFiles(t *testing.T) {
	u := newOutputServer(t).URL
	dir := t.TempDir()
	part := func(name string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte("01234"), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	for _, c := range []struct {
		file, url, want string
		code            int
	}{
		{part("ranges"), u + "/ranges", "0123456789", 0},
		{part("whole"), u + "/dir/name.txt", "0123456789", 0}, // no range support
		{part("error"), u + "/none", "01234", 8},
	} {
		// The second run finds a complete file and must leave it alone.
		for range 2 {
			if _, code := capture(t, runWget, []string{"-q", "-c", "-O", c.file, c.url}); code != c.code {
				t.Errorf("%s: exit %d, want %d", c.file, code, c.code)
			}
			if got, _ := os.ReadFile(c.file); string(got) != c.want {
				t.Errorf("%s holds %q, want %q", c.file, got, c.want)
			}
		}
	}
	if _, code := capture(t, runWget, []string{"--spider", u + "/none"}); code != 8 {
		t.Errorf("--spider on a 404: exit %d", code)
	}

	t.Chdir(dir)
	for range 2 {
		if out, code := capture(t, runWget, []string{"-q", u + "/dir/name.txt"}); out != "" || code != 0 {
			t.Errorf("without -O: stdout %q, exit %d", out, code)
		}
	}
	for _, name := range []string{"name.txt", "name.txt.1"} {
		if got, _ := os.ReadFile(name); string(got) != "0123456789" {
			t.Errorf("%s holds %q", name, got)
		}
	}
	capture(t, runWget, []string{"-q", "-O", "both", u + "/dir/name.txt", u + "/two"})
	if got, _ := os.ReadFile("both"); string(got) != "0123456789second" {
		t.Errorf("-O with two URLs holds %q", got)
	}
}

// TestWgetCredentialsInAnyOrder: --password before --user lost the password.
func TestWgetCredentialsInAnyOrder(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	out, _ := capture(t, runWget, []string{"-q", "-O", "-", "--password=p", "--user=u", server.URL + "/echo"})
	if want := "auth=Basic dTpw "; !strings.Contains(out, want) {
		t.Errorf("%q misses %q", out, want)
	}
}
