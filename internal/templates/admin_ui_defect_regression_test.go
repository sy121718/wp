package templates

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	inventorydto "go_wp/internal/module/inventory/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	viewpkg "go_wp/pkg/view"
	"go_wp/pkg/view/jet"

	"golang.org/x/net/html"
)

// 本文件的四组用例锁的是「页面已经渲染出来、但值/结构是错的」这一类缺陷：
// 位置填充写坏（%d 拿不到数字）、块参数写成位置参数（标题渲染成 false）、
// 抽屉字段缺失、控件要的三个节点不在同一个根里。

// defectPageData 组合请求事实与业务字段，与生产 prepareView 的形态一致：
// 业务结构体经 ViewMap 投影成 map，再叠请求级事实（取词 / CSRF / 权限）。
func defectPageData(v any) map[string]any {
	data := groupDData(nil)
	for k, val := range viewpkg.ViewMap(v) {
		data[k] = val
	}
	return data
}

func defectDOM(t *testing.T, template string, data map[string]any) *html.Node {
	t.Helper()
	out, err := render(t, groupDSet(t), template, data, groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染 %s 失败: %v", template, err)
	}
	root, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("解析 %s 输出失败: %v", template, err)
	}
	return root
}

func defectTexts(root *html.Node, class string) []string {
	var out []string
	for _, n := range peAll(root, func(n *html.Node) bool { return peClass(n, class) }) {
		out = append(out, strings.TrimSpace(peText(n)))
	}
	return out
}

// sprintf 把全部实参 stringify，所以 %d 永远拿不到数字，页面直接印 %!d(string=…)。
// 三处 Tab 计数与三单对照必须用 %s + 保留 len(...) 求值。
func TestInventoryTabCountsRenderNumbers(t *testing.T) {
	page := &inventorydto.InventoryAlertsPageResp{
		SelectedProject: "pr1",
		OutOfStock:      []*inventorydto.StockAlertRow{{}, {}},
		Low:             []*inventorydto.StockAlertRow{{}},
		Over:            []*inventorydto.StockAlertRow{},
	}
	out, err := render(t, groupDSet(t), "admin/inventory/inventory_alerts.html", defectPageData(page), groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染库存预警失败: %v", err)
	}
	for _, want := range []string{"缺货（2）", "低库存（1）", "积压（0）"} {
		if !strings.Contains(out, want) {
			t.Errorf("预警页签缺少 %q（%d 被 stringify 后只会印出 %%!d(string=…)，用户看到的是乱码）", want, len(want))
		}
	}
	// sprintf 的告警日志只在输出里残留 %! / %s 时触发，所以这两条断言等价于「没有告警」。
	if strings.Contains(out, "%!") || strings.Contains(out, "%s") {
		t.Errorf("预警页仍有未替换的位置占位符（模板写错或参数个数不对）")
	}
}

// listCardOpen 支持无标题纯净列表模式（title="" 不渲染 .card-title），且绝不渲染成 "false"。
func TestListCardTitlesRenderText(t *testing.T) {
	for _, tc := range []struct {
		name, template string
		page           any
	}{
		{"待出库", "admin/inventory/inventory_outbound.html", &inventorydto.OutboundOrderPageResp{SelectedProject: "pr1"}},
		{"退货入库", "admin/inventory/inventory_return_inbound.html", &inventorydto.OutboundOrderPageResp{SelectedProject: "pr1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := defectDOM(t, tc.template, defectPageData(tc.page))
			titles := defectTexts(root, "card-title")
			if len(titles) != 0 {
				t.Fatalf("%s：单列表页不应重复渲染 .card-title，实际 %v", tc.template, titles)
			}
		})
	}
}

// 三单对照（订购 / 到货 / 账单）同样是 %d 落进 sprintf。
func TestPurchaseDetailThreeWayCounts(t *testing.T) {
	page := &purchasedto.PurchaseDetailPageResp{
		SelectedProject: "pr1",
		HasOrder:        true,
		Match: &purchasedto.ThreeWayMatchView{
			OrderedQty: 7, ReceivedQty: 5, BilledQty: 3,
		},
	}
	out, err := render(t, groupDSet(t), "admin/purchase/purchase_detail.html", defectPageData(page), groupDRenderScope())
	if err != nil {
		t.Fatalf("渲染采购详情失败: %v", err)
	}
	for _, want := range []string{"订购数 7", "到货数 5", "账单数 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("三单对照缺少 %q（数量被 stringify 后 %%d 只印乱码）", want)
		}
	}
	if strings.Contains(out, "%!") {
		t.Errorf("采购详情仍有未替换的整数占位符（模板 sprintf 把实参 stringify 后就会这样）")
	}
}

// 货源新建抽屉：根必须是 data-drawer-fragment 表单，字段齐全，action 带上回跳查询；
// 列表页入口的 data-drawer-src 必须同时带 project 与 drawer=1，否则拿到的不是抽屉片段。
func TestSourceNewDrawerRendersCompleteForm(t *testing.T) {
	form := &purchasedto.SourceFormPageResp{
		SelectedProject: "pr1",
		TypeOptions:     []purchasedto.OptionResp{{Value: "internal"}, {Value: "external"}},
		RelatedOptions:  []purchasedto.OptionResp{{Value: ""}, {Value: "true"}, {Value: "false"}},
		ListQuery:       "project=pr1",
	}
	root := defectDOM(t, "admin/purchase/drawers/source_new.html", defectPageData(form))

	forms := peAll(root, func(n *html.Node) bool { return peEl(n, "form") && peHasAttr(n, "data-drawer-fragment") })
	if len(forms) != 1 {
		t.Fatalf("抽屉根表单数 = %d，期望 1（drawer.js 认不出根就整块拒绝）", len(forms))
	}
	formNode := forms[0]
	if action := peAttr(formNode, "action"); !strings.Contains(action, "/admin/inventory/sources/create?project=pr1") {
		t.Errorf("表单 action = %q，期望带上回跳查询 /admin/inventory/sources/create?project=pr1", action)
	}
	for _, id := range []string{"src-new-code", "src-new-name", "src-new-type"} {
		if len(peAll(formNode, func(n *html.Node) bool { return peAttr(n, "id") == id })) != 1 {
			t.Errorf("抽屉里缺少字段 #%s", id)
		}
	}

	// 入口：抽屉 URL 由 route() 生成，查询串必须真存在（空工程时 route 会吞掉查询，
	// 追加 &drawer=1 会把参数拼进路径，请求落到 404）。
	list := defectDOM(t, "admin/purchase/sources.html", defectPageData(&purchasedto.SourcesPageResp{SelectedProject: "pr1"}))
	var entry string
	for _, n := range peAll(list, func(n *html.Node) bool { return peHasAttr(n, "data-drawer-open") }) {
		if url := peAttr(n, "data-drawer-src"); strings.Contains(url, "sources/new") {
			entry = url
			break
		}
	}
	if entry == "" {
		t.Fatal("货源列表页没有新建抽屉入口")
	}
	if !strings.HasPrefix(entry, "/admin/inventory/sources/new?") ||
		!strings.Contains(entry, "project=pr1") || !strings.Contains(entry, "drawer=1") {
		t.Errorf("新建入口 data-drawer-src = %q，期望 /admin/inventory/sources/new? 之后同时带 project=pr1 与 drawer=1", entry)
	}

	// 零工程态：route 会省掉空值参数，查询串里只剩 drawer=1。旧的手拼写法
	// （safeURL(route(...)) 后面接 &drawer=1）在这里得到 /admin/inventory/sources/new&drawer=1
	// —— & 粘在路径上，请求落到 404。
	empty := defectDOM(t, "admin/purchase/sources.html", defectPageData(&purchasedto.SourcesPageResp{}))
	var zero string
	for _, n := range peAll(empty, func(n *html.Node) bool { return peHasAttr(n, "data-drawer-open") }) {
		if url := peAttr(n, "data-drawer-src"); strings.Contains(url, "sources/new") {
			zero = url
			break
		}
	}
	if zero != "/admin/inventory/sources/new?drawer=1" {
		t.Errorf("零工程态新建入口 data-drawer-src = %q，期望 /admin/inventory/sources/new?drawer=1", zero)
	}
}

// 查询串只能由 route 的成对参数生成。模板表达式后手拼 "&k=v"（{{ ... }}&k=v）
// 在 route 省掉空值参数时会把 & 粘到路径上（/new&drawer=1 → 404），是系统性写法缺陷。
// 属性值里已经有 "?" 的追加（?project={{x}}&amp;id={{y}}）合法，不在此列。
func TestTemplatesDoNotConcatRawQuery(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for at := 0; ; {
				idx := strings.Index(line[at:], "}}&")
				if idx < 0 {
					break
				}
				pos := at + idx
				at = pos + 1
				// 属性值起点：该 & 之前最近的一个引号；中间已出现 "?" 说明查询串早已开始。
				start := strings.LastIndexAny(line[:pos], `"'`)
				if start >= 0 && strings.Contains(line[start:pos], "?") {
					continue
				}
				// 非 &amp; 的 HTML 命名实体（如 }}&nbsp;）是正文分隔符，不是查询串拼接。
				if isNonAmpHTMLEntity(line[pos+2:]) {
					continue
				}
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处模板表达式后手拼查询串（route 已返回 safeURL(href)，查询串要作为 route 参数传）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

func isNonAmpHTMLEntity(s string) bool {
	if !strings.HasPrefix(s, "&") {
		return false
	}
	semi := strings.IndexByte(s[1:], ';')
	if semi <= 0 || semi > 12 {
		return false
	}
	name := s[1 : 1+semi]
	if name == "amp" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '#') {
			return false
		}
	}
	return true
}

// route() 出口已经是 safeURL(href)（pkg/view/jet/route_port.go:66），外面再包一层
// 是重复包裹：语义上无害但会让人误以为 route 可能返回未转义地址，进而手拼查询串。
func TestTemplatesDoNotDoubleWrapRouteWithSafeURL(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "safeURL(route(") {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处对 route() 重复包裹 safeURL（route 已返回 safeURL(href)，直接取用即可）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

// 模板侧的 sprintf 把每个实参都 stringify 后再交给 fmt，所以 %d / %f 永远拿不到数字，
// 页面上会直接印出 %!d(string=3)。数字格式统一由 fixed() 或 %s 承担。
func TestTemplatesDoNotUseNumericVerbsInSprintf(t *testing.T) {
	verb := regexp.MustCompile(`sprintf\([^)]*%[-+ 0-9.#]*[dfxeEgG]`)
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if verb.MatchString(line) {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if len(bad) > 0 {
		t.Errorf("发现 %d 处 sprintf 使用数字占位符（实参已被 stringify，数字占位拿不到数字；请改用字符串占位或 fixed()）：\n%s",
			len(bad), strings.Join(bad, "\n"))
	}
}

// 按生产模板源展开 Jet 指令，检查所有分支以及显式和自动引入的公共模板。
func TestDrawerFragmentsCarryNoForbiddenTags(t *testing.T) {
	var files []string
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "drawers" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历抽屉目录失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何抽屉模板，遍历口径已失效")
	}

	source, err := newUICompositeFS(appTemplatesFS)
	if err != nil {
		t.Fatal(err)
	}
	if bad := drawerViolations(source, files); len(bad) > 0 {
		t.Errorf("抽屉片段（含引用闭包）发现 %d 处问题：\n%s", len(bad), strings.Join(bad, "\n"))
	}
}

func drawerViolations(source fs.FS, files []string) []string {
	// 与 request.ts 的 drawerFragmentOf 保持一致，静态检查禁用标签和属性。
	forbidden := regexp.MustCompile(`(?i)<\s*(script|style|link|meta|base|iframe|object|embed|svg|math|template|noscript|hx-[a-z-]+)\b`)
	inlineHandler := regexp.MustCompile(`(?i)(?:^|\s)on[a-z]+\s*=`)
	specialAttr := regexp.MustCompile(`(?i)(?:^|\s)(srcdoc|formaction|data-write-oob|data-write-auto|is)(?:\s|=|/?>|$)`)
	includeRe := regexp.MustCompile(`\{\{-?\s*(?:include|includeIf|includeFirst|import)\s+"([^"]+)"`)
	commentRe := regexp.MustCompile(`\{\*[\s\S]*?\*\}`)

	var bad []string
	seen := map[string]bool{}
	var walk func(path string)
	walk = func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		raw, err := fs.ReadFile(source, path)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: 读取失败：%v", path, err))
			return
		}
		// 保留运行时 <template> 的禁令。只有实际展开后消失的标签才不参与检查。
		text, err := jet.ExpandAdminSugar(path, string(raw))
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: Jet 展开失败：%v", path, err))
			return
		}
		text = commentRe.ReplaceAllStringFunc(text, func(comment string) string {
			return strings.Repeat("\n", strings.Count(comment, "\n"))
		})
		for i, line := range strings.Split(text, "\n") {
			if m := forbidden.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 禁止标签 %s（抽屉片段里有它，整份片段会被判无效）", path, i+1, m))
			}
			if m := inlineHandler.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 内联事件属性 %s（抽屉片段禁止 on* 属性）", path, i+1, strings.TrimSpace(m)))
			}
			if m := specialAttr.FindString(line); m != "" {
				bad = append(bad, fmt.Sprintf("%s:%d: 受限属性 %s（抽屉片段禁止该属性）", path, i+1, strings.TrimSpace(m)))
			}
		}
		for _, m := range includeRe.FindAllStringSubmatch(text, -1) {
			target := m[1]
			if !filepath.IsAbs(target) {
				target = filepath.Join("/", filepath.Dir(path), target)
			}
			walk(strings.TrimPrefix(filepath.Clean(target), "/"))
		}
	}
	for _, f := range files {
		walk(f)
	}
	return bad
}

// 表格与悬浮预览使用各自的隐式依赖。只有实际导入缩略图才会引入运行时模板。
func TestDrawerTableDependencies(t *testing.T) {
	const root = "admin/example/drawers/table.html"
	const src = `<table x-table><template x-slot="head"><th>商品</th></template>
	<tr><td>名称</td></tr></table>`
	violations := func(body string) []string {
		t.Helper()
		source, err := newUICompositeFS(fstest.MapFS{root: {Data: []byte(body)}})
		if err != nil {
			t.Fatal(err)
		}
		return drawerViolations(source, []string{root})
	}
	if bad := violations(src); len(bad) != 0 {
		t.Fatalf("普通表格不能引入缩略图预览：%v", bad)
	}
	withThumb := strings.Replace(src, "名称", `<span x-thumb :src=".Image"></span>`, 1)
	if bad := violations(withThumb); len(bad) != 1 || !strings.Contains(bad[0], "禁止标签 <template") {
		t.Fatalf("漏检缩略图依赖中的运行时模板：%v", bad)
	}
}

func TestDrawerFragmentsAfterJetExpansion(t *testing.T) {
	const root = "admin/example/drawers/new.html"
	const part = "admin/example/components/part.html"
	source := fstest.MapFS{
		root: {Data: []byte(`{{import "../components/part.html"}}`)},
		part: {Data: []byte(`<template x-switch=".Kind"><template x-case="a">安全</template></template>`)},
	}
	if bad := drawerViolations(source, []string{root}); len(bad) != 0 {
		t.Fatalf("编译时分支被误判：%v", bad)
	}
	for _, forbidden := range []string{
		`<template>原生模板</template>`, `<script></script>`, `<button onclick="run()"></button>`,
		`<button :formaction=".Action"></button>`, `<div data-write-auto></div>`,
	} {
		source[part].Data = []byte(`<template x-switch=".Kind"><template x-case="a">` + forbidden + `</template></template>`)
		bad := drawerViolations(source, []string{root})
		if len(bad) != 1 || !strings.HasPrefix(bad[0], part+":1:") {
			t.Errorf("未准确定位分支内的 %s：%v", forbidden, bad)
		}
	}
}

// 条件构建器按 root.querySelector 取 tree / json / submit 三个节点，缺一个就整块
// 静默跳过（点击没反应、条件树永远为空）。提交载体必须落在构建器根内。
func TestSegmentBuilderSubmitInsideRoot(t *testing.T) {
	root := defectDOM(t, "admin/mail/drawers/mail_segment_form.html", groupDData(map[string]any{
		"Segment":       nil,
		"ConditionText": "",
		"Buttons":       map[string]any{"mail.segment_save": true},
	}))
	builders := peAll(root, func(n *html.Node) bool { return peHasAttr(n, "data-seg-builder") })
	if len(builders) != 1 {
		t.Fatalf("构建器根数 = %d，期望 1", len(builders))
	}
	builder := builders[0]
	for _, selector := range []string{"data-seg-tree", "data-seg-json", "data-seg-submit"} {
		if len(peAll(builder, func(n *html.Node) bool { return peHasAttr(n, selector) })) != 1 {
			t.Errorf("构建器根内缺少 [%s]：segment_builder.ts 拿不到它就会整块 return，按钮点了没有任何反应", selector)
		}
	}
}

// 抽屉片段必须声明 data-drawer-fragment（直接写或在 drawer_shell 的 drawerOpen 内），
// 否则 request.ts 的 drawerFragmentOf 会把 200 HTML 静默拒收并让抽屉一直空白。
func TestDrawerFragmentsHaveRootMarker(t *testing.T) {
	var files []string
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		if filepath.Base(filepath.Dir(path)) == "drawers" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历抽屉目录失败: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何抽屉模板")
	}
	var bad []string
	for _, f := range files {
		raw, rerr := os.ReadFile(f)
		if rerr != nil {
			t.Fatalf("读取 %s 失败: %v", f, rerr)
		}
		txt := string(raw)
		if !strings.Contains(txt, "data-drawer-fragment") && !strings.Contains(txt, "drawerOpen(") && !strings.Contains(txt, "<form x-drawer") {
			bad = append(bad, f)
		}
	}
	if len(bad) > 0 {
		t.Errorf("以下抽屉模板缺少 data-drawer-fragment（或 drawerOpen），点击后抽屉将为空白：\n%s", strings.Join(bad, "\n"))
	}
}

func TestPurchaseActionsRespectEligibilityAndRoute(t *testing.T) {
	data := defectPageData(&purchasedto.PurchaseDetailPageResp{SelectedProject: "pr1", HasOrder: true, CanPlace: true, CanCancel: true, Order: purchasedto.PurchaseOrderViewResp{ID: "po1"}})
	data["ListQuery"] = "project=pr1&tab=orders"
	data["resource"] = func(u, m string) *viewpkg.Resource {
		if m != "POST" || strings.Contains(u, "/cancel?") {
			return nil
		}
		return &viewpkg.Resource{URL: u, Title: "采购操作"}
	}
	out, err := render(t, groupDSet(t), "admin/purchase/purchase_detail.html", data, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`action="/admin/inventory/purchases/place?project=pr1&amp;tab=orders"`, `name="id" value="po1"`, `name="projectId" value="pr1"`, `data-confirm="下单？`} {
		if !strings.Contains(out, want) {
			t.Errorf("采购单操作缺少 %q", want)
		}
	}
	for _, deny := range []string{"cancel", "resume", "finish", "exception", "receipt"} {
		if strings.Contains(out, "/admin/inventory/purchases/"+deny+"?") {
			t.Errorf("输出了无权限或不具备资格的操作 %s", deny)
		}
	}
}

func TestPurchaseReturnDrawerTable(t *testing.T) {
	page := &purchasedto.PurchaseReturnPageResp{OrderID: "po1", SelectedProject: "pr1", WarehouseID: "wh1"}
	check := func(allowed bool, want ...string) {
		t.Helper()
		data := defectPageData(page)
		data["canAccess"] = func(path string, methods ...string) bool {
			return allowed && path == "/admin/inventory/purchases/return" && len(methods) == 1 && methods[0] == "POST"
		}
		out, err := render(t, groupDSet(t), "admin/purchase/drawers/purchase_return_form.html", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "<template") || strings.Contains(out, `type="submit"`) != allowed ||
			strings.Count(out, "<th>") != 5 || strings.Count(out, "data-drawer-fragment") != 1 {
			t.Fatalf("采购退货抽屉结构或权限错误：%s", out)
		}
		for _, value := range want {
			if !strings.Contains(out, value) {
				t.Errorf("退货抽屉缺少 %s", value)
			}
		}
	}
	check(false, `colspan="5"`, "本单还没有已收的 SKU")
	page.Rows = []purchasedto.PurchaseReturnRow{{SKUCode: "A", ReturnableQty: 3}}
	check(true, `name="warehouseId" value="wh1"`, `name="skuCode" value="A"`, `name="quantity"`, `max="3"`)
}
