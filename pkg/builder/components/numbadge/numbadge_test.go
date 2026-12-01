package numbadge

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

func TestDisplayCap(t *testing.T) {
	cases := []struct {
		count, max int
		want       string
	}{
		{8, 99, "8"}, {99, 99, "99"}, {100, 99, "99+"}, {5, 0, "5"},
	}
	for _, c := range cases {
		if got := display(&Props{Count: c.count, Max: c.max}); got != c.want {
			t.Errorf("count=%d max=%d → %q, want %q", c.count, c.max, got, c.want)
		}
	}
}

func TestBuildViewLabel(t *testing.T) {
	if v := BuildView(parseProps(t, `{"count":12}`)); !strings.Contains(v.Label, "12") {
		t.Errorf("读屏标签应含数量，实际 %q", v.Label)
	}
}

func TestCompileCSSDot(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("b", parseProps(t, `{"count":3,"dot":true}`), &b)
	css := b.String()
	if !strings.Contains(css, "width: 10px") {
		t.Error("圆点模式应输出 10px 宽")
	}
	var b2 core.CSSBuckets
	compileCSS("b2", parseProps(t, `{"count":3}`), &b2)
	if strings.Contains(b2.String(), "width: 10px") {
		t.Error("非圆点模式不应输出圆点尺寸")
	}
}

func TestValidateChildren(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Children: []*core.Node{{ID: "c"}}}, map[string]bool{"n1": true}); err == nil {
		t.Fatal("数字角标不允许子节点")
	}
}
