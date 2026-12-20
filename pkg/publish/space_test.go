package publish

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSpaceRoot(t *testing.T) {
	base := t.TempDir()
	got, err := SpaceRoot(base, "site-a-uuid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(base, "spaces", "site-a-uuid")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	gotB, err := SpaceRoot(base, "site-b-uuid")
	if err != nil {
		t.Fatalf("unexpected error for site B: %v", err)
	}
	if got == gotB {
		t.Fatalf("distinct space IDs must map to distinct directories")
	}

	for _, bad := range []string{"", " ", "..", "../escape", "a/b", `a\b`} {
		if res, err := SpaceRoot(base, bad); err == nil {
			t.Errorf("SpaceRoot(%q) = %q, want error", bad, res)
		} else if !strings.Contains(err.Error(), "发布空间") {
			t.Errorf("SpaceRoot(%q) unexpected error message: %v", bad, err)
		}
	}
}
