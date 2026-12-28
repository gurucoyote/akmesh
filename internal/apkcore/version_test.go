package apkcore

import "testing"

// TestCompareVersionsLikeApk: every expectation is the answer of
// "apk version -t A B" (apk-tools 3.0.8).
func TestCompareVersionsLikeApk(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0_git20240101", "1.0", 1}, // was older, so a snapshot never upgraded
		{"1.0_rc", "1.0_cvs", -1},
		{"1.0_svn", "1.0_git", -1},
		{"1.01", "1.1", -1},
		{"1.09", "1.1", -1},
		{"1.2.3a", "1.2.3_p1", 1},
		{"1.0_rc1", "1.0_rc1_git2024", -1},
		{"1.0_alpha1", "1.0_alpha2", -1},
		{"1.0_p", "1.0_p0", -1},
		{"1.0-r1", "1.0", 1},
		{"1.0_p1", "1.0.1", -1},
		{"1.2.20240101123456789012", "1.2.20240101123456789013", -1},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	for _, c := range []struct {
		have, want string
		match      bool
	}{{"3.5.9", "3.5", true}, {"3.5-r0", "3.5", true}, {"3.5", "3.5", true}, {"3.50", "3.5", false}, {"3.5", "3.5.9", false}} {
		if got := FuzzyMatch(c.have, c.want); got != c.match {
			t.Errorf("%s ~ %s = %v", c.have, c.want, got)
		}
	}
}
