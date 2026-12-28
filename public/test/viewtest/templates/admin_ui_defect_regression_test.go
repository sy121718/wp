package templates

import (
	funnelservice "go_wp/internal/module/funnel/service"
	inventorydto "go_wp/internal/module/inventory/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	viewpkg "go_wp/pkg/view"
	"golang.org/x/net/html"
	"strings"
	"testing"
)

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
	list := defectDOM(t, "admin/purchase/sources.html", defectPageData(&purchasedto.SourcesPageResp{
		SelectedProject: "pr1",
		FilterStatusAll: "all",
		StatusOptions:   []purchasedto.OptionResp{{Value: "active"}, {Value: "disabled"}},
	}))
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

func TestPurchaseActionsRespectEligibilityAndRoute(t *testing.T) {
	data := defectPageData(&purchasedto.PurchaseDetailPageResp{SelectedProject: "pr1", HasOrder: true, CanChangeStatus: true, CanPlace: true, CanCancel: true, Order: purchasedto.PurchaseOrderViewResp{ID: "po1"}})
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

func TestFunnelStatisticsRenderPercentagePoints(t *testing.T) {
	stats := funnelservice.ConversionStatistics{MainPaidPercent: 12.34, PostPaidPercent: 5}
	stats.Currency = "USD"
	stats.MainPaid, stats.Orders, stats.PostOrders, stats.PostPaid = 1234, 10000, 20, 1
	root := defectDOM(t, "admin/funnel/index.html", defectPageData(funnelservice.View{
		Statistics: []funnelservice.ConversionStatistics{stats},
	}))
	text := peText(root)
	for _, want := range []string{"1234 / 10000 · 12.34%", "20 / 1 · 5.00%"} {
		if !strings.Contains(text, want) {
			t.Errorf("漏斗成交率应保留两位小数，缺少 %q", want)
		}
	}
}
