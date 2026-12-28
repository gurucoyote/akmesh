package net

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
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
// one, neither by redirect nor by --resolve or --proxy.
func TestPolicyHoldsForEveryHop(t *testing.T) {
	hits := 0
	forbidden := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer forbidden.Close()
	allowed := httptest.NewServer(http.RedirectHandler(forbidden.URL, http.StatusFound))
	defer allowed.Close()

	file := filepath.Join(t.TempDir(), "policy.json")
	rules := fmt.Sprintf(`{"version":1,"read":["/"],"network":["%s","name.test"]}`, strings.TrimPrefix(allowed.URL, "http://"))
	if err := os.WriteFile(file, []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	// AKMESH_CONFINED skips Landlock: only the host list is under test.
	t.Setenv("AKMESH_POLICY", file)
	t.Setenv("AKMESH_CONFINED", "1")
	if err := policy.InitFromEnv(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Unsetenv("AKMESH_POLICY")
		policy.InitFromEnv()
	}()

	port := forbidden.URL[strings.LastIndex(forbidden.URL, ":")+1:]
	for _, args := range [][]string{
		{"-sL", allowed.URL},
		{"-s", "--resolve", "name.test:" + port + ":127.0.0.1", "http://name.test:" + port},
		{"-s", "--proxy", forbidden.URL, "http://name.test/"},
	} {
		if _, code := capture(t, runCurl, args); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	if hits != 0 {
		t.Errorf("the forbidden host saw %d requests", hits)
	}
}
