package templates

import (
	"bytes"
	"go_wp/pkg/pagination"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"net/http"
	"strings"
	"testing"
	"time"
)

// renderShell 把磁盘上的壳片段与一段内联调用点拼成一个 Jet 集再渲染：
// 壳只有 block，没有调用点就什么都不输出，所以必须带调用点一起验。
func renderShell(t *testing.T, partialPath, caller string) string {
	t.Helper()
	return renderShellWithAccess(t, partialPath, caller, nil)
}

func renderShellWithAccess(t *testing.T, partialPath, caller string, access func(string, ...string) bool) string {
	t.Helper()
	loader := jet.NewInMemLoader()
	loader.Set("shell.html", layeredTemplateSource(t, partialPath))
	loader.Set("caller.html", caller)
	const emptyShell = "admin/partials/empty_state_shell.html"
	loader.Set(emptyShell, layeredTemplateSource(t, emptyShell))
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	InjectGlobalsForTest(set)

	tmpl, err := set.GetTemplate("caller.html")
	if err != nil {
		t.Fatalf("取模板失败：%v", err)
	}
	var buf bytes.Buffer
	vars := groupDRenderScope().VarMap()
	if access != nil {
		vars.Set("canAccess", access)
	}
	if err := tmpl.Execute(&buf, vars, map[string]any{}); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	return buf.String()
}

func assertContainsAll(t *testing.T, name, html string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("%s 缺少 %s\n实际：%s", name, want, html)
		}
	}
}

func TestCardShellRendersStructure(t *testing.T) {
	html := renderShell(t, "admin/partials/card_shell.html", `{{import "shell.html"}}{{yield cardOpen(title="概览", hint="近 7 天")}}<p>内容</p>{{yield cardClose()}}`)
	assertContainsAll(t, "card_shell", html, []string{
		`<section class="card" data-slot="card">`,
		`<header class="card-header" data-slot="card-header">`,
		`<h2 class="card-title" data-slot="card-title">概览</h2>`,
		`<p class="form-hint">近 7 天</p>`,
		`<div class="card-body" data-slot="card-body">`,
		`<p>内容</p>`,
		`</section>`,
	})
}

func TestCardShellWithoutTitleSkipsHeader(t *testing.T) {
	html := renderShell(t, "admin/partials/card_shell.html", `{{import "shell.html"}}{{yield cardOpen()}}<p>图表</p>{{yield cardClose()}}`)
	if strings.Contains(html, "card-header") {
		t.Errorf("无标题时不应渲染 header，实际：%s", html)
	}
	if !strings.Contains(html, `<p>图表</p>`) {
		t.Errorf("内容槽丢了，实际：%s", html)
	}
}

func TestTabsShellWiresAriaAndHidden(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield tabsOpen(id="dash-tabs")}}` +
		`{{yield tabListOpen()}}` +
		`{{yield tabButton(panel="panel-a", label="销售", active=true)}}` +
		`{{yield tabButton(panel="panel-b", label="浏览")}}` +
		`{{yield tabListClose()}}` +
		`{{yield tabPanelOpen(panel="panel-a", active=true)}}A{{yield tabPanelClose()}}` +
		`{{yield tabPanelOpen(panel="panel-b")}}B{{yield tabPanelClose()}}` +
		`{{yield tabsClose()}}`
	html := renderShell(t, "admin/partials/tabs_shell.html", caller)
	assertContainsAll(t, "tabs_shell", html, []string{
		`<div class="tabs" data-tabs data-slot="tabs" id="dash-tabs">`,
		`<div class="tab-list" role="tablist" data-slot="tabs-list">`,
		`id="panel-a-tab" aria-controls="panel-a" aria-selected="true"`,
		`id="panel-b-tab" aria-controls="panel-b" aria-selected="false" tabindex="-1"`,
		`<div class="tab-panel" data-slot="tabs-content" id="panel-a" role="tabpanel" aria-labelledby="panel-a-tab">`,
	})
	// 非激活面板必须带 hidden：否则两个面板同时显示，切换就成了纯装饰。
	if !strings.Contains(html, `aria-labelledby="panel-b-tab" hidden>`) {
		t.Errorf("非激活面板应带 hidden，实际：%s", html)
	}
}

func TestModalShellMatchesControlContract(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield modalOpen(id="ml-cat", title="新建分类", static=true)}}` +
		`<p>表单</p>{{yield modalFoot()}}<button type="submit">保存</button>{{yield modalClose()}}`
	html := renderShell(t, "admin/partials/modal_shell.html", caller)
	assertContainsAll(t, "modal_shell", html, []string{
		`<dialog class="wb-modal" id="ml-cat" data-modal data-slot="dialog" aria-labelledby="ml-cat-title" data-modal-static>`,
		`<div class="wb-modal-inner" data-slot="dialog-content">`,
		`<header class="wb-modal-head" data-slot="dialog-header">`,
		`<strong id="ml-cat-title">新建分类</strong>`,
		`<button type="button" class="wb-modal-x" data-modal-close`,
		`<div class="wb-modal-body" data-slot="dialog-body">`,
		`<p>表单</p>`,
		`<footer class="wb-modal-foot" data-slot="dialog-footer">`,
		`<button type="submit">保存</button>`,
		`</dialog>`,
	})
	// 关闭按钮必须可被读屏识别：× 本身不是文本。
	if !strings.Contains(html, `aria-label="关闭"`) && !strings.Contains(html, `aria-label="Close"`) {
		t.Errorf("关闭按钮缺少 aria-label，实际：%s", html)
	}
}

// renderShellFiles 与 renderShell 相同，但额外键入若干模板文件并显式传渲染数据。
// 引擎在**声明处**就会执行一次带必填参数的 block（eval.go 的 NodeBlock 分支），
// 所以「带必填参数的递归组件」必须放进被 import 的文件里，与引擎自身测试同形。
func renderShellFiles(t *testing.T, partialPath, caller string, ctx any, extra map[string]string) string {
	t.Helper()
	loader := jet.NewInMemLoader()
	loader.Set("shell.html", layeredTemplateSource(t, partialPath))
	loader.Set("caller.html", caller)
	for name, body := range extra {
		loader.Set(name, body)
	}
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	InjectGlobalsForTest(set)

	tmpl, err := set.GetTemplate("caller.html")
	if err != nil {
		t.Fatalf("取模板失败：%v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, jet.VarMap{}, ctx); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	return buf.String()
}

func TestCardShellSlotsComposeHeaderActionsFooter(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{slot("header", "<b>转义检查</b>")}}` +
		`{{slotRaw("actions", "<a class=\"btn btn-sm\" href=\"/x\">动作</a>")}}` +
		`{{yield cardOpen(title="概览")}}<p>内容</p>` +
		`{{slotRaw("footer", "<button type=\"button\" class=\"btn\">页脚动作</button>")}}` +
		`{{yield cardClose()}}`
	html := renderShell(t, "admin/partials/card_shell.html", caller)
	assertContainsAll(t, "card_shell 插槽", html, []string{
		`<h2 class="card-title" data-slot="card-title">概览</h2>`,
		`<div class="action-row">&lt;b&gt;转义检查&lt;/b&gt;</div>`,
		`<a class="btn btn-sm" href="/x">动作</a>`,
		`<p>内容</p>`,
		`<footer class="action-row" data-slot="card-footer"><button type="button" class="btn">页脚动作</button></footer>`,
		`</section>`,
	})
	// slot() 必须转义，slotRaw() 必须原样透传：两条路不能混。
	if strings.Contains(html, `<b>转义检查</b>`) {
		t.Errorf("slot() 未转义，实际：%s", html)
	}
	header := strings.Index(html, `转义检查`)
	actions := strings.Index(html, `href="/x"`)
	body := strings.Index(html, `<div class="card-body" data-slot="card-body">`)
	footer := strings.Index(html, `<footer class="action-row" data-slot="card-footer">`)
	if !(header < actions && actions < body && body < footer) {
		t.Errorf("插槽落点顺序不对（header=%d actions=%d body=%d footer=%d）：%s", header, actions, body, footer, html)
	}
}

func TestCardShellWithoutSlotsAddsNoEmptyContainer(t *testing.T) {
	html := renderShell(t, "admin/partials/card_shell.html", `{{import "shell.html"}}{{yield cardOpen(title="概览")}}<p>内容</p>{{yield cardClose()}}`)
	for _, forbidden := range []string{`action-row`, `<footer`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("未传插槽时不应输出 %s，实际：%s", forbidden, html)
		}
	}
	if !strings.Contains(html, `<header class="card-header" data-slot="card-header">`) {
		t.Errorf("有标题时既有 header 不该消失，实际：%s", html)
	}
	t.Logf("无插槽渲染产物：%s", html)
}

func TestListShellSlotsComposeActionsToolbarFooter(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{slotRaw("actions", "<a class=\"btn btn-sm\" href=\"/new\">新建</a>")}}` +
		`{{yield listCardOpen(title="列表")}}` +
		`{{slotRaw("toolbar", "<button type=\"button\" class=\"list-tool-btn\">导出</button>")}}` +
		`{{yield listCardTools()}}` +
		`{{yield listCardHeadClose()}}` +
		`<div class="table-wrap"></div>` +
		`{{slotRaw("footer", "<button type=\"button\" class=\"btn\">移除选中</button>")}}` +
		`{{yield listCardClose()}}`
	html := renderShell(t, "admin/partials/list_shell.html", caller)
	assertContainsAll(t, "list_shell 插槽", html, []string{
		`<div class="list-card-actions"><a class="btn btn-sm" href="/new">新建</a>`,
		`<div class="action-row"><button type="button" class="list-tool-btn">导出</button></div>`,
		`<div class="list-card-tools">`,
		`<footer class="action-row"><button type="button" class="btn">移除选中</button></footer>`,
	})
	head := strings.Index(html, `<header class="card-header list-card-head">`)
	actions := strings.Index(html, `href="/new"`)
	toolbar := strings.Index(html, `>导出<`)
	tools := strings.Index(html, `<div class="list-card-tools">`)
	footer := strings.Index(html, `<footer class="action-row">`)
	if !(head < actions && actions < toolbar && toolbar < tools && tools < footer) {
		t.Errorf("插槽落点顺序不对（head=%d actions=%d toolbar=%d tools=%d footer=%d）：%s", head, actions, toolbar, tools, footer, html)
	}
}

func TestListShellWithoutSlotsAddsNoEmptyContainer(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield listCardOpen(title="列表")}}{{yield listCardTools()}}` +
		`{{yield listCardHeadClose()}}<div class="table-wrap"></div>{{yield listCardClose()}}`
	html := renderShell(t, "admin/partials/list_shell.html", caller)
	for _, forbidden := range []string{`class="action-row"`, `<footer`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("未传插槽时不应输出 %s，实际：%s", forbidden, html)
		}
	}
	// 空的动作区容器是既有形状（脚本往这里挂按钮），不属于本次新增的空壳。
	if !strings.Contains(html, `<div class="list-card-actions">`) {
		t.Errorf("既有动作区容器不该消失，实际：%s", html)
	}
	t.Logf("无插槽渲染产物：%s", html)
}

func TestModalShellSlotsComposeHeaderFooter(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{slot("header", "分类说明")}}` +
		`{{yield modalOpen(id="ml-cat", title="新建分类")}}<p>表单</p>` +
		`{{slotRaw("footer", "<span class=\"form-hint\">页脚说明</span>")}}` +
		`{{yield modalFoot()}}<button type="submit">保存</button>{{yield modalClose()}}`
	html := renderShell(t, "admin/partials/modal_shell.html", caller)
	assertContainsAll(t, "modal_shell 插槽", html, []string{
		`<header class="wb-modal-head" data-slot="dialog-header">`,
		`<strong id="ml-cat-title">新建分类</strong>`,
		`<div class="action-row">分类说明</div>`,
		`<footer class="wb-modal-foot" data-slot="dialog-footer">`,
		`<span class="form-hint">页脚说明</span>`,
		`<button type="submit">保存</button>`,
	})
	head := strings.Index(html, `<header class="wb-modal-head" data-slot="dialog-header">`)
	header := strings.Index(html, `分类说明`)
	foot := strings.Index(html, `<footer class="wb-modal-foot" data-slot="dialog-footer">`)
	slotFoot := strings.Index(html, `<span class="form-hint">页脚说明</span>`)
	save := strings.Index(html, `<button type="submit">保存</button>`)
	if !(head < header && foot < slotFoot && slotFoot < save) {
		t.Errorf("插槽落点顺序不对（head=%d header=%d foot=%d slotFoot=%d save=%d）：%s", head, header, foot, slotFoot, save, html)
	}
}

func TestModalShellWithoutSlotsAddsNoEmptyContainer(t *testing.T) {
	caller := `{{import "shell.html"}}{{yield modalOpen(id="ml-cat", title="新建分类")}}<p>表单</p>` +
		`{{yield modalFoot()}}<button type="submit">保存</button>{{yield modalClose()}}`
	html := renderShell(t, "admin/partials/modal_shell.html", caller)
	if strings.Contains(html, `class="action-row"`) {
		t.Errorf("未传插槽时不应输出空插槽容器，实际：%s", html)
	}
}

func TestDrawerShellSlotsComposeHeaderFooter(t *testing.T) {
	page := `{{import "partials/drawer_shell.html"}}` +
		`{{slot("header", "对象摘要")}}` +
		`{{yield drawerOpen(id="payment-channel-form", action="/admin/payments/settings/save")}}` +
		`<label>通道<input name="title"></label>` +
		`{{slotRaw("footer", "<label>Webhook<input readonly value=\"/x\"></label>")}}` +
		`{{yield drawerClose(saveLabel="保存", cancelLabel="取消")}}`
	html := shellProbeSet(t, page).render(t, map[string]any{"csrf_token": "tok-3"})
	assertContainsAll(t, "drawer_shell 插槽", html, []string{
		`<div data-write-result></div>`,
		`<div class="action-row">对象摘要</div>`,
		`<label>Webhook<input readonly value="/x"></label>`,
		`<div class="form-actions">`,
		`name="csrf_token" value="tok-3"`,
		`</form>`,
	})
	errSlot := strings.Index(html, `<div data-write-result></div>`)
	header := strings.Index(html, `<div class="action-row">对象摘要</div>`)
	field := strings.Index(html, `<label>通道<input name="title"></label>`)
	slotFoot := strings.Index(html, `<label>Webhook<input readonly value="/x"></label>`)
	actions := strings.Index(html, `<div class="form-actions">`)
	closeIdx := strings.LastIndex(html, `</form>`)
	if !(errSlot < header && header < field && field < slotFoot && slotFoot < actions && actions < closeIdx) {
		t.Errorf("插槽落点顺序不对（err=%d header=%d field=%d slotFoot=%d actions=%d close=%d）：%s",
			errSlot, header, field, slotFoot, actions, closeIdx, html)
	}
}

func TestDrawerShellWithoutSlotsAddsNoEmptyContainer(t *testing.T) {
	page := `{{import "partials/drawer_shell.html"}}` +
		`{{yield drawerOpen(id="payment-channel-form", action="/admin/payments/settings/save")}}` +
		`<label>通道<input name="title"></label>` +
		`{{yield drawerClose(saveLabel="保存", cancelLabel="取消")}}`
	html := shellProbeSet(t, page).render(t, map[string]any{"csrf_token": "tok-4"})
	if strings.Contains(html, `class="action-row"`) {
		t.Errorf("未传插槽时不应输出空插槽容器，实际：%s", html)
	}
	if !strings.HasPrefix(strings.TrimSpace(html), "<form data-drawer-fragment") {
		t.Errorf("根表单契约丢了，实际：%s", html)
	}
}

// 嵌套：子卡进入时认领自己的插槽，退出后恢复父级待领插槽，
// 所以子卡拿不到父插槽，父插槽也不会被子卡截走。
func TestShellSlotsDoNotLeakAcrossNestedBlocks(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{slot("header", "父页头")}}` +
		`{{yield cardOpen(title="父")}}` +
		`{{slot("header", "子页头")}}` +
		`{{yield cardOpen(title="子")}}子内容` +
		`{{slot("footer", "子页脚")}}` +
		`{{yield cardClose()}}` +
		`父内容` +
		`{{slot("footer", "父页脚")}}` +
		`{{yield cardClose()}}`
	html := renderShell(t, "admin/partials/card_shell.html", caller)
	for _, name := range []string{"父页头", "子页头", "父页脚", "子页脚"} {
		if got := strings.Count(html, name); got != 1 {
			t.Errorf("%s 出现 %d 次，应为 1", name, got)
		}
	}
	childStart := strings.Index(html, `<h2 class="card-title" data-slot="card-title">子</h2>`)
	childEnd := strings.Index(html, `父内容`)
	if childStart < 0 || childEnd < 0 || childEnd < childStart {
		t.Fatalf("子卡区间缺失：%s", html)
	}
	if seg := html[childStart:childEnd]; strings.Contains(seg, "父页脚") || strings.Contains(seg, "父页头") {
		t.Errorf("父插槽串进了子卡：%s", seg)
	}
	if strings.Index(html, "子页脚") > strings.Index(html, "父页脚") {
		t.Errorf("子卡应整体在父卡页脚之前：%s", html)
	}
}

type slotTreeNode struct {
	Title    string
	Children []slotTreeNode
}

// 真递归：每层 card 各自认领本层 header，三层互不串槽。
func TestShellSlotsIsolateAcrossRecursiveBlocks(t *testing.T) {
	comps := `{{import "shell.html"}}` +
		`{{block tree(n)}}` +
		`{{slot("header", sprintf("头-%s", n.Title))}}` +
		`{{yield cardOpen(title=n.Title)}}` +
		`{{range _, c := n.Children}}{{yield tree(n=c)}}{{end}}` +
		`{{yield cardClose()}}` +
		`{{end}}`
	caller := `{{import "comps.html"}}{{yield tree(n=.Root)}}`
	ctx := map[string]any{"Root": slotTreeNode{Title: "R", Children: []slotTreeNode{
		{Title: "C1"}, {Title: "C2"},
	}}}
	html := renderShellFiles(t, "admin/partials/card_shell.html", caller, ctx, map[string]string{"comps.html": comps})
	if got := strings.Count(html, "头-"); got != 3 {
		t.Errorf("应出现 3 个层头，实际 %d：%s", got, html)
	}
	order := []string{
		`<h2 class="card-title" data-slot="card-title">R</h2>`, "头-R",
		`<h2 class="card-title" data-slot="card-title">C1</h2>`, "头-C1",
		`<h2 class="card-title" data-slot="card-title">C2</h2>`, "头-C2",
	}
	prev := -1
	for _, token := range order {
		idx := strings.Index(html, token)
		if idx < 0 {
			t.Fatalf("缺少 %s：%s", token, html)
		}
		if idx < prev {
			t.Errorf("递归层顺序不对，%s 出现在前一项之前：%s", token, html)
			break
		}
		prev = idx
	}
}

// ui-kit 陈列页是四个壳的活文档，它的示范调用点必须真能渲染出插槽产物：
// 引擎在 block 入口认领待领插槽，写错位置的插槽会被静默吞掉，只有渲染断言能发现。
func TestUIKitPageRendersSlotDemos(t *testing.T) {
	set := newAdminTitleSet(t)
	data := adminTitleData(TranslateFunc("zh-CN"), "zh-CN")
	data["StreamURL"] = "/admin/dev/ui-kit/stream"
	out, err := render(t, set, "admin/system/ui_kit", data)
	if err != nil {
		t.Fatalf("ui-kit 渲染失败：%v", err)
	}
	assertContainsAll(t, "ui-kit 插槽示范", out, []string{
		`<a class="wb-menu-item" role="menuitem" data-slot="dropdown-item" href="/admin/dev/ui-kit">`,
		`<button type="button" class="wb-menu-item is-danger" role="menuitem" data-slot="dropdown-item">`,
		`id="uikit-popover" class="wb-popover-panel"`,
		`<div class="ui-skeleton-card" data-slot="skeleton" aria-hidden="true">`,
		`<dialog class="wb-modal" id="uikit-modal"`,
		`<dl class="kv kv--compact kv--bordered">`, `<div class="stat-grid stat-grid-three">`,
		// cardShell：actions 落在标题行内，footer 落在卡底
		`<div class="action-row"><a class="btn btn-sm btn-ghost" href="/admin/dev/ui-kit">`,
		`<footer class="action-row" data-slot="card-footer"><button type="button" class="btn btn-sm" data-modal-open="uikit-modal">`,
		// listShell：actions 落在动作区，toolbar 落在统一工具栏之前，footer 落在卡底
		`<div class="list-card-actions"><a class="btn btn-sm" href="/admin/dev/ui-kit">`,
		`<div class="action-row"><button type="button" class="list-tool-btn" data-toggle-target="#uikit-detail"`,
		`<footer class="action-row"><span class="text-mute text-sm">开发环境专用`,
		// modalShell：header 落在标题旁，footer 落在底栏按钮之前
		`<strong id="uikit-modal-title">插槽部件</strong>`,
		`<div class="action-row">cardShell / tabsShell / modalShell</div>`,
		`<div class="action-row">开发环境专用`,
	})
	// toolbar 插槽必须真的在统一工具栏之前：写错到 listCardOpen 之前会被它吞掉。
	toolbar := strings.Index(out, `class="list-tool-btn" data-toggle-target="#uikit-detail"`)
	tools := strings.Index(out, `<div class="list-card-tools">`)
	if toolbar < 0 || tools < 0 || toolbar > tools {
		t.Errorf("listShell toolbar 插槽落点不对（toolbar=%d tools=%d）", toolbar, tools)
	}
	if strings.Contains(out, "{{") {
		t.Errorf("模板残留未解析的表达式")
	}
}

// 本次改动的页面必须真能被引擎解析：门禁脚本只看标签，不看 Jet 表达式。
func TestSlotMigratedPagesParse(t *testing.T) {
	set := newAdminTitleSet(t)
	for _, name := range []string{
		"admin/page/pages_stale",
		"admin/system/menus",
		"admin/payment/transactions",
		"admin/system/ui_kit",
	} {
		if _, err := set.GetTemplate(name); err != nil {
			t.Errorf("%s 解析失败：%v", name, err)
		}
	}
}

// 支付流水页分页统一走 <nav x-pagination>：翻页链接携带筛选条件，
// 无数据时不渲染分页条与多余空 <footer>。
func TestTransactionsFooterSlotCarriesPagerButtons(t *testing.T) {
	set := newAdminTitleSet(t)
	data := adminTitleData(TranslateFunc("zh-CN"), "zh-CN")
	data["Projects"] = []map[string]any{{"ID": "p1", "Name": "官网"}}
	data["Transactions"] = []map[string]any{{
		"OrderNo": "A-1", "ChannelCode": "wechat", "Driver": "wechat", "Kind": "payment", "Status": "paid",
		// 金额走 money(cents, symbol)：必须是整数分，字符串会被模板函数拒绝。
		"AmountMinor": int64(1999), "Currency": "CNY", "CreateTime": time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}}
	data["Query"] = map[string]any{"ProjectID": "p1", "OrderNo": "", "Code": "", "Status": ""}
	data["Pagination"] = pagination.NewPage(120, 3, 25)

	out, err := render(t, set, "admin/payment/transactions", data)
	if err != nil {
		t.Fatalf("支付流水页渲染失败：%v", err)
	}
	assertContainsAll(t, "transactions 分页条", out, []string{
		`<nav class="pagination"`,
		`page=2`,
		`page=4`,
		`共 120 条`,
	})
	if strings.Contains(out, "%!") {
		t.Errorf("页码格式化出错（出现 %%! 占位）：%s", out)
	}

	first := adminTitleData(TranslateFunc("zh-CN"), "zh-CN")
	first["Projects"] = data["Projects"]
	first["Transactions"] = []map[string]any{}
	first["Query"] = data["Query"]
	first["Pagination"] = pagination.NewPage(0, 1, 25)
	out, err = render(t, set, "admin/payment/transactions", first)
	if err != nil {
		t.Fatalf("空结果渲染失败：%v", err)
	}
	if strings.Contains(out, `<footer class="action-row">`) || strings.Contains(out, `<nav class="pagination"`) {
		t.Errorf("无数据时不该输出分页条或空卡底：%s", out)
	}
}

// slotRaw 不转义，而站点词条的 item_value 运营可在后台改：词条必须再包一层 html()。
// 用真实页面 + 恶意词条值验一遍，避免「模板写对了、词条能逃逸」。
func TestSlotRawDictionaryTextIsEscaped(t *testing.T) {
	set := newAdminTitleSet(t)
	evil := func(key, fallback string) string {
		if key == "pgListListHead" {
			return `</a><script>alert(1)</script>`
		}
		return TranslateFunc("zh-CN")(key, fallback)
	}
	data := adminTitleData(evil, "zh-CN")
	data["Available"] = true
	data["Total"] = 0
	data["Rows"] = []map[string]any{}
	data["Truncated"] = false
	data["Limit"] = 0

	out, err := render(t, set, "admin/page/pages_stale", data)
	if err != nil {
		t.Fatalf("待重建清单页渲染失败：%v", err)
	}
	// 静态骨架照常输出，词条被转义成文本。
	assertContainsAll(t, "slotRaw 词条转义", out, []string{
		`<a class="btn btn-sm btn-ghost" href="/admin/pages">`,
		`&lt;/a&gt;&lt;script&gt;alert(1)&lt;/script&gt;`,
	})
	if strings.Contains(out, `<script>alert(1)`) {
		t.Errorf("词条未包 html()：slotRaw 里出现了可执行标记：%s", out)
	}
	if i := strings.Index(out, `<div class="list-card-actions">`); i >= 0 {
		seg := out[i:]
		if j := strings.Index(seg, "</div>"); j > 0 {
			t.Logf("动作区实际产物：%s", seg[:j+6])
		}
	}
}

func TestAlertShellRendersTonesAndLiveRegion(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{yield alertOpen(tone="warning", title="注意", live="assertive")}}<p>风险提示</p>` +
		`{{slotRaw("actions", "<a class=\"btn btn-sm\" href=\"/fix\">处理</a>")}}{{yield alertClose()}}` +
		`{{yield alertOpen(tone="unknown", live="polite")}}<p>兜底</p>{{yield alertClose()}}` +
		`{{yield alertOpen(tone="danger", title="<b>转义</b>")}}内容{{yield alertClose()}}`
	html := renderShell(t, "admin/partials/alert_shell.html", caller)
	assertContainsAll(t, "alert_shell", html, []string{
		`<div class="ui-alert ui-alert-warning" data-slot="alert" role="alert">`,
		`<strong class="ui-alert-title" data-slot="alert-title">注意</strong>`,
		`<div class="ui-alert-actions action-row" data-slot="alert-actions"><a class="btn btn-sm" href="/fix">处理</a></div>`,
		`<div class="ui-alert ui-alert-info" data-slot="alert" role="status">`,
		`<div class="ui-alert ui-alert-danger" data-slot="alert">`,
		`<strong class="ui-alert-title" data-slot="alert-title">&lt;b&gt;转义&lt;/b&gt;</strong>`,
	})
	if strings.Contains(html, `<b>转义</b>`) {
		t.Errorf("alert_shell title 未转义：%s", html)
	}
}

func TestStatShellRendersGridDeltaLinkAndSlots(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`<div class="stat-grid stat-grid-three">` +
		`{{slot("header", "实时")}}` +
		`{{slotRaw("footer", "<span>近 7 天</span>")}}` +
		`{{yield statCard(label="订单", value="128", delta="+12%", deltaTone="up", note="较昨日")}}` +
		`{{yield statCard(label="异常", value="3", delta="-2%", deltaTone="down", href="/admin/orders")}}` +
		`{{yield statCard(label="恶意链接", value="0", href="javascript:alert(1)")}}` +
		`</div>`
	html := renderShellWithAccess(t, "admin/partials/stat_shell.html", caller, func(string, ...string) bool { return true })
	assertContainsAll(t, "stat_shell", html, []string{
		`<div class="stat-grid stat-grid-three">`,
		`<div class="card stat-card">`,
		`<div class="stat-label"><span>订单</span>实时</div>`,
		`<div class="stat-value">128</div>`,
		`<span class="stat-delta stat-delta-up">+12%</span>`,
		`<div class="stat-note">较昨日</div>`,
		`<div class="stat-footer"><span>近 7 天</span></div>`,
		`<a class="card stat-card stat-card-link" href="/admin/orders">`,
		`<span class="stat-delta stat-delta-down">-2%</span>`,
	})
	if strings.Contains(html, `javascript:alert`) {
		t.Errorf("stat_shell href 未过 safeURL 过滤：%s", html)
	}
}

func TestDataListShellRendersSemanticDLAndRichItem(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{yield dataListOpen(density="compact", bordered=true)}}` +
		`{{yield dataListItem(label="订单号", value="ORD-1001")}}` +
		`{{yield dataListItemOpen(label="状态", wide=true)}}<span x-badge tone="success">已付款</span>{{yield dataListItemClose()}}` +
		`{{yield dataListClose()}}`
	html := renderShellFiles(t, "admin/partials/data_list_shell.html", caller, map[string]any{}, map[string]string{
		"admin/partials/badge_shell.html": layeredTemplateSource(t, "admin/partials/badge_shell.html"),
	})
	assertContainsAll(t, "data_list_shell", html, []string{
		`<dl class="kv kv--compact kv--bordered">`,
		`<div class="kv-item">`,
		`<dt>订单号</dt>`,
		`<dd>ORD-1001</dd>`,
		`<div class="kv-item kv-item--wide">`,
		`<dt>状态</dt>`,
		`<span class="badge badge-success">已付款</span>`,
		`</dl>`,
	})
}

func TestDropdownMenuShellRendersMenuAndSafeURL(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{yield dropdownOpen(id="row-menu", label="更多")}}` +
		`{{yield dropdownLink(label="编辑", href="/admin/edit/1")}}` +
		`{{yield dropdownLink(label="恶意", href="javascript:alert(1)")}}` +
		`{{yield dropdownSep()}}` +
		`{{yield dropdownItem(label="删除", danger=true)}}` +
		`{{yield dropdownClose()}}`
	html := renderShell(t, "admin/partials/dropdown_menu_shell.html", caller)
	assertContainsAll(t, "dropdown_menu_shell", html, []string{
		`data-dropdown data-slot="dropdown" data-state="closed" data-align="end"`,
		`aria-haspopup="menu" aria-expanded="false" aria-controls="row-menu"`,
		`id="row-menu" class="wb-menu-panel" role="menu" data-dropdown-panel data-slot="dropdown-content"`,
		`<a class="wb-menu-item" role="menuitem" data-slot="dropdown-item" href="/admin/edit/1">编辑</a>`,
		`<div class="wb-menu-sep" role="separator" data-slot="dropdown-separator"></div>`,
		`<button type="button" class="wb-menu-item is-danger" role="menuitem" data-slot="dropdown-item">删除</button>`,
	})
	if strings.Contains(html, `javascript:alert`) {
		t.Errorf("dropdown_menu_shell href 未过 safeURL 过滤：%s", html)
	}
}

func TestPopoverShellRendersSlotsAndAria(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{yield popoverOpen(id="kpi-pop", label="说明", title="口径")}}<p>已支付订单</p>{{yield popoverClose()}}`
	html := renderShell(t, "admin/partials/popover_shell.html", caller)
	assertContainsAll(t, "popover_shell", html, []string{
		`data-popover data-slot="popover" data-state="closed" data-align="start"`,
		`aria-expanded="false" aria-controls="kpi-pop"`,
		`id="kpi-pop" class="wb-popover-panel" data-popover-panel data-slot="popover-content"`,
		`<strong class="wb-popover-title">口径</strong>`,
		`data-popover-close`,
		`<p>已支付订单</p>`,
	})
}

func TestSkeletonRendersAriaHiddenBlocks(t *testing.T) {
	caller := `{{import "shell.html"}}` +
		`{{yield skeletonLine(width="md")}}` +
		`{{yield skeletonBlock(height="lg")}}` +
		`{{yield skeletonCard(lines=4)}}`
	html := renderShell(t, "admin/partials/skeleton.html", caller)
	assertContainsAll(t, "skeleton", html, []string{
		`class="ui-skeleton ui-skeleton-line ui-skeleton-line--md" data-slot="skeleton" aria-hidden="true"`,
		`class="ui-skeleton ui-skeleton-block ui-skeleton-block--lg" data-slot="skeleton" aria-hidden="true"`,
		`class="ui-skeleton-card" data-slot="skeleton" aria-hidden="true"`,
		`ui-skeleton-line--sm`,
	})
}

func TestWidgetShellAndXWidgetRenderContract(t *testing.T) {
	renderPage := func(page string, ctx map[string]any) string {
		t.Helper()
		files := map[string]string{
			"/admin/partials/widget_shell.html": layeredTemplateSource(t, "admin/partials/widget_shell.html"),
			"/admin/partials/skeleton.html":     layeredTemplateSource(t, "admin/partials/skeleton.html"),
			"/admin/probe_page.html":            page,
		}
		set := memSet(t, files)
		InjectGlobalsForTest(set)
		out, err := render(t, set, "/admin/probe_page.html", ctx)
		if err != nil {
			t.Fatalf("渲染 div x-widget 失败: %v", err)
		}
		return out
	}

	page := `<div x-widget id="orders-w" :src=".URL" trigger="intersect" lines="4" include="#flt" class="span-2"></div>`
	allowAll := func(string, ...string) bool { return true }
	html := renderPage(page, map[string]any{
		"t":         func(_ string, fb string, _ ...any) string { return fb },
		"URL":       "/admin/orders/widgets/recent",
		"canAccess": allowAll,
	})
	assertContainsAll(t, "x-widget 渲染", html, []string{
		`class="ui-widget span-2"`,
		`id="orders-w"`,
		`data-widget`,
		`data-widget-state="loading"`,
		`data-read-src="/admin/orders/widgets/recent"`,
		`data-read-trigger="intersect"`,
		`data-read-target="this"`,
		`data-read-swap="outerHTML"`,
		`data-read-include="#flt"`,
		`class="ui-skeleton-card"`,
		`ui-skeleton-line--sm`,
		`<div class="ui-widget-error" data-widget-error hidden>`,
		`<div class="ui-widget-error-msg" data-write-status role="status" hidden></div>`,
		`<button type="button" class="btn btn-sm ui-widget-retry" data-widget-retry>重试</button>`,
	})

	// 未注入 canAccess 时必须 fail-closed 不渲染，防止权限 port 缺位时误暴露。
	missingPort := renderPage(`<div x-widget src="/admin/orders/widgets/recent"></div>`, map[string]any{
		"t": func(_ string, fb string, _ ...any) string { return fb },
	})
	if strings.TrimSpace(missingPort) != "" {
		t.Fatalf("未注入 canAccess 时应 fail-closed 输出空串，实际：%s", missingPort)
	}

	// 危险协议即使放行也应被拦截（生产 CanAccess 会直接拒掉，且 safeURL 兜底）。
	badURL := renderPage(`<div x-widget src="javascript:alert(1)"></div>`, map[string]any{
		"t":         func(_ string, fb string, _ ...any) string { return fb },
		"canAccess": func(raw string, _ ...string) bool { return !strings.HasPrefix(raw, "javascript:") },
	})
	if strings.TrimSpace(badURL) != "" {
		t.Fatalf("非法 src 不应渲染出 widget，实际：%s", badURL)
	}

	// 默认按 src 路径鉴权；指定 authz 时改为校验 authz 路径（与权限 code 修改解耦）。
	defaultPage := `<div x-widget src="/admin/orders/widgets/recent?range=7d"></div>`
	denied := renderPage(defaultPage, map[string]any{
		"t":         func(_ string, fb string, _ ...any) string { return fb },
		"canAccess": func(string, ...string) bool { return false },
	})
	if strings.TrimSpace(denied) != "" {
		t.Fatalf("无权限时不应对用户渲染 div x-widget，实际：%s", denied)
	}

	var checkedPath string
	authzPage := `<div x-widget src="/admin/orders/widgets/recent?range=7d" authz="/api/order/overview"></div>`
	allowed := renderPage(authzPage, map[string]any{
		"t": func(_ string, fb string, _ ...any) string { return fb },
		"canAccess": func(raw string, _ ...string) bool {
			checkedPath = raw
			return raw == "/api/order/overview"
		},
	})
	if checkedPath != "/api/order/overview" || !strings.Contains(allowed, `data-read-src="/admin/orders/widgets/recent?range=7d"`) {
		t.Fatalf("显式 authz 路径校验失败（checked=%q）：%s", checkedPath, allowed)
	}
}

// TestCanAccessSupportsOptionalMethodInJet 用真实 Jet 渲染验证 canAccess 的一参（默认 GET）
// 与二参（显式方法）调用形态，以及只读权限与读写权限的区分。
func TestCanAccessSupportsOptionalMethodInJet(t *testing.T) {
	// 虚构测试路径：只验证方法透传与渲染分支，不代表任何生产授权路径。
	const testPath = "/__test__/permission"
	const probe = `{{if canAccess(.Path)}}READ{{end}}` +
		`{{if canAccess(.Path, "POST")}}WRITE{{end}}`
	set := memSet(t, map[string]string{"admin/probe_page.html": probe})
	InjectGlobalsForTest(set)

	var calls []string
	renderProbe := func(allowWrite bool) string {
		t.Helper()
		calls = nil
		out, err := render(t, set, "admin/probe_page.html", map[string]any{
			"Path": testPath,
			"canAccess": func(raw string, method ...string) bool {
				m := http.MethodGet
				if len(method) > 0 {
					m = method[0]
				}
				calls = append(calls, raw+" "+m)
				return raw == testPath && (m == http.MethodGet || (allowWrite && m == http.MethodPost))
			},
		})
		if err != nil {
			t.Fatalf("渲染 canAccess 探针失败：%v", err)
		}
		return out
	}

	readOnly := renderProbe(false)
	if readOnly != "READ" {
		t.Fatalf("只读权限应只渲染 READ，实际：%q", readOnly)
	}
	if len(calls) != 2 || calls[0] != testPath+" GET" || calls[1] != testPath+" POST" {
		t.Fatalf("一参/二参方法透传不符，实际：%#v", calls)
	}

	readWrite := renderProbe(true)
	if readWrite != "READWRITE" {
		t.Fatalf("读写权限应渲染 READWRITE，实际：%q", readWrite)
	}
}

func TestNativeComponentHostsRender(t *testing.T) {
	tpl, err := newAdminTestSet().Parse("admin/native-components.html", `{{import "/admin/partials/dropdown_menu_shell.html"}}
{{import "/admin/partials/table_thumb.html"}}{{import "/admin/partials/badge_shell.html"}}
<form method="post">
 <input x-csrf type="hidden">
 <table><tbody>
  <tr><td x-row-check value="row-1" selectable></td><td><span x-badge tone="info">{{.Title}}</span></td></tr>
  <tr><td x-row-check value="row-2" form="outside"></td><td>{{yield tableThumb(src=.Image, alt="占位")}}</td></tr>
 </tbody></table>
 {{yield badgeSelectionCount(label="已选 {n} 项")}}
</form>
{{yield dropdownOpen(id="row-menu", label="操作")}}
 {{yield dropdownLink(href=.Href, label=.Title)}}
 {{yield dropdownLink(href="javascript:alert(1)", label="恶意")}}
 {{yield dropdownSep()}}
 {{yield dropdownItem(danger=true, label="删除")}}
{{yield dropdownClose()}}`)
	if err != nil {
		t.Fatal(err)
	}
	vars := groupDRenderScope().VarMap()
	vars.Set("csrf_token", `test"<`)
	var out strings.Builder
	if err := tpl.Execute(&out, vars, map[string]any{"Title": "<编辑>", "Image": "", "Href": "/admin/edit?q=a&lang=zh"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	assertContainsAll(t, "原生宿主", got, []string{
		`<input type="hidden" name="csrf_token" value="test&#34;&lt;">`,
		`<td class="col-check"><input type="checkbox" name="ids" value="row-1" data-check-item`,
		`name="ids" value="row-2" form="outside"`,
		`<span class="badge badge-info">&lt;编辑&gt;</span>`, `list-thumb--empty`,
		`data-selected-count data-selected-template="已选 {n} 项"`,
		`<a class="wb-menu-item" role="menuitem" data-slot="dropdown-item" href="/admin/edit?q=a&amp;lang=zh">&lt;编辑&gt;</a>`,
		`<div class="wb-menu-sep" role="separator"`,
		`<button type="button" class="wb-menu-item is-danger" role="menuitem" data-slot="dropdown-item">删除</button>`,
	})
	if strings.Count(got, `name="csrf_token"`) != 1 || strings.Contains(got, "javascript:") || strings.Contains(got, "<编辑>") || strings.Count(got, "<td") != 4 {
		t.Fatalf("原生宿主重复或转义错误：%s", got)
	}
}

func TestStatLinksRespectReadAccess(t *testing.T) {
	const caller = `{{import "shell.html"}}{{yield statCard(label="统计",value="123",href="/admin/orders")}}{{yield statFrame(label="趋势",iconName="truck",moreHref="/admin/orders?page=2",moreLabel="详情") content}}456{{end}}`
	for _, allow := range []bool{true, false} {
		out := renderShellWithAccess(t, "admin/partials/stat_shell.html", caller, func(path string, methods ...string) bool {
			return allow && strings.HasPrefix(path, "/admin/orders") && len(methods) == 1 && methods[0] == "GET"
		})
		if !strings.Contains(out, "123") || !strings.Contains(out, "456") || strings.Contains(out, `href="/admin/orders"`) != allow || strings.Contains(out, `href="/admin/orders?page=2"`) != allow {
			t.Fatalf("指标卡片应保留内容并按目标权限展示链接 %s", out)
		}
	}
}
