//go:build !nonet

package net

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// runWget is the wget front on the same engine as curl. It covers the switches
// an agent or a script actually uses; the recursive mirroring of GNU wget is
// deliberately absent, and saying so with a clear message is better than
// pretending.
func runWget(args []string, stdin *os.File, stdout, stderr *os.File) int {
	opts := netOptions{Follow: true, MaxRedirs: 20, ShowError: true, Fail: true, Front: "wget"}
	spider := false
	user, password := "", ""
	var urls []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		takeValue := func(what string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "wget: %s needs a value\n", what)
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "--help" || a == "-h":
			printWgetHelp(stdout)
			return 0
		case a == "-O" || a == "--output-document":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.Output = v
		case strings.HasPrefix(a, "--output-document="):
			opts.Output = strings.TrimPrefix(a, "--output-document=")
		case strings.HasPrefix(a, "-O") && len(a) > 2:
			opts.Output = a[2:]
		case a == "-q" || a == "--quiet" || a == "--no-verbose":
			opts.Silent = true
		case a == "-c" || a == "--continue":
			opts.Resume = true
		case a == "--header":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.Headers = append(opts.Headers, v)
		case strings.HasPrefix(a, "--header="):
			opts.Headers = append(opts.Headers, strings.TrimPrefix(a, "--header="))
		case a == "--post-data":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.DataRaw = v
		case strings.HasPrefix(a, "--post-data="):
			opts.DataRaw = strings.TrimPrefix(a, "--post-data=")
		case a == "--ca-certificate":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.CAFile = v
		case strings.HasPrefix(a, "--ca-certificate="):
			opts.CAFile = strings.TrimPrefix(a, "--ca-certificate=")
		case a == "--resolve":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			host, port, target, err := splitResolve(v)
			if err != nil {
				fmt.Fprintf(stderr, "wget: %v\n", err)
				return 2
			}
			if opts.Resolve == nil {
				opts.Resolve = map[string]string{}
			}
			opts.Resolve[net.JoinHostPort(host, port)] = net.JoinHostPort(target, port)
		case a == "--referer":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.Referer = v
		case strings.HasPrefix(a, "--referer="):
			opts.Referer = strings.TrimPrefix(a, "--referer=")
		case a == "--method":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.Method = strings.ToUpper(v)
		case strings.HasPrefix(a, "--method="):
			opts.Method = strings.ToUpper(strings.TrimPrefix(a, "--method="))
		case a == "--user":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			user = v
		case strings.HasPrefix(a, "--user="):
			user = strings.TrimPrefix(a, "--user=")
		case a == "--password":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			password = v
		case strings.HasPrefix(a, "--password="):
			password = strings.TrimPrefix(a, "--password=")
		case a == "--no-check-certificate":
			opts.Insecure = true
		case a == "-U" || a == "--user-agent":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			opts.UserAgent = v
		case a == "-T" || a == "--timeout":
			v, ok := takeValue(a)
			if !ok {
				return 2
			}
			d, err := parseSeconds(v)
			if err != nil {
				fmt.Fprintf(stderr, "wget: %v\n", err)
				return 2
			}
			opts.MaxTime = d
		case a == "--spider":
			spider = true
			opts.Head = true
		case a == "-S" || a == "--server-response":
			opts.HeadersToStderr = true
		case a == "-r" || a == "--recursive" || a == "-m" || a == "--mirror":
			fmt.Fprintln(stderr, "wget: recursive download is not supported (use curl with a script)")
			return 2
		case a == "-N" || a == "--timestamping":
			fmt.Fprintln(stderr, "wget: -N (timestamping) is not supported")
			return 2
		case strings.HasPrefix(a, "-") && a != "-":
			fmt.Fprintf(stderr, "wget: unsupported option %q\n", a)
			return 2
		default:
			urls = append(urls, a)
		}
	}
	if len(urls) == 0 {
		fmt.Fprintln(stderr, "usage: wget [options] URL")
		return 2
	}
	if user != "" || password != "" {
		// Joined into the user:password form the engine speaks.
		opts.User = user + ":" + password
	}
	if spider {
		opts.Output = "-"
	}
	// Without -O the file is named after the URL, as in every other wget.
	opts.Remote = opts.Output == ""
	result := 0
	for i, target := range urls {
		opts.URL = target
		opts.Append = i > 0 && !opts.Remote
		if code := wgetOne(opts, spider, stdin, stdout, stderr); result == 0 {
			result = code
		}
	}
	return result
}

// wgetServerError is GNU wget's exit code for an HTTP error answer.
const wgetServerError = 8

func wgetOne(opts netOptions, spider bool, stdin, stdout, stderr *os.File) int {
	if !opts.Silent && !spider {
		host := opts.URL
		if idx := strings.Index(host, "://"); idx >= 0 {
			host = host[idx+3:]
		}
		if idx := strings.IndexAny(host, "/?"); idx >= 0 {
			host = host[:idx]
		}
		fmt.Fprintf(stderr, "-- %s (%s) --\n", opts.URL, time.Now().Format("2006-01-02 15:04:05"))
		fmt.Fprintf(stderr, "Resolving %s\n", host)
	}
	code := runNet(opts, stdin, stdout, stderr)
	if spider && code == 0 {
		fmt.Fprintf(stderr, "Remote file exists.\n")
	}
	if code == exitHTTPError {
		return wgetServerError
	}
	return code
}

func printWgetHelp(stdout *os.File) {
	fmt.Fprint(stdout, `usage: wget [options] URL

      --ca-certificate FILE  verify with these roots, not the system's
      --resolve H:P:ADDR     dial ADDR for host H on port P, the name stays
  -O, --output-document FILE   write to FILE, - for stdout (default: a file
                               named after the URL)
  -q, --quiet                  no messages
      --no-verbose             same as -q
  -c, --continue               resume a partial download
      --header "Name: v"       add a request header
      --post-data DATA         POST with a body
      --no-check-certificate   skip TLS verification
  -U, --user-agent VALUE       user agent
  -T, --timeout SEC            timeout
      --spider                 only check that the file exists
  -S, --server-response        show response headers on stderr

Not supported: recursive mirroring (-r, -m) and timestamping (-N).
Only http and https are supported.
`)
}
