package usage

import "testing"

// TestWantedLeavesForeignHelpAlone: "--help" behind "--" is an operand, and
// behind the command of timeout and friends it belongs to that command.
func TestWantedLeavesForeignHelpAlone(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want bool
	}{
		{"timeout", []string{"5", "ls", "--help"}, false},
		{"env", []string{"A=1", "ls", "--help"}, false},
		{"setsid", []string{"ls", "--help"}, false},
		{"narwal", []string{"exec", "box", "ls", "--help"}, false},
		{"narwal", []string{"run", "--help"}, true},
		{"awk", []string{"BEGIN{}", "--help"}, false},
		{"grep", []string{"--", "--help", "file"}, false},
		{"timeout", []string{"--help"}, true},
		{"timeout", []string{"-k", "--help"}, true},
		{"grep", []string{"x", "--help"}, true},
		{"echo", []string{"--help"}, true},
		{"echo", []string{"--", "--help"}, false},
	} {
		if got := Wanted(c.name, c.args); got != c.want {
			t.Errorf("Wanted(%s, %q) = %v, want %v", c.name, c.args, got, c.want)
		}
	}
}
