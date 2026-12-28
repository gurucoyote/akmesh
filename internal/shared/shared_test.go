package shared

import (
	"testing"
)

// TestParseSize covers the size syntax of truncate and split.
func TestParseSize(t *testing.T) {
	if n, err := ParseSize("2K", 0); err != nil || n != 2048 {
		t.Fatalf("2K = %d, %v", n, err)
	}
	if n, err := ParseSize("+5", 10); err != nil || n != 15 {
		t.Fatalf("+5 from 10 = %d, %v", n, err)
	}
	if n, err := ParseSize("-5", 10); err != nil || n != 5 {
		t.Fatalf("-5 from 10 = %d, %v", n, err)
	}
}

// TestParseSizeRefusesNonsense: a size that wraps around would cut a file.
func TestParseSizeRefusesNonsense(t *testing.T) {
	for _, s := range []string{"99999999999G", "+-5", "--5", "+9223372036854775807"} {
		if n, err := ParseSize(s, 10); err == nil {
			t.Errorf("%s = %d, want an error", s, n)
		}
	}
}
