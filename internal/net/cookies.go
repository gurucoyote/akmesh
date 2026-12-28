//go:build !nonet

package net

import (
	"bufio"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// cookieStore is the jar plus the attributes a cookies.txt needs. The standard
// jar only gives back name and value, so a file written from it alone would lose
// Secure, the path, the expiry and every cookie of another host.
type cookieStore struct {
	http.CookieJar
	mu      sync.Mutex
	entries []cookieEntry
}

type cookieEntry struct {
	domain     string
	subdomains bool
	path       string
	secure     bool
	httpOnly   bool
	expires    int64 // 0 is a session cookie
	name       string
	value      string
}

// SetCookies is what the client calls for every Set-Cookie it receives.
func (s *cookieStore) SetCookies(u *url.URL, cookies []*http.Cookie) {
	s.CookieJar.SetCookies(u, cookies)
	for _, c := range cookies {
		e := cookieEntry{
			domain: strings.ToLower(u.Hostname()), path: c.Path,
			secure: c.Secure, httpOnly: c.HttpOnly, name: c.Name, value: c.Value,
		}
		if d := strings.ToLower(strings.TrimPrefix(c.Domain, ".")); d != "" {
			if d != e.domain && !strings.HasSuffix(e.domain, "."+d) {
				continue // a host may not set a cookie for somebody else
			}
			e.domain, e.subdomains = "."+d, true
		}
		if !strings.HasPrefix(e.path, "/") {
			e.path = path.Dir("/" + strings.TrimPrefix(u.Path, "/"))
		}
		switch {
		case c.MaxAge > 0:
			e.expires = time.Now().Unix() + int64(c.MaxAge)
		case c.MaxAge < 0:
			e.expires = 1
		case !c.Expires.IsZero():
			e.expires = max(c.Expires.Unix(), 1)
		}
		s.remember(e)
	}
}

// remember replaces the entry of the same name, and drops it when it expired.
func (s *cookieStore) remember(e cookieEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = slices.DeleteFunc(s.entries, func(o cookieEntry) bool {
		return o.domain == e.domain && o.path == e.path && o.name == e.name
	})
	if e.expires == 0 || e.expires > time.Now().Unix() {
		s.entries = append(s.entries, e)
	}
}

// load reads a Netscape style cookies.txt.
func (s *cookieStore) load(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		// The marker makes the line look like a comment; it is not one.
		line, httpOnly := strings.CutPrefix(strings.TrimRight(scanner.Text(), "\r"), "#HttpOnly_")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 7 {
			continue
		}
		expires, err := strconv.ParseInt(fields[4], 10, 64)
		if err != nil {
			continue
		}
		e := cookieEntry{
			domain: fields[0], subdomains: strings.EqualFold(fields[1], "TRUE"), path: fields[2],
			secure: strings.EqualFold(fields[3], "TRUE"), httpOnly: httpOnly,
			expires: expires, name: fields[5], value: fields[6],
		}
		s.remember(e)
		host := strings.TrimPrefix(e.domain, ".")
		c := &http.Cookie{Name: e.name, Value: e.value, Path: e.path, Secure: e.secure, HttpOnly: e.httpOnly}
		if e.subdomains {
			c.Domain = host
		}
		if e.expires != 0 {
			c.Expires = time.Unix(e.expires, 0)
		}
		s.CookieJar.SetCookies(&url.URL{Scheme: "https", Host: host, Path: e.path}, []*http.Cookie{c})
	}
	return scanner.Err()
}

// save writes everything the store knows, in the format load reads.
func (s *cookieStore) save(file string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	flag := func(b bool) string { return strings.ToUpper(strconv.FormatBool(b)) }
	var b strings.Builder
	b.WriteString("# Netscape HTTP Cookie File\n\n")
	for _, e := range s.entries {
		if e.httpOnly {
			b.WriteString("#HttpOnly_")
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			e.domain, flag(e.subdomains), e.path, flag(e.secure), e.expires, e.name, e.value)
	}
	return os.WriteFile(file, []byte(b.String()), 0o600)
}

// openCookies builds the store for one command and reads the -b files into it.
func openCookies(opts netOptions, stderr *os.File) *cookieStore {
	jar := newCookieJar()
	if jar == nil {
		if len(opts.CookieFiles) > 0 || opts.JarFile != "" {
			fmt.Fprintln(stderr, "curl: cookie files are not supported in this build")
		}
		return nil
	}
	store := &cookieStore{CookieJar: jar}
	for _, file := range opts.CookieFiles {
		// curl starts empty when the file is not there yet.
		if err := store.load(file); err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(stderr, "cookie file: %v\n", err)
		}
	}
	return store
}
