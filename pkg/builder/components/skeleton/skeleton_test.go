package skeleton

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

func TestLineCountClamp(t *testing.T) {
	for in, want := range map[int]int{0: 3, 2: 2, 9: 8} {
		if got := lineCount(&Props{Lines: in}); got != want {
			t.Errorf("lines=%d → %d, want %d", in, got, want)
		}
	}
}

func TestBuildViewLines(t *testing.T) {
	v := BuildView(parseProps(t, `{"lines":4,"avatar":true}`))
	if len(v.LineIndexes) != 4 || !v.Avatar {
		t.Errorf("行数或头像不符: %+v", v)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("s", parseProps(t, `{"lines":2,"lineHeight":16,"radius":8,"shimmer":true}`), &b)
	css := b.String()
	for _, want := range []string{"sky-skel-avatar", "sky-skel-line", "--sky-skel", "sky-skel-shimmer", "16px", "8px"} {
		if !strings.Contains(css, want) && !strings.Contains(css, strings.TrimPrefix(want, "--")) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
}

func TestCompileCSSNoShimmer(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("s", parseProps(t, `{"lines":2}`), &b)
	if strings.Contains(b.String(), "sky-skel-shimmer") {
		t.Error("未开微光时不应输出 shimmer 关键帧")
	}
}

func TestValidateChildren(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Children: []*core.Node{{ID: "c1"}}}
	if err := c.Validate(node, map[string]bool{"n1": true}); err == nil {
		t.Fatal("骨架屏不允许子节点")
	}
}
