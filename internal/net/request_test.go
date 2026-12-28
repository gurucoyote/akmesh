package net

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCurlRequestOnTheWire pins what curl 8.5 sends for the same arguments; each
// of these was silently sent as something else.
func TestCurlRequestOnTheWire(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			r.ParseMultipartForm(1 << 20)
			fmt.Fprintf(w, "file=%s field=%s", r.MultipartForm.File["f"][0].Filename, r.FormValue("g"))
			return
		}
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %s ct=%q x=%v ua=%q accept=%q body=%q", r.Method, r.URL.Path,
			r.Header.Get("Content-Type"), r.Header["X-A"], r.Header.Get("User-Agent"), r.Header.Get("Accept"), body)
		if r.Host == "name.test" {
			fmt.Fprint(w, " host")
		}
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "d.txt")
	if err := os.WriteFile(file, []byte("l1\nl2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const form = `ct="application/x-www-form-urlencoded"`
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-d", "@" + file}, `POST / ` + form + ` x=[] ua="A" accept="*/*" body="l1l2"`},
		{[]string{"--data-binary", "@" + file}, `POST / ` + form + ` x=[] ua="A" accept="*/*" body="l1\nl2\n"`},
		{[]string{"--data-raw", "a=1", "--data-raw", "@b"}, `POST / ` + form + ` x=[] ua="A" accept="*/*" body="a=1&@b"`},
		{[]string{"-T", file}, `PUT /d.txt ct="" x=[] ua="A" accept="*/*" body="l1\nl2\n"`},
		{[]string{"-H", "X-A: 1", "-H", "x-a: 2"}, `GET / ct="" x=[1 2] ua="A" accept="*/*" body=""`},
		{[]string{"-H", "User-Agent: B", "-H", "Accept:"}, `GET / ct="" x=[] ua="B" accept="" body=""`},
		{[]string{"-H", "User-Agent:"}, `GET / ct="" x=[] ua="" accept="*/*" body=""`},
		{[]string{"-H", "Host: name.test"}, `GET / ct="" x=[] ua="A" accept="*/*" body="" host`},
		{[]string{"-F", "f=@" + file, "-F", "g=<" + file}, "file=d.txt field=l1\nl2\n"},
	} {
		out, code := capture(t, runCurl, append([]string{"-s", "-A", "A", server.URL + "/"}, c.args...))
		if code != 0 || out != c.want {
			t.Errorf("%v: exit %d\n got %s\nwant %s", c.args, code, out, c.want)
		}
	}
}
