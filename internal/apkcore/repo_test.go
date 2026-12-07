package apkcore

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// A repository that has just published hands out a new index while the CDN
// still holds the old package. The client fetches once more, cache-busted, and
// only then decides (acmesh-ld2p).
func TestAFreshFetchResolvesAStaleEdgeCopy(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			_, _ = w.Write([]byte("stale"))
			return
		}
		if !strings.Contains(r.URL.RawQuery, "cachebust=") {
			t.Errorf("second request carries no cache buster: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte("fresh"))
	}))
	defer srv.Close()

	c := NewClient("x86_64", nil, "")
	verify := func(data []byte) error {
		if string(data) != "fresh" {
			return errors.New("checksum mismatch")
		}
		return nil
	}
	data, err := c.fetchVerified(srv.URL+"/x86_64/p-1.0-r0.apk", verify)
	if err != nil {
		t.Fatalf("fetchVerified: %v", err)
	}
	if string(data) != "fresh" {
		t.Fatalf("got %q, want the second answer", data)
	}
	if hits.Load() != 2 {
		t.Fatalf("%d requests, want exactly 2", hits.Load())
	}
}

// When both copies are wrong, the mismatch is reported and the second answer is
// not passed off as good.
func TestARealMismatchStillFails(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("broken"))
	}))
	defer srv.Close()

	c := NewClient("x86_64", nil, "")
	verify := func(data []byte) error { return errors.New("checksum mismatch") }
	if _, err := c.fetchVerified(srv.URL+"/x/y.apk", verify); err == nil {
		t.Fatal("a broken package was accepted")
	}
	if hits.Load() != 2 {
		t.Fatalf("%d requests, want 2 (one retry, then give up)", hits.Load())
	}
}

// A file on disk has no edge behind it: one read, one verdict.
func TestALocalFileIsNotFetchedTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.apk")
	if err := os.WriteFile(path, []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := NewClient("x86_64", nil, "")
	var calls int
	verify := func(data []byte) error {
		calls++
		return errors.New("checksum mismatch")
	}
	if _, err := c.fetchVerified(path, verify); err == nil {
		t.Fatal("a broken local package was accepted")
	}
	if calls != 1 {
		t.Fatalf("verify ran %d times on a local file, want 1", calls)
	}
}
