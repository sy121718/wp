package ditherbg

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestDitherbgStardustAmbient(t *testing.T) {
	c := &Component{}
	node := &core.Node{
		ID:    "dbg-star",
		Type:  Type,
		Props: []byte(`{"preset":"stardust","ambientLayer":true}`),
	}
	if err := c.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("stardust preset should be valid: %v", err)
	}
	b := core.NewCSSBuckets()
	CompileCSS("dbg-star", &Props{Preset: "stardust", AmbientLayer: true}, b)
	css := b.LayeredCSS()
	if !strings.Contains(css, "background: transparent") || !strings.Contains(css, "pointer-events: none") {
		t.Fatalf("ambientLayer should emit transparent pointer-events:none CSS, got:\n%s", css)
	}
}
