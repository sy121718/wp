package treemenu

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

func TestValidate(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空项应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"a","children":[{"label":"b","children":[{"label":"c","children":[{"label":"d"}]}]}]}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("超过 3 层应报错")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"a","url":"javascript:1"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestBuildViewActivePath(t *testing.T) {
	v := BuildView(parseProps(t, `{"activeText":"手机","items":[{"label":"产品","children":[{"label":"手机","url":"#"},{"label":"配件","url":"#"}]}]}`))
	if !v.HasActive {
		t.Error("有激活项时 HasActive 应为真")
	}
	if !v.Items[0].Children[0].Active {
		t.Error("子项「手机」应被点亮")
	}
}

func TestBuildViewBranch(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"a","children":[{"label":"b"}]},{"label":"c"}]}`))
	if !v.Items[0].HasChild || v.Items[1].HasChild {
		t.Errorf("分支判定不符: %+v", v.Items)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", parseProps(t, `{"items":[{"label":"a"}]}`), &b)
	css := b.String()
	for _, want := range []string{"sky-tm-sub", "border-left", "sky-tm-branch", "is-active", "var(--sky-c-primary, #2563eb)"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}
