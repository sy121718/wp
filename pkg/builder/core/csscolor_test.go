package core

import "testing"

func TestIsTransparentColor(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"transparent", true},
		{" TRANSPARENT ", true},
		{"none", true},
		{"#00000000", true},
		{"#fff0", true},
		{"#ffffff", false},
		{"#fff", false},
		{"rgba(0,0,0,0)", true},
		{"rgba(0, 0, 0, 0.0)", true},
		{"rgb(0 0 0 / 0)", true},
		{"rgb(0 0 0 / 0%)", true},
		{"rgba(0,0,0,0.5)", false},
		{"hsla(0,0%,0%,0)", true},
		{"hsla(0,0%,0%,1)", false},
		{"var(--sky-c-surface)", false},
		{"red", false},
	}
	for _, c := range cases {
		if got := IsTransparentColor(c.in); got != c.want {
			t.Errorf("IsTransparentColor(%q) = %v，期望 %v", c.in, got, c.want)
		}
	}
}
