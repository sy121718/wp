package nav

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"

	"go_wp/pkg/builder/core"
)

type navTestData struct {
	CustomID string
	Classes  string
	NodeID   string
	V        View
}

func renderNavHTML(t *testing.T, v View) string {
	t.Helper()
	src, ok := core.OwnedTemplate("nav")
	if !ok {
		t.Fatal("nav 模板未在 core 注册（组件包 init 应调用 core.RegisterTemplate）")
	}
	loader := jet.NewInMemLoader()
	loader.Set("nav", src)
	set := jetpkg.NewJetSetFromLoader(loader)
	tpl, err := set.GetTemplate("nav")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars, navTestData{Classes: "sky-c-n1", NodeID: "n1", V: v}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return buf.String()
}

func TestNavJetSubmenuToggleBindsToParent(t *testing.T) {
	v := BuildView(&Props{Items: []Item{
		{Label: "关于", URL: "/about", Children: []Item{
			{Label: "团队", URL: "/team"},
			{Label: "联系", URL: "/contact"},
		}},
	}})
	html := renderNavHTML(t, v)

	for _, want := range []string{
		`id="sky-nav-sub-n1-0"`,
		`class="sky-nav-sub-cover" for="sky-nav-sub-n1-0"`,
		`class="sky-nav-sub-chevron" for="sky-nav-sub-n1-0"`,
		`aria-label="关于 子菜单"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("产物缺少 %q\nHTML=%s", want, html)
		}
	}

	if !strings.Contains(html, `<input type="checkbox" class="sky-nav-sub-toggle`) {
		t.Errorf("触屏开关应是 checkbox（radio 无法取消选中）\nHTML=%s", html)
	}
}

func TestNavJetSubmenuToggleOrder(t *testing.T) {
	v := BuildView(&Props{Items: []Item{
		{Label: "关于", URL: "/about", Children: []Item{{Label: "团队", URL: "/team"}}},
	}})
	html := renderNavHTML(t, v)

	link := strings.Index(html, `>关于</a>`)
	toggle := strings.Index(html, `class="sky-nav-sub-toggle`)
	cover := strings.Index(html, `class="sky-nav-sub-cover`)
	chevron := strings.Index(html, `class="sky-nav-sub-chevron`)

	sub := strings.Index(html, `class="sky-nav-sub"`)

	if link < 0 || toggle < 0 || cover < 0 || chevron < 0 || sub < 0 {
		t.Fatalf("结构不完整（链接 %d / 开关 %d / 覆盖层 %d / 箭头 %d / 子菜单 %d）\nHTML=%s",
			link, toggle, cover, chevron, sub, html)
	}
	if !(link < toggle && toggle < cover && cover < chevron && chevron < sub) {
		t.Errorf("顺序应为 父链接 < 开关 < 覆盖层 < 箭头 < 子菜单（实际 %d/%d/%d/%d/%d）\nHTML=%s",
			link, toggle, cover, chevron, sub, html)
	}
}

func TestNavJetSubmenuToggleOnlyOnParents(t *testing.T) {
	v := BuildView(&Props{Items: []Item{
		{Label: "首页", URL: "/"},
		{Label: "关于", URL: "/about", Children: []Item{{Label: "团队", URL: "/team"}}},
		{Label: "博客", URL: "/blog"},
	}})
	html := renderNavHTML(t, v)

	if n := strings.Count(html, `type="checkbox" class="sky-nav-sub-toggle`); n != 1 {
		t.Errorf("只有带子项的那一项该有开关，实际 %d 个\nHTML=%s", n, html)
	}
	if n := strings.Count(html, `class="sky-nav-sub-cover`); n != 1 {
		t.Errorf("覆盖层应只出现在带子项的项上，实际 %d 个", n)
	}
	if n := strings.Count(html, `class="sky-nav-sub-chevron`); n != 1 {
		t.Errorf("箭头应只出现在带子项的项上，实际 %d 个", n)
	}
}

func TestNavJetSubmenuToggleIDsUnique(t *testing.T) {
	v := BuildView(&Props{Items: []Item{
		{Label: "产品", URL: "/p", Children: []Item{{Label: "甲", URL: "/p/a"}}},
		{Label: "方案", URL: "/s", Children: []Item{{Label: "乙", URL: "/s/a"}}},
		{Label: "支持", URL: "/h", Children: []Item{{Label: "丙", URL: "/h/a"}}},
	}})
	html := renderNavHTML(t, v)

	for _, id := range []string{"sky-nav-sub-n1-0", "sky-nav-sub-n1-1", "sky-nav-sub-n1-2"} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("缺少开关 id %q\nHTML=%s", id, html)
		}

		if n := strings.Count(html, `for="`+id+`"`); n != 2 {
			t.Errorf("id %q 应被覆盖层与箭头各引用一次，实际 %d 次\nHTML=%s", id, n, html)
		}
	}
}

func TestNavJetMobileCollapseUntouched(t *testing.T) {
	v := BuildView(&Props{
		MobileCollapse: true,
		Items:          []Item{{Label: "首页", URL: "/"}},
	})
	html := renderNavHTML(t, v)

	for _, want := range []string{
		`data-nav-collapse`,
		`class="sky-nav-toggle sky-sr-only" id="sky-nav-toggle-n1"`,
		`class="sky-nav-burger" for="sky-nav-toggle-n1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("移动端折叠开关缺少 %q\nHTML=%s", want, html)
		}
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-nav-collapse" {
		t.Errorf("启用移动端折叠后应声明 data-nav-collapse 特征: %v", attrs)
	}
	plain := BuildView(&Props{Items: []Item{{Label: "首页", URL: "/"}}})
	if a, _ := plain.DeclareFeatures(); len(a) != 0 {
		t.Errorf("未启用移动端折叠时不该声明 data-nav-collapse: %v", a)
	}
}

func TestNavJetDrawerBackdropAndClosePresent(t *testing.T) {
	v := BuildView(&Props{
		MobileCollapse: true,
		MobileMode:     "drawer",
		Items:          []Item{{Label: "首页", URL: "/"}},
	})
	html := renderNavHTML(t, v)
	for _, want := range []string{
		`class="sky-nav-backdrop" for="sky-nav-toggle-n1"`,
		`class="sky-nav-drawer-head"`,
		`class="sky-nav-drawer-close" for="sky-nav-toggle-n1"`,
		`aria-label="关闭菜单"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("抽屉导航缺少 %q\nHTML=%s", want, html)
		}
	}
	vert := BuildView(&Props{Orientation: "vertical", MobileCollapse: true, Items: []Item{{Label: "首页", URL: "/"}}})
	if vert.MobileCollapse {
		t.Errorf("竖向菜单 BuildView 不应开启 MobileCollapse")
	}
}

func TestNavUnlinkedLabelsDoNotNavigateOrMatchHome(t *testing.T) {
	items := []Item{
		{Label: "首页", URL: "/"},
		{Label: "没有目标", Children: []Item{{Label: "仅显示文字"}}},
	}
	MarkCurrent(items, "/")
	if !items[0].Current || items[1].Current || items[1].Children[0].Current {
		t.Fatalf("空目标被误认成首页: %+v", items)
	}
	html := renderNavHTML(t, BuildView(&Props{Items: items}))
	if strings.Contains(html, `href=""`) || !strings.Contains(html, `tabindex="-1">没有目标</a>`) || !strings.Contains(html, `<a>仅显示文字</a>`) {
		t.Fatalf("未绑定标题产生了导航或失去归焦节点: %s", html)
	}
}
