package tools

// yq: YAML with the jq language.
//
// This is not a second query engine. gojq (github.com/itchyny/gojq) is already
// in the module because jq is built on it, and gopkg.in/yaml.v3 is in the tree
// too; yq is the two glued together - YAML in, a jq filter, YAML or JSON out.
// That is why the filter language here is exactly jq's and not mikefarah's
// dialect of the day: an agent that knows jq needs to learn nothing new.
//
// Flags follow mikefarah/yq, the one agents type: -i in place, -o FORMAT,
// -r raw output, -n null input, -e exit status.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/itchyny/gojq"
	"gopkg.in/yaml.v3"
)

func runYq(args []string, stdin, stdout, stderr *os.File) int {
	inPlace := false
	format := "yaml"
	raw := false
	nullInput := false
	exitStatus := false
	var files []string
	filter := ""
	haveFilter := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case a == "-h" || a == "--help":
			return yqUsage(stdout)
		case a == "--version":
			fmt.Fprintln(stdout, "yq (gojq + yaml.v3, pure Go)")
			return 0
		case a == "-i" || a == "--in-place":
			inPlace = true
		case a == "-r" || a == "--raw-output":
			raw = true
		case a == "-n" || a == "--null-input":
			nullInput = true
		case a == "-e" || a == "--exit-status":
			exitStatus = true
		case a == "-o" || a == "--output-format":
			i++
			if i >= len(args) {
				return yqBadFlag(stderr, "-o needs a format (yaml or json)")
			}
			format = args[i]
		case strings.HasPrefix(a, "-o="):
			format = strings.TrimPrefix(a, "-o=")
		case strings.HasPrefix(a, "-"):
			return yqBadFlag(stderr, fmt.Sprintf("unknown option %q", a))
		default:
			if !haveFilter {
				filter = a
				haveFilter = true
			} else {
				files = append(files, a)
			}
		}
	}
	if !haveFilter {
		filter = "."
	}
	if format != "yaml" && format != "json" && format != "yml" {
		return yqBadFlag(stderr, fmt.Sprintf("unsupported output format %q (yaml or json)", format))
	}
	if inPlace && len(files) == 0 {
		return yqBadFlag(stderr, "-i needs a file")
	}

	query, err := gojq.Parse(filter)
	if err != nil {
		fmt.Fprintf(stderr, "yq: %v\n", err)
		return 2
	}
	code, err := gojq.Compile(query)
	if err != nil {
		fmt.Fprintf(stderr, "yq: %v\n", err)
		return 2
	}

	if nullInput {
		return yqRun(code, nil, "", format, raw, exitStatus, stdout, stderr)
	}

	if len(files) == 0 {
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "yq: %v\n", err)
			return 1
		}
		return yqRunDocument(code, data, "stdin", format, raw, exitStatus, inPlace, stdout, stderr)
	}

	status := 0
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintf(stderr, "yq: %v\n", err)
			status = 1
			continue
		}
		var out bytes.Buffer
		if rc := yqRunDocument(code, data, name, format, raw, exitStatus, inPlace, &out, stderr); rc != 0 {
			status = rc
			continue
		}
		if inPlace {
			if err := os.WriteFile(name, out.Bytes(), 0o644); err != nil {
				fmt.Fprintf(stderr, "yq: %v\n", err)
				status = 1
			}
			continue
		}
		if _, err := stdout.Write(out.Bytes()); err != nil {
			fmt.Fprintf(stderr, "yq: %v\n", err)
			return 1
		}
	}
	return status
}

func yqRunDocument(code *gojq.Code, data []byte, name, format string, raw, exitStatus, inPlace bool, stdout io.Writer, stderr *os.File) int {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	docs := 0
	for {
		var doc any
		err := dec.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Fprintf(stderr, "yq: %s: %v\n", name, err)
			return 1
		}
		docs++
		if rc := yqRun(code, yqNormalize(doc), name, format, raw, exitStatus, stdout, stderr); rc != 0 {
			return rc
		}
	}
	if docs == 0 && !inPlace {
		return 0
	}
	return 0
}

func yqRun(code *gojq.Code, input any, name, format string, raw, exitStatus bool, stdout io.Writer, stderr *os.File) int {
	results := 0
	truthy := false
	iter := code.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, isErr := v.(error); isErr {
			fmt.Fprintf(stderr, "yq: %v\n", err)
			return 5
		}
		results++
		if v != nil && v != false {
			truthy = true
		}
		switch format {
		case "json":
			b, err := json.Marshal(v)
			if err != nil {
				fmt.Fprintf(stderr, "yq: %v\n", err)
				return 1
			}
			fmt.Fprintln(stdout, string(b))
		default:
			if raw {
				if s, isStr := v.(string); isStr {
					fmt.Fprintln(stdout, s)
					continue
				}
			}
			b, err := yaml.Marshal(yqNormalize(v))
			if err != nil {
				fmt.Fprintf(stderr, "yq: %v\n", err)
				return 1
			}
			if !bytes.HasSuffix(b, []byte("\n")) {
				b = append(b, '\n')
			}
			stdout.Write(b)
		}
	}
	if exitStatus && !truthy {
		return 1
	}
	return 0
}

// yqNormalize turns what yaml.v3 produces into what gojq and json marshal
// understand: map[any]any becomes map[string]any, and every key becomes a
// string, because JSON has no other kind of key.
func yqNormalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = yqNormalize(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[fmt.Sprint(k)] = yqNormalize(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = yqNormalize(val)
		}
		return out
	}
	return v
}

func yqBadFlag(stderr *os.File, msg string) int {
	fmt.Fprintf(stderr, "yq: %s\n", msg)
	fmt.Fprintln(stderr, "usage: yq [-i] [-o yaml|json] [-r] [-n] [-e] 'FILTER' [FILE...]")
	return 2
}

func yqUsage(w io.Writer) int {
	fmt.Fprintln(w, "usage: yq [-i] [-o yaml|json] [-r] [-n] [-e] 'FILTER' [FILE...]")
	fmt.Fprintln(w, "  FILTER is a jq expression; . is the whole document.")
	fmt.Fprintln(w, "  -i, --in-place          write the result back to the file")
	fmt.Fprintln(w, "  -o, --output-format F   yaml (default) or json")
	fmt.Fprintln(w, "  -r, --raw-output        print strings without quotes or escapes")
	fmt.Fprintln(w, "  -n, --null-input        do not read input; the filter builds the document")
	fmt.Fprintln(w, "  -e, --exit-status       exit 1 when the filter produced nothing")
	fmt.Fprintln(w, "examples:")
	fmt.Fprintln(w, "  yq '.services.web.image' compose.yaml")
	fmt.Fprintln(w, "  yq -o json '.' config.yaml")
	fmt.Fprintln(w, "  yq -i '.spec.replicas = 3' deploy.yaml")
	return 0
}
