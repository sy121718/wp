package bottomsheet

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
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
	withChild := &core.Node{
		ID:       "bs1",
		Type:     Type,
		Props:    []byte(`{"trigger":"Open Mobile Filter Sheet Panel Now","modalId":"filterSheet"}`),
		Children: []*core.Node{{ID: "bs2", Type: Type, Props: []byte(`{"trigger":"内层面板"}`)}},
	}
	if err := c.Validate(withChild, map[string]bool{}); err != nil {
		t.Fatalf("允许嵌套子组件与长触发文案却报错: %v", err)
	}
	hidden := &core.Node{
		ID:    "bsHidden",
		Type:  Type,
		Props: []byte(`{"hideTrigger":true,"modalId":"extSheet","title":"筛选"}`),
	}
	if err := c.Validate(hidden, map[string]bool{}); err != nil {
		t.Fatalf("隐藏自带触发按钮并配 ModalID 应通过校验: %v", err)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-x", ".sky-bs-body", "border: 0;", "border-color: transparent;"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q: %s", want, css)
		}
	}
}

func TestBuildViewTriggerFallback(t *testing.T) {
	if v := BuildView(parseProps(t, `{}`)); v.Trigger == "" || !v.HasTrigger {
		t.Error("缺触发文字应有兜底且默认显示触发按钮")
	}
	if hv := BuildView(parseProps(t, `{"hideTrigger":true,"modalId":"s1"}`)); hv.HasTrigger || hv.ModalID != "s1" {
		t.Errorf("hideTrigger=true 时不应渲染触发按钮: %+v", hv)
	}
}

func TestOverlayRendersBackdropStyles(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{"overlay":true}`), &b)
	if !strings.Contains(b.String(), ".sky-bs::backdrop") {
		t.Fatal("开启遮罩时样式应包含 .sky-bs::backdrop")
	}
	var off core.CSSBuckets
	compileCSS("x", parseProps(t, `{}`), &off)
	if strings.Contains(off.String(), "rgba(0,0,0,.45)") {
		t.Fatal("未开启遮罩时不应输出遮罩配色")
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
	if !strings.Contains(enhanceJS, "[data-sheet-close]") {
		t.Fatalf("底部抽屉增强脚本未监听关闭按钮点击:\n%s", enhanceJS)
	}
	base, err := templates.StaticJS("enhance.js")
	if err != nil || !strings.Contains(enhanceJS, "skyBindDialog") || !strings.Contains(base, "showModal") || !strings.Contains(base, "skyBindDialogOpeners") {
		t.Fatal("底部抽屉应通过 showModal 以模态方式打开")
	}
}

// TestBottomSheetUsesNativeDialog 校验瘦身判据：原生 <dialog>，不再有 details/summary 与手写遮罩。
func TestBottomSheetUsesNativeDialog(t *testing.T) {
	tpl, ok := core.OwnedTemplate("bottomsheet")
	if !ok {
		t.Fatal("底部抽屉模板未注册")
	}
	for _, banned := range []string{"<details", "<summary", "sky-bs-backdrop"} {
		if strings.Contains(tpl, banned) {
			t.Fatalf("底部抽屉模板不应再出现 %q", banned)
		}
	}
	if !strings.Contains(tpl, "<dialog") || !strings.Contains(tpl, "data-sheet-open=") {
		t.Fatal("底部抽屉模板缺少原生 <dialog> 或自带触发按钮的打开声明")
	}
	// 浏览器测试里内联了同一份定位声明（组件 CSS 带变量，测试拿不到编译实例），
	// 这里守住源头：一旦改成居中或去掉贴底，浏览器侧那条断言会静默失真。
	if !strings.Contains(bottomsheetCSS, "margin: auto auto 0") {
		t.Fatal("底部抽屉应贴底（margin: auto auto 0），不要在 dialog 上居中")
	}
}
