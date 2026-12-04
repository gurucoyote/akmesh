package net

import "testing"

// TestParseJumpChain covers the forms ssh accepts for -J and -o ProxyJump
// (acmesh-lyd0.3).
func TestParseJumpChain(t *testing.T) {
	cases := []struct {
		spec string
		want []jumpHop
	}{
		{"", nil},
		{"none", nil},
		{"bastion", []jumpHop{{host: "bastion", port: "22"}}},
		{"deploy@bastion:2222", []jumpHop{{user: "deploy", host: "bastion", port: "2222"}}},
		{"a,b:2200", []jumpHop{{host: "a", port: "22"}, {host: "b", port: "2200"}}},
		{"[::1]:2222", []jumpHop{{host: "::1", port: "2222"}}},
		{"only@", nil}, // rejected below
	}
	for _, c := range cases {
		got, err := parseJumpChain(c.spec)
		if c.want == nil {
			if c.spec == "only@" {
				if err == nil {
					t.Fatalf("%q: want an error for a hop without a host", c.spec)
				}
				continue
			}
			if len(got) != 0 {
				t.Fatalf("%q: want no hops, got %v", c.spec, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		if len(got) != len(c.want) {
			t.Fatalf("%q: want %d hops, got %v", c.spec, len(c.want), got)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%q: hop %d is %+v, want %+v", c.spec, i, got[i], c.want[i])
			}
		}
	}
}
