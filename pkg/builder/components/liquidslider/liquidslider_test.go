package liquidslider

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	return &p
}

func TestPercentOf(t *testing.T) {
	cases := []struct{ min, max, value, want int }{
		{0, 100, 0, 0}, {0, 100, 50, 50}, {0, 100, 100, 100}, {0, 200, 50, 25}, {10, 10, 10, 0},
	}
	for _, c := range cases {
		if got := percentOf(&Props{Min: c.min, Max: c.max, Value: c.value}); got != c.want {
			t.Errorf("min=%d max=%d value=%d → %d, want %d", c.min, c.max, c.value, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"min":10,"max":5,"value":6}`)}, map[string]bool{}); err == nil {
		t.Fatal("max<min 应报错")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"min":0,"max":100,"value":200}`)}, map[string]bool{}); err == nil {
		t.Fatal("值超界应报错")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"min":0,"max":100,"value":40}`)}, map[string]bool{}); err != nil {
		t.Fatalf("合法配置应通过: %v", err)
	}
}

func TestTrackHeightClamp(t *testing.T) {
	for in, want := range map[int]int{0: 10, 2: 4, 100: 32} {
		if got := trackHeight(&Props{Height: in}); got != want {
			t.Errorf("height=%d → %d, want %d", in, got, want)
		}
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("l", parseProps(t, `{"min":0,"max":100,"value":40,"height":12}`), &b)
	css := b.String()
	for _, want := range []string{"sky-lq-fill", "12px", "cubic-bezier(.34,1.56,.64,1)", "var(--sky-c-primary, #2563eb)", "is-dragging"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
