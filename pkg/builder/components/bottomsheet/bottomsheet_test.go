package bottomsheet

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

func TestValidateEmpty(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("缺内容应报未完成")
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	if !strings.Contains(b.String(), ".sky-c-x") {
		t.Error("CSS 应输出实例作用域根规则")
	}
}

func TestBuildViewTriggerFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{}`)); v.Trigger == "" {
		t.Error("缺触发文字应有兜底")
	}
}

func TestOverlayRendersBackdropStyles(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{"overlay":true}`), &b)
	if !strings.Contains(b.String(), ".sky-bs-backdrop") {
		t.Fatal("开启遮罩时样式应包含 .sky-bs-backdrop")
	}
	var off core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &off)
	if strings.Contains(off.String(), ".sky-bs-backdrop") {
		t.Fatal("未开启遮罩时不应输出遮罩样式")
	}
	if v := BuildView(parseProps(t, `{"overlay":true}`)); !v.Overlay {
		t.Fatal("BuildView 应透出 Overlay")
	}
	attrs, _ := BuildView(&Props{}).DeclareFeatures()
	found := false
	for _, a := range attrs {
		if a == "data-bottom-sheet" {
			found = true
		}
	}
	if !found {
		t.Fatal("应登记 data-bottom-sheet 特征")
	}
}

func TestBottomSheetEnhanceClosesOnCloseButton(t *testing.T) {
	if !strings.Contains(enhanceJS, ".sky-bs-backdrop, .sky-bs-close") {
		t.Fatalf("底部抽屉增强脚本未监听 .sky-bs-close 点击关闭:\n%s", enhanceJS)
	}
}
