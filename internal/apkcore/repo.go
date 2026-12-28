package apkcore

import (
	"crypto/sha1"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Client fetches indexes and packages. Local directories and http(s) URLs are
// both repositories; anything else is refused instead of guessed at.
type Client struct {
	Arch   string
	Keys   []*Key
	HTTP   *http.Client
	Cache  string   // directory for downloaded indexes, empty means no cache
	Fresh  bool     // ask the repository even when the cache has an index ("apk update")
	Repos  []string // repositories from -X or the repositories file
	Parser *Version
}

// Version matches apk's package name pattern, kept as a value so a caller can
// adjust it; the default accepts what Alpine ships.
type Version struct{}

// NewClient returns a client with a 30 second timeout.
func NewClient(arch string, keys []*Key, cache string) *Client {
	return &Client{
		Arch:  arch,
		Keys:  keys,
		Cache: cache,
		// A fixed 30 s total timeout cut big packages off (measured: build-base
		// stopped at package 16/24 with "context deadline exceeded"). Dial and
		// header timeouts stay short; the body may take minutes.
		HTTP: &http.Client{
			Timeout: 10 * time.Minute,
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
				ResponseHeaderTimeout: 60 * time.Second,
			},
		},
	}
}

// NormalizeRepo trims a trailing slash and checks the scheme.
func NormalizeRepo(repo string) (string, error) {
	repo = strings.TrimSuffix(strings.TrimSpace(repo), "/")
	if repo == "" {
		return "", fmt.Errorf("empty repository")
	}
	if strings.Contains(repo, "://") && !strings.HasPrefix(repo, "http://") && !strings.HasPrefix(repo, "https://") {
		return "", fmt.Errorf("unsupported repository %q", repo)
	}
	return repo, nil
}

// Index fetches and parses one repository's APKINDEX for the client's arch.
func (c *Client) Index(repo string) (*Index, error) {
	repo, err := NormalizeRepo(repo)
	if err != nil {
		return nil, err
	}
	url := repo + "/" + c.Arch + "/APKINDEX.tar.gz"
	cachePath := c.cacheName(url, "index")
	if cachePath != "" && !c.Fresh {
		// A copy that does not verify any more is no reason to fail: ask again.
		if data, err := os.ReadFile(cachePath); err == nil {
			if idx, err := ParseIndex(data, repo, c.Keys); err == nil {
				return idx, nil
			}
		}
	}
	data, err := c.get(url)
	if err != nil {
		return nil, err
	}
	idx, err := ParseIndex(data, repo, c.Keys)
	if err != nil {
		return nil, err
	}
	if cachePath != "" {
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err == nil {
			_ = writeFileAtomic(cachePath, data, 0o644)
		}
	}
	return idx, nil
}

// PackageData fetches the .apk of one package and checks its Q1 hash.
func (c *Client) PackageData(p *Package) ([]byte, error) {
	url := p.RepoName + "/" + c.Arch + "/" + p.FullName() + ".apk"
	return c.fetchVerified(url, func(data []byte) error {
		return VerifyPackage(data, p, c.Keys...)
	})
}

// fetchVerified reads a package and checks it. A repository that has just
// published moves the index before the copies behind the CDN move, so a client
// can read a new index with an old .apk for a few minutes. One more fetch with
// a cache-busting query tells a stale edge copy from a real mismatch
// (acmesh-ld2p); a local file gets no second chance, because there is no CDN.
func (c *Client) fetchVerified(url string, verify func([]byte) error) ([]byte, error) {
	data, err := c.get(url)
	if err != nil {
		return nil, err
	}
	if err := verify(data); err != nil {
		if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
			again, ferr := c.fetchHTTP(url + "?cachebust=" + strconv.FormatInt(time.Now().UnixNano(), 36))
			if ferr == nil && verify(again) == nil {
				return again, nil
			}
		}
		return nil, err
	}
	return data, nil
}

// get reads a URL or a file.
func (c *Client) get(url string) ([]byte, error) {
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		return c.fetchHTTP(url)
	}
	return os.ReadFile(url)
}

func (c *Client) fetchHTTP(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "akmesh/apk")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// cacheName turns an index URL into a stable cache file name. A local directory
// needs no copy; it would only hide what was added there since.
func (c *Client) cacheName(url, kind string) string {
	if c.Cache == "" || !strings.Contains(url, "://") {
		return ""
	}
	sum := sha1.Sum([]byte(url))
	return filepath.Join(c.Cache, fmt.Sprintf("%s-%x.tar.gz", kind, sum[:6]))
}
