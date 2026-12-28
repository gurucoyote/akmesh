package net

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/akmesh/internal/policy"
)

// TestRedirectDropsCredentials: another port is another origin. net/http keeps
// the Authorization header there and adds a Referer with the full query.
func TestRedirectDropsCredentials(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "auth=%q referer=%q", r.Header.Get("Authorization"), r.Header.Get("Referer"))
	}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/same" {
			fmt.Fprintf(w, "auth=%q", r.Header.Get("Authorization"))
			return
		}
		to := other.URL
		if r.URL.Path == "/stay" {
			to = "/same"
		}
		http.Redirect(w, r, to, http.StatusFound)
	}))
	defer first.Close()

	out, _ := capture(t, runCurl, []string{"-sL", "-u", "u:p", first.URL + "/away?token=x"})
	if out != `auth="" referer=""` {
		t.Errorf("other origin saw %s", out)
	}
	out, _ = capture(t, runCurl, []string{"-sL", "-u", "u:p", first.URL + "/stay"})
	if out != `auth="Basic dTpw"` {
		t.Errorf("same origin saw %s", out)
	}
}

// TestMaxRedirsCountsAsCurl: N redirects are followed, the next one is exit 47.
func TestMaxRedirsCountsAsCurl(t *testing.T) {
	server := newTestServer(t)
	defer server.Close()
	for limit, want := range map[string]int{"0": exitTooManyRed, "1": 0, "-1": 0} {
		if _, code := capture(t, runCurl, []string{"-sL", "--max-redirs", limit, server.URL + "/redirect"}); code != want {
			t.Errorf("--max-redirs %s: exit %d, want %d", limit, code, want)
		}
	}
}

// TestPolicyHoldsForEveryHop: an allowed host must not be a way to a forbidden
// one, neither by redirect nor by --resolve or --proxy. A policy holds for a
// whole process and for good, so curl runs in a child: this test binary again.
func TestPolicyHoldsForEveryHop(t *testing.T) {
	const argsEnv = "AKMESH_TEST_CURL_ARGS"
	if args := os.Getenv(argsEnv); args != "" {
		os.Exit(runCurl(strings.Fields(args), os.Stdin, os.Stdout, os.Stderr))
	}
	if ok, why := policy.Supported(); !ok {
		t.Skip(why)
	}
	hits := 0
	forbidden := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer forbidden.Close()
	allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, forbidden.URL, http.StatusFound)
		}
	}))
	defer allowed.Close()

	file := filepath.Join(t.TempDir(), "policy.json")
	rules := fmt.Sprintf(`{"version":1,"read":["/"],"network":["%s","name.test"]}`, strings.TrimPrefix(allowed.URL, "http://"))
	if err := os.WriteFile(file, []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	port := forbidden.URL[strings.LastIndex(forbidden.URL, ":")+1:]
	for args, wantOK := range map[string]bool{
		"-sS " + allowed.URL:            true,
		"-sSL " + allowed.URL + "/away": false,
		"-sS --resolve name.test:" + port + ":127.0.0.1 http://name.test:" + port: false,
		"-sS --proxy " + forbidden.URL + " http://name.test/":                     false,
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPolicyHoldsForEveryHop$")
		cmd.Env = append(os.Environ(), "AKMESH_POLICY="+file, argsEnv+"="+args)
		out, err := cmd.CombinedOutput()
		if (err == nil) != wantOK || !wantOK && !strings.Contains(string(out), "policy") {
			t.Errorf("curl %s: %v, output %q", args, err, out)
		}
	}
	if hits != 0 {
		t.Errorf("the forbidden host saw %d requests", hits)
	}
}
