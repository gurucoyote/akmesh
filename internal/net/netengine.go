//go:build !nonet

package net

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"

	"github.com/gurucoyote/akmesh/internal/policy"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/akmesh/internal/appname"
)

// Exit codes are curl's, because scripts check them.
const (
	exitOK         = 0
	exitResolve    = 6
	exitConnect    = 7
	exitPartial    = 18
	exitHTTPError  = 22
	exitWrite      = 23
	exitTimeout    = 28
	exitTLS        = 35
	exitTooManyRed = 47
	exitRecv       = 56
	exitPeerCert   = 60
)

// netOptions is the shared request description. curl and wget both fill it, so
// redirects, cookies, timeouts and error texts cannot drift apart.
type netOptions struct {
	Method    string
	URL       string
	Headers   []string
	Data      []string
	DataRaw   string
	Form      []string
	User      string
	UserAgent string
	Referer   string
	Head      bool
	Include   bool
	Silent    bool
	ShowError bool
	Fail      bool
	// FailWithBody goes with Fail and still writes the body.
	FailWithBody bool
	// HeadersToStderr is wget -S.
	HeadersToStderr bool
	// Append adds to Output: wget -O collects several URLs in one file.
	Append    bool
	Follow    bool
	MaxRedirs int
	Output    string
	Remote    bool
	// Outputs are curl's -o and -O in the order given: the first belongs to the
	// first URL, the second to the second, and the rest go to stdout.
	Outputs  []outputSpec
	Insecure bool
	Proxy    string
	MaxTime  time.Duration
	Connect  time.Duration
	Cookies  []string
	// CookieFiles are read (-b FILE), JarFile is written (-c FILE).
	CookieFiles []string
	JarFile     string
	// cookies outlives one request, so several URLs share what they were given.
	cookies     *cookieStore
	Range       string
	Upload      string
	AsGet       bool
	Verbose     bool
	Compress    bool
	Resume      bool
	WriteOut    string
	Front       string
	Impersonate string
	// Resolve maps "host:port" to the address to dial, so a name can be tested
	// without an /etc/hosts entry (curl --resolve).
	Resolve map[string]string
	// CAFile is --cacert: the roots to verify the server's chain against,
	// instead of the system's store.
	CAFile string
	// Parallel is -Z, ParallelMax is --parallel-max and Repeat is --repeat:
	// the flood mode, where the bodies go nowhere and the summary matters
	// (acmesh-730).
	Parallel    bool
	ParallelMax int
	Repeat      int
	// NoKeepalive sets Connection: close, so a flood measures new connections
	// instead of reuse.
	NoKeepalive bool
	// StatusSink, when set, receives the HTTP status of the one request this
	// options value describes. It exists for the parallel summary.
	StatusSink *int
}

type outputSpec struct {
	file   string
	remote bool
}

// defaultParallelMax is curl's own default for -Z.
const defaultParallelMax = 50

// The default User-Agent names this tool and says what it behaves like. It does
// not claim to be curl or wget: the version in a fake string is a lie a server
// can check, and the measured 503 on amazon.de was triggered by the literal
// "Go-http-client", not by the absence of a browser name (acmesh-ijz).
// The agent a request claims to come from. A var, not a const, because the name
// comes from appname.Name (set at link time). A server log then says bssdsh when
// the binary is called bssdsh.
var (
	agentCurl = appname.Name + "/0.1 (curl compatible)"
	agentWget = appname.Name + "/0.1 (wget compatible)"
)

func defaultUserAgent(front string) string {
	if front == "wget" {
		return agentWget
	}
	return agentCurl
}

// runNet performs the request and writes the result. The returned value is the
// process exit code.
func runNet(opts netOptions, stdin *os.File, stdout, stderr *os.File) int {
	if opts.URL == "" {
		fmt.Fprintln(stderr, "no URL given")
		return 2
	}
	if !strings.HasPrefix(opts.URL, "http://") && !strings.HasPrefix(opts.URL, "https://") {
		// Only http and https. file:// would be a way around the file policies
		// akmesh exists to enforce.
		fmt.Fprintf(stderr, "unsupported URL scheme in %q (only http and https)\n", opts.URL)
		return 3
	}
	// The policy decides which hosts may be reached, before a socket is opened.
	if u, err := url.Parse(opts.URL); err == nil {
		if err := checkURLHost(u); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
	}
	method := opts.Method
	if method == "" {
		method = http.MethodGet
		if len(opts.Data) > 0 || opts.DataRaw != "" || len(opts.Form) > 0 {
			method = http.MethodPost
		}
	}
	if opts.Head {
		method = http.MethodHead
	}
	if opts.Upload != "" {
		if method == http.MethodGet {
			method = http.MethodPut
		}
	}

	body, contentType, err := buildBody(opts)
	if err != nil {
		fmt.Fprintf(stderr, "body: %v\n", err)
		return 2
	}

	requestURL := opts.URL
	if opts.AsGet && len(body) > 0 {
		sep := "?"
		if strings.Contains(requestURL, "?") {
			sep = "&"
		}
		requestURL += sep + string(body)
		body = nil
		contentType = ""
	}

	if opts.cookies == nil {
		opts.cookies = openCookies(opts, stderr)
	}
	if opts.JarFile != "" && opts.cookies != nil {
		// Also after a failed request: a login page may answer 401 and still
		// hand out the session.
		defer func() {
			if err := opts.cookies.save(opts.JarFile); err != nil {
				fmt.Fprintf(stderr, "cookie jar: %v\n", err)
			}
		}()
	}
	name, err := outputName(opts)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitWrite
	}

	client, err := buildClient(opts, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return exitConnect
	}

	req, err := http.NewRequest(method, requestURL, bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}
	if opts.Upload != "" && (req.URL.Path == "" || strings.HasSuffix(req.URL.Path, "/")) {
		// curl: a URL that ends in a directory gets the local file name.
		req.URL = req.URL.JoinPath(url.PathEscape(filepath.Base(opts.Upload)))
	}
	if contentType != "" && !opts.AsGet {
		req.Header.Set("Content-Type", contentType)
	}
	if opts.UserAgent != "" {
		req.Header.Set("User-Agent", opts.UserAgent)
	} else if agent := defaultUserAgent(opts.Front); agent != "" {
		// Without this Go announces "Go-http-client/2.0", and a measured
		// request to amazon.de was answered with 503 for exactly that string
		// while every other agent got the page (acmesh-ijz).
		req.Header.Set("User-Agent", agent)
	}
	// curl and wget both send it; a missing Accept is its own signal.
	req.Header.Set("Accept", "*/*")
	if opts.Referer != "" {
		req.Header.Set("Referer", opts.Referer)
	}
	if opts.User != "" {
		user, pass, _ := strings.Cut(opts.User, ":")
		req.SetBasicAuth(user, pass)
	}
	if len(opts.Cookies) > 0 {
		// As typed: "a=1; b=2" is two cookies, and none of them go into the jar.
		req.Header.Set("Cookie", strings.Join(opts.Cookies, "; "))
	}
	if opts.Range != "" {
		r := opts.Range
		if !strings.Contains(r, "-") {
			r = r + "-"
		}
		req.Header.Set("Range", "bytes="+r)
	}
	var resumeFrom int64
	if opts.Resume && name != "" {
		if info, err := os.Stat(name); err == nil && info.Size() > 0 {
			resumeFrom = info.Size()
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeFrom))
		}
	}
	// Last, because -H wins over every default; the first use of a name replaces
	// it, a repeated one adds a line.
	replaced := map[string]bool{}
	for _, h := range opts.Headers {
		name, value, ok := strings.Cut(h, ":")
		if !ok {
			fmt.Fprintf(stderr, "bad header %q, want \"Name: value\"\n", h)
			return 2
		}
		name, value = http.CanonicalHeaderKey(strings.TrimSpace(name)), strings.TrimSpace(value)
		if name == "Host" {
			// net/http takes the name from here and ignores the header.
			req.Host = value
			continue
		}
		if !replaced[name] {
			replaced[name] = true
			req.Header.Del(name)
		}
		if value != "" {
			req.Header.Add(name, value)
		} else if name == "User-Agent" {
			// "Name:" removes a header; without an entry net/http sends its own.
			req.Header.Set(name, "")
		}
	}
	if opts.NoKeepalive {
		req.Close = true
	}
	if opts.Verbose {
		fmt.Fprintf(stderr, "> %s %s\n", method, requestURL)
		for name, values := range req.Header {
			for _, v := range values {
				fmt.Fprintf(stderr, "> %s: %s\n", name, v)
			}
		}
	}

	start := time.Now()
	vars := writeOutVars{url: requestURL}
	if opts.WriteOut != "" {
		// -w writes to stdout even when -o sent the body to a file, -s does not
		// mute it (acmesh-ly7), and a failed request prints it too: code 000 is
		// how a script sees that nobody answered.
		defer func() {
			vars.took = time.Since(start)
			fmt.Fprint(stdout, expandWriteOut(opts.WriteOut, vars, stderr))
		}()
	}
	say := func(format string, args ...any) {
		if !opts.Silent || opts.ShowError {
			fmt.Fprintf(stderr, format+"\n", args...)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return reportNetError(err, opts, stderr, start)
	}
	defer resp.Body.Close()
	vars.code = resp.StatusCode
	vars.kind = resp.Header.Get("Content-Type")
	if resp.Request != nil && resp.Request.URL != nil {
		vars.url = resp.Request.URL.String()
	}
	if opts.StatusSink != nil {
		*opts.StatusSink = resp.StatusCode
	}

	if opts.Verbose {
		fmt.Fprintf(stderr, "< %s\n", resp.Status)
		for name, values := range resp.Header {
			for _, v := range values {
				fmt.Fprintf(stderr, "< %s: %s\n", name, v)
			}
		}
	}
	if opts.HeadersToStderr {
		writeResponseHead(stderr, resp)
	}

	failed := opts.Fail && resp.StatusCode >= 400
	if resumeFrom > 0 && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		// Nothing after the last byte we have: the file is already complete.
		return exitOK
	}
	if failed {
		say("HTTP error %d for %s", resp.StatusCode, requestURL)
		if !opts.FailWithBody && !opts.Include {
			return exitHTTPError
		}
	}

	// Only a 206 continues the file; a server without ranges sends all of it.
	appending := opts.Append || resumeFrom > 0 && resp.StatusCode == http.StatusPartialContent
	target, err := openOutput(name, appending, stdout)
	if err != nil {
		say("%v", err)
		return exitWrite
	}
	if opts.Include {
		// -i must look like curl's own output: a status line the way curl
		// writes it, then the header lines without any prefix (acmesh-ly7).
		writeResponseHead(target, resp)
	}
	if !failed || opts.FailWithBody {
		vars.size, err = io.Copy(outputWriter{target}, resp.Body)
	}
	if target != stdout {
		if cerr := target.Close(); err == nil && cerr != nil {
			err = &outputError{cerr}
		}
	}
	if err != nil {
		say("transfer incomplete: %v", err)
		return transferExit(err)
	}
	if opts.Verbose {
		fmt.Fprintf(stderr, "< %d bytes in %s\n", vars.size, time.Since(start).Round(time.Millisecond))
	}
	if failed {
		return exitHTTPError
	}
	return exitOK
}

// outputError marks a failure on our side of the copy, so that a full disk is
// not reported as a broken connection.
type outputError struct{ error }

type outputWriter struct{ f *os.File }

func (w outputWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	if err != nil {
		err = &outputError{err}
	}
	return n, err
}

// transferExit is the exit code for a body that did not arrive completely.
func transferExit(err error) int {
	var out *outputError
	var netErr net.Error
	switch {
	case errors.As(err, &out):
		return exitWrite
	case errors.As(err, &netErr) && netErr.Timeout():
		return exitTimeout
	case errors.Is(err, io.ErrUnexpectedEOF):
		return exitPartial
	}
	return exitRecv
}

func buildBody(opts netOptions) ([]byte, string, error) {
	if len(opts.Form) > 0 {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		for _, item := range opts.Form {
			name, value, ok := strings.Cut(item, "=")
			if !ok {
				return nil, "", fmt.Errorf("bad form field %q, want name=value", item)
			}
			if after, ok0 := strings.CutPrefix(value, "@"); ok0 {
				path := after
				f, err := os.Open(path)
				if err != nil {
					return nil, "", err
				}
				part, err := writer.CreateFormFile(name, filepath.Base(path))
				if err != nil {
					f.Close()
					return nil, "", err
				}
				if _, err := io.Copy(part, f); err != nil {
					f.Close()
					return nil, "", err
				}
				f.Close()
				continue
			}
			if file, ok := strings.CutPrefix(value, "<"); ok {
				data, err := os.ReadFile(file)
				if err != nil {
					return nil, "", err
				}
				value = string(data)
			}
			writer.WriteField(name, value)
		}
		writer.Close()
		return buf.Bytes(), writer.FormDataContentType(), nil
	}

	if opts.Upload != "" {
		data, err := os.ReadFile(opts.Upload)
		if err != nil {
			return nil, "", err
		}
		return data, "", nil
	}
	if opts.DataRaw != "" {
		return []byte(opts.DataRaw), "application/x-www-form-urlencoded", nil
	}
	if len(opts.Data) > 0 {
		return []byte(strings.Join(opts.Data, "&")), "application/x-www-form-urlencoded", nil
	}
	return nil, "", nil
}

// buildClient assembles transport, TLS settings, proxy and cookie jar.
func buildClient(opts netOptions, stderr *os.File) (*http.Client, error) {
	transport := &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			u, err := http.ProxyFromEnvironment(req)
			if u != nil && err == nil {
				err = checkURLHost(u)
			}
			return u, err
		},
		// Off, a compressed file arrives as the server has it; on, net/http asks
		// for gzip and unpacks it.
		DisableCompression: !opts.Compress,
	}
	if opts.NoKeepalive {
		transport.DisableKeepAlives = true
	}
	if opts.Proxy != "" {
		proxyURL, err := url.Parse(opts.Proxy)
		if err != nil {
			return nil, fmt.Errorf("bad proxy %q: %v", opts.Proxy, err)
		}
		if err := checkURLHost(proxyURL); err != nil {
			return nil, err
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	for _, target := range opts.Resolve {
		// The name may be allowed, but this is where the connection goes.
		if err := policy.CheckHost(target); err != nil {
			return nil, err
		}
	}
	if opts.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	if opts.CAFile != "" {
		// curl --cacert: this file replaces the system store, as it does there.
		pem, err := os.ReadFile(opts.CAFile)
		if err != nil {
			return nil, fmt.Errorf("--cacert %s: %v", opts.CAFile, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("--cacert %s: no PEM certificate found", opts.CAFile)
		}
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		}
		transport.TLSClientConfig.RootCAs = pool
	}
	if opts.Impersonate != "" {
		// A proxy would have to carry the ClientHello, and that means speaking
		// CONNECT with a foreign TLS stack: refuse instead of silently ignoring
		// the flag (acmesh-agy).
		if opts.Proxy != "" {
			return nil, fmt.Errorf("--impersonate cannot be combined with --proxy")
		}
		if u, err := url.Parse(opts.URL); err == nil {
			if proxy, _ := http.ProxyFromEnvironment(&http.Request{URL: u}); proxy != nil {
				return nil, fmt.Errorf("--impersonate cannot be combined with a proxy, and the environment names %s", proxy.Redacted())
			}
		}
	}
	// The jar comes from a helper: TinyGo's standard library has no
	// net/http/cookiejar, so a build tag swaps in nil and cookie options then
	// report themselves as unsupported instead of breaking the build.
	client := &http.Client{Transport: transport}
	if opts.cookies != nil {
		client.Jar = opts.cookies
	}
	if opts.MaxTime > 0 {
		client.Timeout = opts.MaxTime
	}
	if opts.Connect > 0 || len(opts.Resolve) > 0 || opts.Impersonate != "" {
		dialer := &net.Dialer{Timeout: opts.Connect}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			// --resolve rewrites where we connect, not what we ask for: the
			// request still carries the name, so TLS SNI and Host stay right.
			if target, ok := opts.Resolve[addr]; ok {
				addr = target
			}
			return dialer.DialContext(ctx, network, addr)
		}
	}
	if opts.Impersonate != "" {
		var roots *x509.CertPool
		if transport.TLSClientConfig != nil {
			roots = transport.TLSClientConfig.RootCAs
		}
		dial, err := impersonateDialer(opts.Impersonate, opts.Insecure, roots, transport.DialContext)
		if err != nil {
			return nil, err
		}
		transport.DialTLSContext = dial
	}
	if opts.Follow {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			// via holds the first request too; -1 means no limit, as in curl.
			if opts.MaxRedirs >= 0 && len(via) > opts.MaxRedirs {
				return errTooManyRedirects
			}
			if err := checkURLHost(req.URL); err != nil {
				return err
			}
			// net/http keeps credentials for subdomains, other ports and a
			// downgrade to http; curl drops them once the origin changes.
			first := via[0].URL
			if req.URL.Scheme != first.Scheme || hostPort(req.URL) != hostPort(first) {
				req.Header.Del("Authorization")
			}
			if !strings.EqualFold(req.URL.Hostname(), first.Hostname()) {
				req.Header.Del("Cookie")
			}
			if via[0].Header.Get("Referer") == "" {
				// net/http adds the previous URL, query string and all.
				req.Header.Del("Referer")
			}
			return nil
		}
	} else {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return client, nil
}

// hostPort is the host of a URL with the port that will be dialled, so that
// "https://a" and a policy entry "a:443" mean the same.
func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func checkURLHost(u *url.URL) error { return policy.CheckHost(hostPort(u)) }

var errTooManyRedirects = errors.New("too many redirects")

// reportNetError turns a transport error into curl's exit code and a message,
// which is what a script branches on.
func reportNetError(err error, opts netOptions, stderr *os.File, start time.Time) int {
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.As(err, &dns):
		if !opts.Silent || opts.ShowError {
			fmt.Fprintf(stderr, "could not resolve host: %s\n", dns.Name)
		}
		return exitResolve
	case errors.Is(err, errTooManyRedirects):
		if !opts.Silent || opts.ShowError {
			fmt.Fprintln(stderr, "too many redirects")
		}
		return exitTooManyRed
	case errors.As(err, &netErr) && netErr.Timeout():
		if !opts.Silent || opts.ShowError {
			fmt.Fprintf(stderr, "timeout after %s\n", time.Since(start).Round(time.Millisecond))
		}
		return exitTimeout
	}
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) {
		if !opts.Silent || opts.ShowError {
			fmt.Fprintf(stderr, "TLS error: %v\n", err)
		}
		return exitPeerCert
	}
	msg := err.Error()
	if strings.Contains(msg, "certificate") || strings.Contains(msg, "x509") || strings.Contains(msg, "tls") {
		if !opts.Silent || opts.ShowError {
			fmt.Fprintf(stderr, "TLS error: %v\n", err)
		}
		return exitTLS
	}
	if !opts.Silent || opts.ShowError {
		fmt.Fprintf(stderr, "connection failed: %v\n", err)
	}
	return exitConnect
}

// outputName is where the body goes: "" for stdout, a named file, or the file
// name taken from the URL.
func outputName(opts netOptions) (string, error) {
	if !opts.Remote {
		if opts.Output == "-" {
			return "", nil
		}
		return opts.Output, nil
	}
	u, err := url.Parse(opts.URL)
	if err != nil {
		return "", err
	}
	// Still escaped, as in curl: a decoded %5c would be a path on Windows.
	p := u.EscapedPath()
	name := p[strings.LastIndex(p, "/")+1:]
	if name == "" && opts.Front == "wget" {
		name = "index.html"
	}
	if name == "" {
		return "", fmt.Errorf("the URL has no file name for -O, use -o FILE")
	}
	if opts.Front == "wget" && !opts.Resume {
		// wget never overwrites: name, name.1, name.2 ...
		base := name
		for i := 1; ; i++ {
			if _, err := os.Lstat(name); err != nil {
				break
			}
			name = fmt.Sprintf("%s.%d", base, i)
		}
	}
	return name, nil
}

func openOutput(name string, appending bool, stdout *os.File) (*os.File, error) {
	if name == "" {
		return stdout, nil
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appending {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	return os.OpenFile(name, flags, 0o644)
}

// parseSeconds accepts "10", "10s" and Go durations.
func parseSeconds(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("bad duration %q", s)
	}
	return time.Duration(f * float64(time.Second)), nil
}

// writeResponseHead prints what -i shows: a status line and the headers, with no
// prefix. curl writes "< HTTP/2 200" for -v and "HTTP/2 200" for -i; agents
// parse that line, so the shape matters (acmesh-ly7). Header names are printed
// lowercase as HTTP/2 sends them, sorted, because net/http hands them over in a
// map and curl's received order is not recoverable from it.
func writeResponseHead(w io.Writer, resp *http.Response) {
	if resp.ProtoMajor == 2 {
		// curl writes "HTTP/2 200 " with a trailing space, because HTTP/2 has no
		// reason phrase; matching it keeps a byte-by-byte diff clean.
		fmt.Fprintf(w, "HTTP/2 %d \n", resp.StatusCode)
	} else {
		fmt.Fprintf(w, "%s %s\n", resp.Proto, resp.Status)
	}
	names := make([]string, 0, len(resp.Header))
	for name := range resp.Header {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, v := range resp.Header[name] {
			fmt.Fprintf(w, "%s: %s\n", strings.ToLower(name), v)
		}
	}
	fmt.Fprint(w, "\n")
}

// writeOutVars are the values -w can print.
type writeOutVars struct {
	code int
	size int64
	took time.Duration
	url  string
	kind string
}

// expandWriteOut turns a -w format into text: \n, 	, \r and \\ escapes, and
// the %{name} variables curl knows. An unknown variable is reported the way curl
// reports it and left in the text, so a typo never silently prints nothing.
func expandWriteOut(format string, v writeOutVars, stderr *os.File) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		switch format[i] {
		case '\\':
			if i+1 >= len(format) {
				b.WriteByte('\\')
				continue
			}
			i++
			switch format[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('	')
			case 'r':
				b.WriteByte('\r')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(format[i])
			}
		case '%':
			if i+1 < len(format) && format[i+1] == '{' {
				if end := strings.IndexByte(format[i+2:], '}'); end >= 0 {
					name := format[i+2 : i+2+end]
					if value, ok := writeOutValue(name, v); ok {
						b.WriteString(value)
						i += 2 + end
						continue
					}
					fmt.Fprintf(stderr, "curl: unknown --write-out variable: '%s'\n", name)
					b.WriteString(format[i : i+3+end])
					i += 2 + end
					continue
				}
			}
			b.WriteByte('%')
		default:
			b.WriteByte(format[i])
		}
	}
	return b.String()
}

func writeOutValue(name string, v writeOutVars) (string, bool) {
	switch name {
	case "http_code", "response_code":
		return fmt.Sprintf("%03d", v.code), true
	case "size_download":
		return strconv.FormatInt(v.size, 10), true
	case "time_total":
		return strconv.FormatFloat(v.took.Seconds(), 'f', 6, 64), true
	case "url_effective":
		return v.url, true
	case "content_type":
		return v.kind, true
	}
	return "", false
}
