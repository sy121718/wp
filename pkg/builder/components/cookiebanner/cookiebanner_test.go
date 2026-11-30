package cookiebanner

import (
	"errors"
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
	node := func(raw string) *core.Node {
		return &core.Node{ID: "n1", Type: Type, Props: []byte(raw)}
	}
	if err := c.Validate(node(`{}`), map[string]bool{}); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺文案应报未完成，实际 %v", err)
	}
	if err := c.Validate(node(`{"text":"x","position":"middle"}`), map[string]bool{}); err == nil {
		t.Fatal("非法位置应报错")
	}
	if err := c.Validate(node(`{"text":"x","storageKey":"bad key"}`), map[string]bool{}); err == nil {
		t.Fatal("非法键名应报错")
	}
	if err := c.Validate(node(`{"text":"x","storageKey":"site-consent","persist":true}`), map[string]bool{}); err != nil {
		t.Fatalf("合法配置应通过: %v", err)
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"text":"x"}`), Children: []*core.Node{{ID: "c1", Type: Type, Props: []byte(`{}`)}}}, map[string]bool{}); err == nil {
		t.Fatal("原子组件不应有子节点")
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(parseProps(t, `{"text":"提示","acceptText":"同意","rejectText":"拒绝","position":"bottomRight","persist":true,"storageKey":"site-consent"}`))
	if v.Text != "提示" || v.AcceptText != "同意" || !v.HasReject || v.RejectText != "拒绝" {
		t.Errorf("按钮与文案未透出: %+v", v)
	}
	if v.Position != "bottomRight" || !v.Persist || v.StorageKey != "site-consent" {
		t.Errorf("位置/持久化未透出: %+v", v)
	}
	if BuildView(parseProps(t, `{}`)).Text == "" {
		t.Fatal("缺文案应有兜底")
	}
	if BuildView(parseProps(t, `{"text":"提示"}`)).HasReject {
		t.Fatal("未填拒绝文字不应渲染拒绝按钮")
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-cookie-banner" {
		t.Errorf("应登记 data-cookie-banner 特征: %v", attrs)
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("x", parseProps(t, `{"position":"bottomLeft","persist":true}`), &b)
	css := b.String()
	if !strings.Contains(css, ".sky-c-x") || !strings.Contains(css, ".sky-cb-accept") {
		t.Fatalf("CSS 缺少实例作用域或按钮样式: %s", css)
	}
	if !strings.Contains(css, "var(--sky-c-primary, #2563eb)") {
		t.Fatal("接受按钮应带默认主色")
	}
	var top core.CSSBuckets
	compileCSS("x", parseProps(t, `{"position":"top"}`), &top)
	if !strings.Contains(top.String(), "top: 0") {
		t.Fatal("顶部位置应输出 top 规则")
	}
}

func TestOwnedTemplateAndEnhance(t *testing.T) {
	tpl, ok := core.OwnedTemplate("cookiebanner")
	if !ok || !strings.Contains(tpl, "data-cookie-banner") || !strings.Contains(tpl, "data-cookie-choice") {
		t.Fatal("模板未注册或缺少 data 契约")
	}
	if !strings.Contains(enhanceJS, "initCookieBanners") {
		t.Fatal("增强产物缺少初始化函数")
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
