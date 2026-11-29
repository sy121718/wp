package dragsort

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

func TestValidateItems(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{}); err == nil {
		t.Fatal("空项应报未完成")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":" "}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("空名称应报错")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"甲","link":"javascript:alert(1)"}]}`)}, map[string]bool{}); err == nil {
		t.Fatal("危险链接协议应报错")
	}
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"甲","link":"/a"},{"label":"乙","link":"https://example.test/b"}]}`)}, map[string]bool{}); err != nil {
		t.Fatalf("合法链接不应报错: %v", err)
	}
}

func TestValidateRejectsChildren(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"甲"}]}`),
		Children: []*core.Node{{ID: "c1", Type: "core.text"}}}
	if err := c.Validate(node, map[string]bool{}); err == nil {
		t.Fatal("拖拽排序不允许子节点")
	}
}

func TestValidateTooMany(t *testing.T) {
	c := &Component{}
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < maxItems+1; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"label":"项"}`)
	}
	b.WriteString(`]}`)
	if err := c.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(b.String())}, map[string]bool{}); err == nil {
		t.Fatal("超过项上限应报错")
	}
}

func TestBuildView(t *testing.T) {
	p := parseProps(t, `{"handle":true,"name":" order ","items":[
		{"label":" 甲 "},
		{"label":"乙","value":"b","link":"/next"},
		{"label":"丙","link":"javascript:alert(1)"}]}`)
	view := BuildView(p, func(s string) string { return "/en" + s })

	if view.Name != "order" {
		t.Errorf("Name 应去空白，实际 %q", view.Name)
	}
	if !view.Handle || !view.Items[0].ShowHandle {
		t.Error("handle 应传到根与每一项")
	}
	if view.Items[0].Label != "甲" || view.Items[0].Value != "甲" {
		t.Errorf("label 应去空白且 value 回落 label，实际 %+v", view.Items[0])
	}
	if view.Items[1].Value != "b" || !view.Items[1].HasLink || view.Items[1].Href != "/en/next" {
		t.Errorf("显式 value/站内链接应保留并加语言前缀，实际 %+v", view.Items[1])
	}
	// 校验会拦下的危险链接在视图侧同样不输出 href（防御纵深）。
	if view.Items[2].HasLink {
		t.Errorf("危险链接不应产出链接，实际 %+v", view.Items[2])
	}
}

func TestBuildViewShowHandleCompat(t *testing.T) {
	// 历史键名 showHandle 仍可开启手柄（既有文档与默认值沿用该键）。
	if v := BuildView(&Props{Items: []Item{{Label: "甲"}}, ShowHandle: true}, nil); !v.Handle {
		t.Error("showHandle 历史键应等价于 handle")
	}
	if v := BuildView(&Props{Items: []Item{{Label: "甲"}}}, nil); v.Handle {
		t.Error("两者都未开时不应显示手柄")
	}
}

func TestGapClamp(t *testing.T) {
	for in, want := range map[int]int{0: defaultGap, -3: defaultGap, 12: 12, 99: 32} {
		if got := gapOf(&Props{Gap: in}); got != want {
			t.Errorf("gap=%d → %d, want %d", in, got, want)
		}
	}
}

func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("d", parseProps(t, `{"items":[{"label":"a"}],"gap":12,"itemBg":"#fafafa","activeColor":"#0f0"}`), &b)
	css := b.String()
	for _, want := range []string{
		"gap: 12px",
		"background: #fafafa",
		"border-color: #0f0",
		"--sky-ds-shift",
		"--sky-ds-dy",
		".sky-c-d .sky-ds-item.is-dragging",
		".sky-c-d .sky-ds-handle",
		"@media (hover: hover)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
	// 触屏等价反馈：@active 不是媒体查询，直接输出按压规则。
	if !strings.Contains(css, ".sky-c-d .sky-ds-item:not(.is-dragging):active") {
		t.Errorf("应按压反馈落 @active\n%s", css)
	}
}

func TestCompileCSSDefaults(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("d", parseProps(t, `{"items":[{"label":"a"}]}`), &b)
	css := b.String()
	for _, want := range []string{
		"gap: 8px",
		"var(--sky-c-surface, #fff)",
		"var(--sky-c-primary, #2563eb)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("默认配置应输出 %q\n%s", want, css)
		}
	}
}

func TestEnhanceRegistered(t *testing.T) {
	for _, b := range core.OwnedEnhanceBlocks() {
		for _, f := range b.Feats {
			if f == "data-dragsort" {
				return
			}
		}
	}
	t.Error("缺少 data-dragsort 增强特征")
}

func TestTemplateContract(t *testing.T) {
	src, ok := core.OwnedTemplate("dragsort")
	if !ok {
		t.Fatal("dragsort 模板未注册")
	}
	for _, want := range []string{
		`role="listbox"`,
		`role="option"`,
		`data-dragsort`,
		`aria-posinset="{{ item.Pos }}"`,
		`aria-setsize="{{ len(.V.Items) }}"`,
		`class="sky-ds-handle"`,
		`class="sky-ds-label"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("模板缺少 %q\n%s", want, src)
		}
	}
}
