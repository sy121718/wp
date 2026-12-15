package utils

import "testing"

func TestFirstNonEmpty(t *testing.T) {
	if got := FirstNonEmpty("", "  ", " a ", "b"); got != "a" {
		t.Fatalf("got %q want a", got)
	}
	if got := FirstNonEmpty("", " "); got != "" {
		t.Fatalf("got %q want empty", got)
	}
}
