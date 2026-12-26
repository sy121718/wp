package templates

import (
	"fmt"
	cartdto "go_wp/internal/module/cart/dto"
	maildto "go_wp/internal/module/mail/dto"
	navigationdto "go_wp/internal/module/navigation/dto"
	orderdto "go_wp/internal/module/order/dto"
	projectdto "go_wp/internal/module/project/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/builder/editor"
	"go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
	"go_wp/pkg/view/jet/jettest"
	"go_wp/pkg/web/webtest"
	"io"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// ReleaseFieldViewForTest 指定真实 HTML 出口的模板与 Go 视图，不复制字段列表。
type ReleaseFieldViewForTest struct {
	Name string
	Data any
	Bare bool
	// Optional 是同一模板的其他真实出口提供的可选键。
	Optional map[string]any
}

// CheckReleaseTemplateFieldsForKnownViews 只供本包外部测试引用；服务视图不会形成生产导入环。
func CheckReleaseTemplateFieldsForKnownViews(t *testing.T, releaseViews []ReleaseFieldViewForTest) {
	t.Helper()
	// 生产装配由 internal/routers/view_ports.go 注入 AssetVersion，PreparePage 才补 jsVer；
	// 夹具照同一接线登记端口，否则页面模板引用 jsVer 会被误判成「视图没有渲染键」。
	view.SetAdminPort(view.AdminPort{AssetVersion: func() string { return "test" }})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	loader, err := newAdminTemplateLoader()
	if err != nil {
		t.Fatal(err)
	}
	checker := jettest.New(jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".html"}))
	jetpkg.InstallRenderScope()
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest("GET", "/admin/pages", nil))
	jetpkg.AttachScope(c)
	page := func(v any) map[string]any {
		data := view.PreparePage(c, view.ViewMap(v))
		view.AttachPagination(data, v)
		return data
	}
	bare := func(v any) map[string]any { return view.PrepareBare(c, view.ViewMap(v)) }
	profile, _ := myProfileTestData(map[string]bool{"myProfileSave": true})
	const navBlock = "admin/partials/nav-nodes.html"
	for _, tc := range []struct {
		name     string
		data     map[string]any
		complete bool
		related  []string
	}{
		{"workbench/layout.html", page(&workbenchdto.CanvasPageResp{}), true, nil},
		{"admin/layout.html", page(nil), false, []string{navBlock}},
		{"admin/partials/sidebar.html", page(nil), false, []string{navBlock}},
		{"admin/my/profile.html", profile, false, nil},
		{"admin/project/theme.html", page(&projectdto.ThemeManagePageResp{}), false, nil},
		{"admin/project/theme_settings.html", page(&projectdto.ThemeSettingsPageResp{}), false, nil},
		{"fragments/inspector_panel.html", bare(&workbenchdto.InspectorPanelResp{Sections: []editor.InspectorSection{}}), true, nil},
		{"fragments/outline_tree.html", bare(&workbenchdto.OutlineTreeResp{}), true, nil},
		{"workbench/diagnostics_list.html", bare(&workbenchdto.DiagnosticsResp{}), true, nil},
		{"workbench/settings_panel.html", bare(&projectdto.SettingsPanelView{Settings: projectdto.SettingsViewResp{}}), true, nil},
		{"workbench/global_panel.html", bare(&projectdto.GlobalPanelView{}), true, nil},
		{"workbench/global_panel.html", bare(&projectdto.GlobalPanelView{Values: map[string]string{}}), true, nil},
		{"site/cart_changed.html", page(&cartdto.CartChangedResp{}), true, nil},
		{"site/cart_checkout.html", page(&cartdto.CheckoutResp{}), true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := "/" + tc.name
			before := checker.Checked[key]
			if err := checker.Check(tc.name, jettest.ViewMap(tc.data, tc.complete), tc.related...); err != nil {
				t.Fatal(err)
			}
			if checker.Checked[key] == before {
				t.Fatal("真实视图未检查任何字段")
			}
		})
	}
	for _, tc := range releaseViews {
		t.Run(tc.Name, func(t *testing.T) {
			prepare := page
			if tc.Bare {
				prepare = bare
			}
			data := prepare(tc.Data)
			maps.Copy(data, tc.Optional)
			if err := checker.Check(tc.Name, jettest.ViewMap(data, true)); err != nil {
				t.Fatal(err)
			}
		})
	}
	if checker.Checked["/"+navBlock] == 0 {
		t.Error("递归导航块没有收到实际 NavItem 类型")
	}
	set, err := fragmentTemplateSet()
	if err != nil {
		t.Fatal(err)
	}
	fragments := jettest.New(set)
	for _, tc := range []struct {
		name string
		data any
	}{
		{"navigation.jet", navigationdto.NavigationFragmentView{}},
		{"mail_template_document.jet", maildto.TemplateDocumentView{}},
		{"mail_template_block.jet", maildto.TemplateBlockView{}},
		{"mail_template_node_inner.jet", maildto.TemplateNodeInnerView{}},
		{"mail_template_unsubscribe.jet", maildto.TemplateUnsubscribeView{}},
		{"mail_template_product_card.jet", maildto.TemplateProductCardView{}},
	} {
		t.Run("fragments/"+tc.name, func(t *testing.T) {
			if err := fragments.Check(tc.name, jettest.GoValue(tc.data)); err != nil {
				t.Fatal(err)
			}
		})
	}
	if fragments.Checked["/navigation_item.jet"] == 0 {
		t.Error("独立导航的递归子片段没有收到实际节点类型")
	}
	for key, count := range fragments.Checked {
		checker.Checked["/fragments"+key] = count
	}
	for key, locations := range fragments.Dynamic {
		checker.Dynamic["/fragments"+key] = locations
	}
	var onlyParse []string
	for _, key := range embeddedTemplateKeys(t) {
		if checker.Checked["/"+key] == 0 {
			onlyParse = append(onlyParse, key)
		}
	}
	t.Logf("含已确认字段的模板（%d）：%v", len(checker.Checked), slices.Sorted(maps.Keys(checker.Checked)))
	t.Logf("上述入口中仍含动态边界的模板（%d）：%v", len(checker.Dynamic), slices.Sorted(maps.Keys(checker.Dynamic)))
	t.Logf("仅解析或没有可确认字段的模板（%d）：\n%s", len(onlyParse), strings.Join(onlyParse, "\n"))
}

func TestReturnWarehouseFieldRenameIsCaughtWithEmptyWarehouses(t *testing.T) {
	const name = "admin/order/return_action.html"
	loader, err := newAdminTemplateLoader()
	if err != nil {
		t.Fatal(err)
	}
	checker := jettest.New(jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".html"}))
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest("GET", "/admin/returns/action", nil))
	jetpkg.InstallRenderScope()
	jetpkg.AttachScope(c)
	data := view.PreparePage(c, view.ViewMap(&orderdto.ReturnActionPageResp{}))
	// 模拟 Go 保留仓库列表、只改名一个模板读取的字段，列表里不放样本。
	data["Warehouses"] = []struct {
		ID, Name, RenamedCode string
		IsDefault             bool
	}{}
	before, _, found := strings.Cut(layeredTemplateSource(t, name), "w.Code")
	if !found {
		t.Fatalf("%s 中缺少仓库字段 w.Code", name)
	}
	location := fmt.Sprintf("%s:%d:", name, strings.Count(before, "\n")+1)
	err = checker.Check(name, jettest.ViewMap(data, true))
	if err == nil || !strings.Contains(err.Error(), location) || !strings.Contains(err.Error(), "w.Code") {
		t.Fatalf("即使没有仓库也必须定位模板中的旧字段：%v", err)
	}
}

func TestRecursiveSidebarFieldRenameIsCaughtEvenWithEmptyMenu(t *testing.T) {
	const name = "admin/partials/nav-nodes.html"
	source := layeredTemplateSource(t, name)
	bad := strings.Replace(source, "nodes=n.Children", "nodes=n.RenamedChildren", 1)
	if bad == source {
		t.Fatal("负例没有改到递归实参")
	}
	loader := jet.NewInMemLoader()
	loader.Set(name, bad)
	loader.Set("admin/partials/probe.html", `{{ import "nav-nodes.html" }}{{ yield navNodes(nodes=.Roots, depth=0, owner="", currentPath="") }}`)
	set := jet.NewSet(loader)
	injectGlobals(set)
	tpl, err := set.GetTemplate("admin/partials/probe.html")
	if err != nil {
		t.Fatal(err)
	}
	data := struct{ Roots []jetpkg.NavItem }{}
	if err := tpl.Execute(io.Discard, nil, data); err != nil {
		t.Fatalf("空菜单没有执行递归，不应在运行时失败：%v", err)
	}
	err = jettest.New(set).Check("admin/partials/probe.html", jettest.GoValue(data), name)
	line := 1 + strings.Count(bad[:strings.Index(bad, "nodes=n.RenamedChildren")], "\n")
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%s:%d:", name, line)) || !strings.Contains(err.Error(), "n.RenamedChildren") {
		t.Fatalf("必须定位到实际导航模板的递归字段：%v", err)
	}
}
