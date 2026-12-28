// Package crond runs time jobs the way a container expects it: the environment
// of the crontab is inherited, output goes to stdout and stderr, SIGTERM stops
// it cleanly and SIGHUP reloads the files (acmesh-qgf).
//
// Why our own: u-root has no cron at all, and supercronic - which has exactly
// this behaviour - costs 704 KB as a library and binds its packages to logrus
// and a Prometheus registry. The expressions come from robfig/cron v3 (MIT, no
// transitive dependencies, measured +184 KB); the crontab file, the environment,
// the reload and the running of jobs are ours.
//
// The crontab format is Vixie/BusyBox with the one addition containers want:
// a seconds field is allowed as the first field. Both of these work:
//
//	*/5 * * * *   echo five minutes
//	@every 10s    echo every ten seconds
//
// and the descriptors @hourly, @daily, @weekly, @monthly, @yearly, @every DURATION
// and @reboot. There is no seconds field: see splitSpec for why.
package crond

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Job is one line of a crontab.
type Job struct {
	Spec    string // the timing, 5 or 6 fields, or a @descriptor
	Command string
	Line    int
	Source  string // file it came from, "command line" for -c
	Env     []string
}

// Crontab is a parsed file: the jobs and the variables they run with.
type Crontab struct {
	Jobs []Job
	Env  []string
}

// ParseCrontab reads one crontab. A variable holds for the jobs below its line,
// as in every cron. Variable lines are KEY=value (no spaces
// around =), comments start with "#", a trailing comment after a command stays
// part of the command - Vixie does the same, and dropping it would silently
// change what the job does.
func ParseCrontab(r io.Reader, source string) (*Crontab, error) {
	tab := &Crontab{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		// A variable: NAME=value, the name without spaces or <>
		if eq := strings.Index(text, "="); eq > 0 && !strings.ContainsAny(text[:eq], " \t") {
			name := text[:eq]
			if isVarName(name) {
				value := strings.TrimSpace(text[eq+1:])
				if n := len(value); n > 1 && value[0] == value[n-1] && strings.ContainsRune(`"'`, rune(value[0])) {
					value = value[1 : n-1]
				}
				entry := name + "=" + value
				tab.Env = append(tab.Env, entry)
				continue
			}
		}
		spec, command, ok := splitSpec(text)
		if !ok {
			return nil, fmt.Errorf("%s line %d: not a crontab line: %q", source, line, text)
		}
		if command == "" {
			return nil, fmt.Errorf("%s line %d: no command after the time", source, line)
		}
		tab.Jobs = append(tab.Jobs, Job{Spec: spec, Command: command, Line: line, Source: source, Env: slices.Clone(tab.Env)})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return tab, nil
}

// isVarName reports whether s looks like a shell variable name.
func isVarName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// splitSpec cuts a line into its time part and its command. A @descriptor is the
// whole time; otherwise the first five fields are the time and the rest is the
// command, exactly like Vixie and BusyBox.
//
// There is no seconds field: a sixth time field cannot be told apart from a
// command that starts with a number ("0 0 * * * 5 cmd"), and guessing would
// silently move jobs. Sub-minute schedules use "@every 10s" instead, which the
// expression parser understands and which reads as what it does.
func splitSpec(text string) (spec, command string, ok bool) {
	n := 5
	switch first, _ := cutField(text); {
	case first == "@every": // carries its duration: "@every 10s cmd"
		n = 2
	case strings.HasPrefix(first, "@"):
		n = 1
	}
	// The command keeps its own spaces: they may stand inside quotes.
	fields := make([]string, n)
	for i := range fields {
		fields[i], text = cutField(text)
	}
	if n == 5 {
		fields[4] = sundayIsZero(fields[4])
	}
	return strings.Join(fields, " "), text, text != ""
}

// cutField cuts the first word off a line; the rest starts at the next word.
func cutField(text string) (field, rest string) {
	i := strings.IndexAny(text, " \t")
	if i < 0 {
		return text, ""
	}
	return text[:i], strings.TrimLeft(text[i:], " \t")
}

// sundayIsZero rewrites a day-of-week field that uses 7 for Sunday, which every
// cron accepts and the expression parser refuses: "5-7" becomes "5,6,0".
func sundayIsZero(field string) string {
	parts := strings.Split(field, ",")
	for i, part := range parts {
		span, step, _ := strings.Cut(part, "/")
		from, to, isRange := strings.Cut(span, "-")
		if !isRange {
			if from == "7" {
				parts[i] = "0"
			}
			continue
		}
		lo, err := strconv.Atoi(from)
		by, stepErr := strconv.Atoi(cmp.Or(step, "1"))
		if err != nil || stepErr != nil || to != "7" || lo < 0 || by < 1 {
			continue
		}
		var days []string
		for d := lo; d <= 7; d += by {
			days = append(days, strconv.Itoa(d%7))
		}
		parts[i] = strings.Join(days, ",")
	}
	return strings.Join(parts, ",")
}

// ReadFiles reads crontabs in order. The variables of a file stay in that file: a
// PATH in one package's /etc/cron.d entry is not meant for the jobs of another.
func ReadFiles(paths []string) (*Crontab, error) {
	out := &Crontab{}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		tab, err := ParseCrontab(f, path)
		f.Close()
		if err != nil {
			return nil, err
		}
		out.Jobs = append(out.Jobs, tab.Jobs...)
	}
	sort.SliceStable(out.Jobs, func(i, j int) bool {
		if out.Jobs[i].Source != out.Jobs[j].Source {
			return out.Jobs[i].Source < out.Jobs[j].Source
		}
		return out.Jobs[i].Line < out.Jobs[j].Line
	})
	return out, nil
}

// CronDir lists sorted the files of a /etc/cron.d style directory, skipping
// dotfiles and backups the way cron does.
func CronDir(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~") {
			continue
		}
		out = append(out, filepath.Join(dir, name))
	}
	sort.Strings(out)
	return out
}
