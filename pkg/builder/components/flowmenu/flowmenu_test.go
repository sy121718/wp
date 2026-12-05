package flowmenu

import (
	"strings"
	"testing"
	"testing/fstest"

	jet "go_wp/pkg/view/engine"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/view/jet/jettest"
)

func parseProps(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析 props 失败: %v", err)
	}
	return &p
}

// TestBuildViewItems 守菜单项的展示事实：文字去空白、链接过站点解析、
// 外链或开关命中时标记新窗口、每行带上跑马灯副本序号。
func TestBuildViewItems(t *testing.T) {
	p := parseProps(t, `{"items":[
		{"label":" 首页 ","url":"/"},
		{"label":"外链","url":"https://example.com"}
	]}`)
	// 站点解析器只换算站内路径（与 core.RenderContext.ResolveSiteLink 同口径）。
	siteLink := func(path string) string {
		if strings.HasPrefix(path, "/") {
			return "https://site.test" + path
		}
		return path
	}
	v := BuildView(p, siteLink)
	if len(v.Items) != 2 {
		t.Fatalf("菜单行数 = %d, want 2", len(v.Items))
	}
	first := v.Items[0]
	if first.Label != "首页" {
		t.Errorf("文字应去首尾空白，实际 %q", first.Label)
	}
	if first.Href != "https://site.test/" {
		t.Errorf("站内链接应经站点解析，实际 %q", first.Href)
	}
	if first.Blank {
		t.Errorf("站内链接默认不开新窗口，实际 %+v", first)
	}
	if len(first.Copies) != copyCount {
		t.Errorf("跑马灯副本数 = %d, want %d", len(first.Copies), copyCount)
	}
	if second := v.Items[1]; !second.Blank || second.Href != "https://example.com" {
		t.Errorf("https 外链应原样保留并开新窗口，实际 %+v", second)
	}
}

// TestBuildViewOpenInNewTab 守开关：打开后站内链接同样新窗口。
func TestBuildViewOpenInNewTab(t *testing.T) {
	v := BuildView(parseProps(t, `{"openInNewTab":true,"items":[{"label":"首页","url":"/"}]}`), nil)
	if !v.Items[0].Blank {
		t.Error("打开「新窗口打开」后站内链接也应带 target=_blank")
	}
}

// TestBuildViewEmpty 守空 items：不产出任何行，也不 panic。
func TestBuildViewEmpty(t *testing.T) {
	v := BuildView(&Props{}, nil)
	if len(v.Items) != 0 {
		t.Errorf("空 items 应得到 0 行，实际 %d", len(v.Items))
	}
}

func TestValidateRules(t *testing.T) {
	c := &Component{}
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"无菜单项", `{}`, "至少需要一个菜单项"},
		{"空文字", `{"items":[{"label":"  ","url":"/"}]}`, "缺少文字"},
		{"文字过长", `{"items":[{"label":"` + strings.Repeat("长", maxLabelRunes+1) + `","url":"/"}]}`, "文字过长"},
		{"缺链接", `{"items":[{"label":"首页"}]}`, "缺少链接"},
		{"危险链接", `{"items":[{"label":"首页","url":"javascript:alert(1)"}]}`, "链接非法"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := c.ValidateSelf(&core.Node{ID: "n1", Type: Type, Props: []byte(tc.raw)}, map[string]bool{}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("应报含 %q 的错误，实际: %v", tc.want, err)
			}
		})
	}
}

// TestValidateEmptyItemsIncomplete 守「空 items 是可插入的中间态」：
// 归 incomplete 而不是普通错误，编辑器画布能插入、发布时被阻断。
func TestValidateEmptyItemsIncomplete(t *testing.T) {
	err := (&Component{}).ValidateSelf(&core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}, map[string]bool{})
	if err == nil || !strings.Contains(err.Error(), "至少需要一个菜单项") {
		t.Fatalf("空 items 应报未完成，实际: %v", err)
	}
}

// TestValidateRejectsChildren 守原子组件契约：流动菜单不接受子节点。
func TestValidateRejectsChildren(t *testing.T) {
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"items":[{"label":"首页","url":"/"}]}`), Children: []*core.Node{
		{ID: "c1", Type: "core.text", Props: []byte(`{"text":"x"}`)},
	}}
	if err := (&Component{}).Validate(node, map[string]bool{}); err == nil || !strings.Contains(err.Error(), "不允许子节点") {
		t.Fatalf("应拒绝子节点，实际: %v", err)
	}
}

// TestScrollSpeed 守速度换算：越大越快，越界夹到合法档位，零值走默认。
func TestScrollSpeed(t *testing.T) {
	if got := scrollSeconds(&Props{}); got != 100.0/defaultScrollSpeed {
		t.Errorf("默认速度应换算为 %.2f 秒，实际 %.2f", 100.0/defaultScrollSpeed, got)
	}
	slow := scrollSeconds(&Props{ScrollSpeed: 5})
	fast := scrollSeconds(&Props{ScrollSpeed: 25})
	if !(fast < slow) {
		t.Errorf("速度越大循环越短：5→%.2f, 25→%.2f", slow, fast)
	}
	if got := scrollSeconds(&Props{ScrollSpeed: 1e6}); got != 100.0/maxScrollSpeed {
		t.Errorf("超上限应夹到最大速度，实际 %.2f", got)
	}
	if got := scrollSeconds(&Props{ScrollSpeed: 0.01}); got != 100.0/minScrollSpeed {
		t.Errorf("低于下限应夹到最小速度，实际 %.2f", got)
	}
}

// TestRenderTemplateLinks 守模板产物：每行是真实 <a>（键盘可达），
// 跑马灯副本第 0 份参与可访问名、其余 aria-hidden，装饰元素不进读屏。
func TestRenderTemplateLinks(t *testing.T) {
	src, ok := core.OwnedTemplate("flowmenu")
	if !ok {
		t.Fatal("flowmenu 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"flowmenu.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"}).GetTemplate("flowmenu.jet")
	if err != nil {
		t.Fatalf("解析 flowmenu 模板失败: %v", err)
	}
	view := BuildView(parseProps(t, `{"items":[
		{"label":"首页","url":"/"},
		{"label":"外链","url":"https://example.com"}
	]}`), nil)
	root := struct {
		Classes string
		V       View
	}{Classes: "sky-c-fm1", V: view}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	if err := tpl.Execute(&buf, vars, root); err != nil {
		t.Fatalf("渲染 flowmenu 模板失败: %v", err)
	}
	html := buf.String()

	for _, want := range []string{
		`<nav class="sky-c-fm1 sky-fm"`,
		`<a class="sky-fm-row" href="/">`,
		`href="https://example.com" target="_blank" rel="noopener noreferrer"`,
		`sky-fm-band sky-fm-band-l`,
		`sky-fm-zone sky-fm-zone-r`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("产物缺少 %q\n%s", want, html)
		}
	}
	// 每行 4 份副本：只有第 1 份参与可访问名，其余 3 份 aria-hidden。
	if got := strings.Count(html, `class="sky-fm-copy"`); got != 2*copyCount {
		t.Errorf("副本数应为 %d（两行各 %d 份），实际 %d\n%s", 2*copyCount, copyCount, got, html)
	}
	if got := strings.Count(html, `class="sky-fm-copy" inert aria-hidden="true"`); got != 2*(copyCount-1) {
		t.Errorf("其余副本应 inert + aria-hidden（应 %d 个），实际 %d\n%s", 2*(copyCount-1), got, html)
	}
	// 装饰层（色带与热区）逐行各一份，且全部 aria-hidden。
	for _, cls := range []string{"sky-fm-zone-l", "sky-fm-zone-r", "sky-fm-band-l", "sky-fm-band-r"} {
		want := `class="sky-fm-zone ` + cls + `" aria-hidden="true"`
		if strings.HasPrefix(cls, "sky-fm-band") {
			want = `class="sky-fm-band ` + cls + `" aria-hidden="true"`
		}
		if got := strings.Count(html, want); got != 2 {
			t.Errorf("装饰层 %s 应每行一份且 aria-hidden（应 2 个），实际 %d\n%s", cls, got, html)
		}
	}
	if strings.Contains(html, `href=""`) {
		t.Errorf("不应产出空 href\n%s", html)
	}
}

// TestTemplateFieldsMatchView 用 jettest 静态检查模板只读视图里真实存在的字段，
// 防止「Go 侧改了字段名、模板还在读旧名」这类只在渲染期才炸的漂移。
func TestTemplateFieldsMatchView(t *testing.T) {
	src, ok := core.OwnedTemplate("flowmenu")
	if !ok {
		t.Fatal("flowmenu 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{"flowmenu.jet": {Data: []byte(src)}})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	set := jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"})
	view := BuildView(parseProps(t, `{"items":[{"label":"首页","url":"/"}]}`), nil)
	nv := &core.NodeView{Template: "flowmenu", Classes: "sky-c-fm1", V: view, Props: *parseProps(t, `{}`)}
	checker := jettest.New(set)
	if err := checker.Check("flowmenu.jet", jettest.GoValue(nv, "V", "Props")); err != nil {
		t.Fatal(err)
	}
	if checker.Checked["/flowmenu.jet"] == 0 {
		t.Fatal("模板没有检查到任何字段（检查入口写错了？）")
	}
}

func TestFlowMenuPreviewImage(t *testing.T) {
	c := &Component{}
	if err := c.Validate(&core.Node{
		ID: "fm1", Type: Type,
		Props: []byte(`{"items":[{"label":"作品","url":"/work","previewImage":"javascript:alert(1)"}]}`),
	}, map[string]bool{}); err == nil {
		t.Fatal("危险协议预览图应校验失败")
	}
	p := parseProps(t, `{"items":[{"label":"作品","url":"/work","previewImage":"https://cdn.example.com/a.webp"},{"label":"关于","url":"/about"}]}`)
	if err := c.Validate(&core.Node{
		ID: "fm2", Type: Type,
		Props: []byte(`{"items":[{"label":"作品","url":"/work","previewImage":"https://cdn.example.com/a.webp"}]}`),
	}, map[string]bool{}); err != nil {
		t.Fatalf("合法预览图校验失败: %v", err)
	}
	v := BuildView(p, nil)
	if v.Items[0].PreviewImg != "https://cdn.example.com/a.webp" || v.Items[1].PreviewImg != "" {
		t.Fatalf("BuildView PreviewImg 不符预期: %+v", v.Items)
	}
	var b core.CSSBuckets
	compileCSS("fm2", p, &b)
	if css := b.String(); !strings.Contains(css, "sky-fm-preview") {
		t.Fatalf("编译 CSS 应包含 sky-fm-preview:\n%s", css)
	}
}
