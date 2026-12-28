package net

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCookieFileIsReadNotRewritten: -b FILE only reads, with every attribute.
func TestCookieFileIsReadNotRewritten(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.Header.Get("Cookie"))
	}))
	defer server.Close()
	content := "# Netscape HTTP Cookie File\n" +
		"#HttpOnly_127.0.0.1\tFALSE\t/\tFALSE\t0\tsession\tS\n" +
		"127.0.0.1\tFALSE\t/\tFALSE\t100\texpired\tE\n" +
		"127.0.0.1\tFALSE\t/admin\tFALSE\t0\tadmin\tA\n" +
		"other.example\tFALSE\t/\tFALSE\t4000000000\tkeep\tK\n"
	file := filepath.Join(t.TempDir(), "cookies.txt")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _ := capture(t, runCurl, []string{"-s", "-b", file, server.URL})
	if out != "session=S" {
		t.Errorf("sent %q, want session=S", out)
	}
	if after, _ := os.ReadFile(file); string(after) != content {
		t.Errorf("-b changed the file:\n%s", after)
	}

	// With -c the other host's cookie survives, the expired one does not.
	if _, code := capture(t, runCurl, []string{"-s", "-b", file, "-c", file, server.URL}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	after, _ := os.ReadFile(file)
	for _, line := range []string{"#HttpOnly_127.0.0.1\tFALSE\t/\tFALSE\t0\tsession\tS\n", "other.example\tFALSE\t/\tFALSE\t4000000000\tkeep\tK\n", "\t/admin\t"} {
		if !strings.Contains(string(after), line) {
			t.Errorf("%q is gone from the jar:\n%s", line, after)
		}
	}
	if strings.Contains(string(after), "expired") {
		t.Errorf("the expired cookie was kept:\n%s", after)
	}
}

// TestCookieJarKeepsAttributes: what the server said about a cookie has to be in
// the file, and a cookie for a foreign domain must not get there.
func TestCookieJarKeepsAttributes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "a=1; Path=/x; Secure; HttpOnly")
		w.Header().Add("Set-Cookie", "evil=1; Domain=bank.example")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	jar := filepath.Join(t.TempDir(), "jar")
	capture(t, runCurl, []string{"-sf", "-c", jar, server.URL})
	data, _ := os.ReadFile(jar)
	if !strings.Contains(string(data), "#HttpOnly_127.0.0.1\tFALSE\t/x\tTRUE\t0\ta\t1\n") {
		t.Errorf("attributes lost: %q", data)
	}
	if strings.Contains(string(data), "evil") {
		t.Errorf("foreign cookie stored: %q", data)
	}
}

// TestCookieStringIsSentAsTyped: "a=1; b=2" is the form everybody writes.
func TestCookieStringIsSentAsTyped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.Header.Get("Cookie"))
	}))
	defer server.Close()
	if out, _ := capture(t, runCurl, []string{"-s", "-b", "a=1; b=2", server.URL}); out != "a=1; b=2" {
		t.Errorf("sent %q", out)
	}
}
