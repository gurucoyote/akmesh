package tools

// envsubst: replace $VAR and ${VAR} in a template with the environment.
//
// The shape is gettext's envsubst, because that is what an agent types:
//
//	envsubst < vorlage > ziel              replace every variable that is set
//	envsubst '$HOST $PORT' < in > out      replace only the named ones
//	envsubst -v '$HOST $PORT'              print the variables, replace nothing
//
// A variable that is not set becomes empty, as the original does. The point is
// that ${VAR} and $VAR are handled without sed's escaping traps.

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func runEnvsubst(args []string, stdin, stdout, stderr *os.File) int {
	only := []string(nil)
	list, format := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			envsubstUsage(stdout, "")
			return 0
		case a == "-v" || a == "--variables":
			list = true
		case strings.HasPrefix(a, "-") && a != "-":
			return envsubstUsage(stderr, fmt.Sprintf("unknown option %q", a))
		default:
			// A shell format names the variables to substitute, maybe none.
			format = true
			only = append(only, envsubstNames(a)...)
		}
	}
	if list && format {
		for _, n := range only {
			fmt.Fprintln(stdout, n)
		}
		return 0
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "envsubst: %v\n", err)
		return 1
	}
	allowed := func(name string) bool {
		if !format {
			return true
		}
		for _, n := range only {
			if n == name {
				return true
			}
		}
		return false
	}
	if list {
		seen := map[string]bool{}
		for _, n := range envsubstNames(string(data)) {
			if !seen[n] {
				seen[n] = true
				fmt.Fprintln(stdout, n)
			}
		}
		return 0
	}
	var out strings.Builder
	out.Grow(len(data))
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c != '$' {
			out.WriteByte(c)
			continue
		}
		name, width := envsubstParse(data[i+1:])
		if name == "" {
			out.WriteByte('$')
			continue
		}
		i += width
		if !allowed(name) {
			// Keep the reference as it was: only named variables change.
			if width == len(name) {
				out.WriteString("$" + name)
			} else {
				out.WriteString("${" + name + "}")
			}
			continue
		}
		out.WriteString(os.Getenv(name))
	}
	if _, err := io.WriteString(stdout, out.String()); err != nil {
		fmt.Fprintf(stderr, "envsubst: %v\n", err)
		return 1
	}
	return 0
}

// envsubstParse reads a variable name after '$'. width counts the characters
// consumed after the '$', so the caller can skip them.
func envsubstParse(b []byte) (name string, width int) {
	if len(b) == 0 {
		return "", 0
	}
	if b[0] == '{' {
		end := strings.IndexByte(string(b), '}')
		if end < 0 {
			return "", 0
		}
		name = string(b[1:end])
		if !envsubstWord(name) {
			return "", 0
		}
		return name, end + 1
	}
	i := 0
	for i < len(b) && (b[i] == '_' || b[i] >= 'a' && b[i] <= 'z' || b[i] >= 'A' && b[i] <= 'Z' || i > 0 && b[i] >= '0' && b[i] <= '9') {
		i++
	}
	if i == 0 {
		return "", 0
	}
	return string(b[:i]), i
}

// envsubstNames returns the variable names that appear in a shell format.
func envsubstNames(s string) []string {
	var names []string
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			continue
		}
		name, width := envsubstParse([]byte(s[i+1:]))
		if name == "" {
			continue
		}
		names = append(names, name)
		i += width
	}
	return names
}

func envsubstWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func envsubstUsage(w io.Writer, msg string) int {
	if msg != "" {
		fmt.Fprintf(w, "envsubst: %s\n", msg)
	}
	fmt.Fprintln(w, "usage: envsubst ['SHELL-FORMAT'] [-v]")
	fmt.Fprintln(w, "  -v, --variables   list the variables found, substitute nothing")
	if msg != "" {
		return 2
	}
	return 0
}
