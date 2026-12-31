package dialog

import (
	"errors"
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

func TestValidate(t *testing.T) {
	c := &Component{}
	node := func(raw string) *core.Node {
		return &core.Node{ID: "n1", Type: Type, Props: []byte(raw)}
	}
	if err := c.Validate(node(`{}`), map[string]bool{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺标题应报未完成，实际 %v", err)
	}
	if err := c.Validate(node(`{"title":"x","role":"tooltip"}`), map[string]bool{}); err == nil {
		t.Fatal("非法 role 应报错")
	}
	if err := c.Validate(node(`{"title":"x","width":"javascript:1"}`), map[string]bool{}); err == nil {
		t.Fatal("不安全宽度应报错")
	}
	if err := c.Validate(node(`{"title":"x","role":"alertdialog","overlay":true,"visible":true,"width":"90vw","trigger":"Get Started With Free Trial Today","hideTrigger":true,"modalId":"promoModal"}`), map[string]bool{}); err != nil {
		t.Fatalf("合法配置应通过: %v", err)
	}
	if err := c.Validate(node(`{"title":"x","modalId":"123bad"}`), map[string]bool{}); err == nil {
		t.Fatal("数字开头的 modalId 应报错")
	}
	// modalId 与自身节点 ID 相同时不构成冲突。
	if err := c.Validate(&core.Node{ID: "dlgSelf", Type: Type, Props: []byte(`{"title":"自身ID","modalId":"dlgSelf"}`)}, map[string]bool{}); err != nil {
		t.Fatalf("modalId 等于自身节点 ID 时不应报冲突: %v", err)
	}
	withChild := &core.Node{
		ID:       "dlg1",
		Type:     Type,
		Props:    []byte(`{"title":"预约演示","hideTrigger":true,"modalId":"demoDlg"}`),
		Children: []*core.Node{{ID: "child1", Type: Type, Props: []byte(`{"title":"子层"}`)}},
	}
	if err := c.Validate(withChild, map[string]bool{}); err != nil {
		t.Fatalf("允许嵌套子组件却报错: %v", err)
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"trigger":"打开","title":"提示","content":"正文","role":"alertdialog","overlay":true,"visible":true}`))
	if v.Title != "提示" || v.Content != "正文" || v.Role != "alertdialog" || !v.Overlay || !v.Visible || !v.HasTrigger {
		t.Errorf("props 未透出到视图: %+v", v)
	}
	if BuildView(parseProps(t, `{"title":"x"}`)).HasTrigger {
		t.Fatal("未填触发文字不应渲染 summary")
	}
	hv := BuildView(parseProps(t, `{"trigger":"打开","hideTrigger":true,"modalId":"myDlg","title":"x"}`))
	if hv.HasTrigger || hv.ModalID != "myDlg" {
		t.Fatalf("开启隐藏触发器后不应渲染 summary 且应保留 ModalID: %+v", hv)
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-dialog" {
		t.Errorf("应登记 data-dialog 特征: %v", attrs)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"title":"x","overlay":true,"overlayColor":"#00000080","width":"400px"}`), &b)
	css := b.String()
	for _, want := range []string{".sky-c-n1", ".sky-dlg::backdrop", "background: #00000080", "width: min(100%, 400px)", "@starting-style", "transition-behavior: allow-discrete", ".sky-dlg-body", "border: 0;", "border-color: transparent;"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q: %s", want, css)
		}
	}
	var off core.CSSBuckets
	compileCSS("n1", parseProps(t, `{"title":"x"}`), &off)
	if strings.Contains(off.String(), "background: rgba(0,0,0,.45)") {
		t.Fatal("关闭遮罩时不应输出遮罩配色")
	}
}

func TestOwnedTemplateAndEnhance(t *testing.T) {
	tpl, ok := core.OwnedTemplate("dialog")
	if !ok || !strings.Contains(tpl, `role="{{ .V.Role }}"`) || !strings.Contains(tpl, "data-dialog-close") || !strings.Contains(tpl, "_nodewrap") {
		t.Fatal("对话框模板未注册或缺少 role / 关闭动作 / 子组件插槽")
	}
	// 原生 <dialog> 是瘦身判据：遮罩、Esc 与层级由浏览器提供，模板里不该再有 details/summary 与手写遮罩。
	if strings.Contains(tpl, "<details") || strings.Contains(tpl, "<summary") || strings.Contains(tpl, "sky-dlg-backdrop") {
		t.Fatal("对话框应使用原生 <dialog>，不再有 details/summary 与手写遮罩元素")
	}
	if !strings.Contains(tpl, "<dialog") || !strings.Contains(tpl, `data-dialog-open=`) {
		t.Fatal("对话框模板缺少原生 <dialog> 或自带触发按钮的打开声明")
	}
	if !strings.Contains(enhanceJS, "initDialogs") {
		t.Fatal("增强产物缺少初始化函数")
	}
	// 打开入口必须走 showModal：退回 open 属性只有非模态语义，遮罩与焦点陷阱都不生效。
	base, err := templates.StaticJS("enhance.js")
	if err != nil || !strings.Contains(enhanceJS, "skyBindDialog") || !strings.Contains(base, "showModal") || !strings.Contains(base, "skyBindDialogOpeners") {
		t.Fatal("增强产物应通过 showModal 打开对话框")
	}
	matched := false
	for _, block := range core.OwnedEnhanceBlocks() {
		if strings.TrimSpace(block.Source) == strings.TrimSpace(enhanceJS) {
			matched = true
		}
	}
	if !matched {
		t.Fatal("增强产物未注册为增强块（页面会静默失去交互）")
	}
}

func TestPopupTriggerAndFrequencyValidationAndView(t *testing.T) {
	c := &Component{}
	node := func(raw string) *core.Node {
		return &core.Node{ID: "dlg1", Type: Type, Props: []byte(raw)}
	}
	if err := c.Validate(node(`{"title":"x","triggerMode":"shake"}`), map[string]bool{}); err == nil {
		t.Fatal("非法 triggerMode 应报错")
	}
	if err := c.Validate(node(`{"title":"x","triggerMode":"delay","triggerDelaySec":301}`), map[string]bool{}); err == nil {
		t.Fatal("超出 delay 上限应报错")
	}
	if err := c.Validate(node(`{"title":"x","triggerMode":"scroll","triggerScrollPct":101}`), map[string]bool{}); err == nil {
		t.Fatal("超出 scroll 上限应报错")
	}
	if err := c.Validate(node(`{"title":"x","frequencyMode":"hourly"}`), map[string]bool{}); err == nil {
		t.Fatal("非法 frequencyMode 应报错")
	}
	if err := c.Validate(node(`{"title":"x","frequencyMode":"days","frequencyDays":400}`), map[string]bool{}); err == nil {
		t.Fatal("超出 frequencyDays 上限应报错")
	}
	validJSON := `{"title":"首单立减","hideTrigger":true,"triggerMode":"delay","triggerDelaySec":3,"frequencyMode":"days","frequencyDays":7,"popupKey":"welcome-offer"}`
	if err := c.Validate(node(validJSON), map[string]bool{}); err != nil {
		t.Fatalf("合法自动弹窗应通过校验: %v", err)
	}
	v := BuildView(parseProps(t, validJSON))
	if !v.AutoTrigger || v.TriggerMode != "delay" || v.TriggerDelaySec != 3 || v.FrequencyMode != "days" || v.FrequencyDays != 7 || v.PopupKey != "welcome-offer" {
		t.Fatalf("自动弹窗视图字段异常: %+v", v)
	}
	manual := BuildView(parseProps(t, `{"title":"手动","triggerMode":"manual"}`))
	if manual.AutoTrigger {
		t.Fatalf("manual 模式不应标记为 AutoTrigger: %+v", manual)
	}
}

func TestPanelWidthPreservesFlexibleValues(t *testing.T) {
	for _, width := range []string{"auto", "90%", "min(90vw, 480px)", "calc(100% - 24px)"} {
		var bucket core.CSSBuckets
		compileCSS("width", &Props{Width: width}, &bucket)
		if !strings.Contains(bucket.String(), "width: "+width+";") {
			t.Fatalf("可伸缩宽度被改写: %s", bucket.String())
		}
	}
}
