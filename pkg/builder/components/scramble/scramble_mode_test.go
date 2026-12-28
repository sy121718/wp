package scramble

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestScrambleModes(t *testing.T) {
	vDef := BuildView(&Props{Phrases: "A\nB", Mode: "scramble"})
	if vDef.Mode != "" {
		t.Fatalf("default scramble mode should normalize to empty, got %q", vDef.Mode)
	}
	vRoll := BuildView(&Props{Phrases: "服务器运维\n软件制作", Mode: "roll"})
	if vRoll.Mode != "roll" {
		t.Fatalf("expected roll mode, got %q", vRoll.Mode)
	}
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "s1", Type: Type, Props: []byte(`{"phrases":"A\nB","mode":"fade"}`)}, map[string]bool{}); err != nil {
		t.Fatalf("fade mode should be valid: %v", err)
	}
	if err := c.Validate(&core.Node{ID: "s2", Type: Type, Props: []byte(`{"phrases":"A","mode":"bad"}`)}, map[string]bool{}); err == nil {
		t.Fatalf("invalid mode should fail")
	}
}
