package matrixdigits

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestMatrixDigitsClockSource(t *testing.T) {
	c := &Component{}
	node := &core.Node{
		ID:    "md-clk",
		Type:  Type,
		Props: []byte(`{"source":"clock","timezone":"Asia/Shanghai","caption":"HANGZHOU LOCAL"}`),
	}
	if err := c.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("clock source without readings should be valid: %v", err)
	}
	v := BuildView(&Props{Source: "clock", Timezone: "Asia/Shanghai", ClockFormat: "hhmm"})
	if !v.IsClock || v.Initial != "--:--" || v.Timezone != "Asia/Shanghai" || v.HasMulti {
		t.Fatalf("unexpected clock view: %+v", v)
	}
	bad := &core.Node{
		ID:    "md-bad",
		Type:  Type,
		Props: []byte(`{"source":"clock","timezone":"Asia/Shanghai;drop"}`),
	}
	if err := c.Validate(bad, map[string]bool{}); err == nil {
		t.Fatalf("unsafe timezone should fail validation")
	}
}
