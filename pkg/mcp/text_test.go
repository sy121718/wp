package mcp

import "testing"

func TestEmptyOr(t *testing.T) {
	cases := []struct{ in, placeholder, want string }{
		{"", "-", "-"},
		{"   ", "-", "-"},
		{"\t\n", "—", "—"},
		{" x ", "-", " x "},
	}
	for _, c := range cases {
		if got := EmptyOr(c.in, c.placeholder); got != c.want {
			t.Fatalf("EmptyOr(%q, %q)=%q, want %q", c.in, c.placeholder, got, c.want)
		}
	}
}
