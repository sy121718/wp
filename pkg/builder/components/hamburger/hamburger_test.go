package hamburger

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
		t.Fatal("空菜单应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"x","url":"javascript:1"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险链接应报错")
	}
}

func TestBuildViewLabelFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{"items":[{"label":"a"}]}`)); v.Label != "菜单" {
		t.Errorf("缺 label 应兜底为「菜单」，实际 %q", v.Label)
	}
}

func TestBuildViewExternal(t *testing.T) {
	v := BuildView(parseProps(t, `{"items":[{"label":"a","url":"https://x.com"},{"label":"b","url":"/p"}]}`))
	if !v.Items[0].Blank || v.Items[1].Blank {
		t.Errorf("外链判定不符: %+v", v.Items)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("h", parseProps(t, `{"size":48,"items":[{"label":"a"}]}`), &b)
	css := b.String()
	for _, want := range []string{"sky-hb-btn", "48px", "sky-hb-bars", "sky-hb-in", "[open]", "var(--sky-c-text, #111827)", "sky-hb-full", "sky-hb-item-in"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q", want)
		}
	}
}

func TestBuildViewFullscreen(t *testing.T) {
	if v := BuildView(parseProps(t, `{"items":[{"label":"a"}]}`)); v.IsFullscreen {
		t.Fatal("默认不应开启全屏模式")
	}
	if v := BuildView(parseProps(t, `{"panelMode":"fullscreen","items":[{"label":"a"}]}`)); !v.IsFullscreen {
		t.Fatal("panelMode=fullscreen 应置位 IsFullscreen")
	}
}
