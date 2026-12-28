package templates

import (
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	"golang.org/x/net/html"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestDashboardRendersOverviewBlocks(t *testing.T) {

	// 粒度标题的文案归词库（578_dashboard_trend_granularity_i18n.sql 已 seed），
	// 模板不再带中文兜底 —— 这里按生产 seed 注入，别为了迁就测试把兜底写回模板。
	i18n.InjectForTest(map[string]map[string]string{
		"dashTrendTtlDay": {"zh-CN": "趋势（按天）"},
		"dashTrendTtlHr":  {"zh-CN": "趋势（按小时）"},
		"dashTitleWeek":   {"zh-CN": "趋势（按周）"},
		"dashTitleMonth":  {"zh-CN": "趋势（按月）"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	data := adminShellData()
	data["canAccess"] = func(path string, method ...string) bool {
		base, _, _ := strings.Cut(path, "?")
		return len(method) == 1 && method[0] == "GET" && (base == "/admin/orders" || base == "/admin/customers/overview" || base == "/admin/traffic")
	}
	data["ProjectCount"] = 1
	data["PageTotal"] = 42
	data["PagePublished"] = 40
	data["PageDraft"] = 2
	data["PageStale"] = 1
	data["RecentPages"] = []map[string]any{}
	data["Overview"] = workbenchdto.OverviewSnapshot{
		OrdersReady: true, CustomersReady: true, AnalyticsReady: true,
		CurrencySymbol: "¥",
		Range: workbenchdto.OverviewRange{
			Key: "week", From: "2026-09-29", To: "2026-10-05", Days: 7,
			Granularity: "day",
		},
		KPI: workbenchdto.OverviewKPI{
			RangeOrders: 12, RangeSalesCents: 123450, AOVCents: 10288,
			SalesChg:   workbenchdto.OverviewChange{HasPrev: true, Pct: 12.5},
			RangeItems: 23, PageViews: 456, UniqueVisitors: 120,
			ArticleViews: 88, ConversionRatePct: 10.0,
			ViewsChg:           workbenchdto.OverviewChange{HasPrev: true, Pct: -5.2},
			OrderingCustomers:  10,
			NewCustomers:       7,
			ReturningCustomers: 3,
			RepurchaseRatePct:  30.0,
			CustomersChg:       workbenchdto.OverviewChange{HasPrev: true, Pct: 25.0},
			ShipPendingCount:   3,
			PendingCount:       2,
			PaidOrders:         12,
			TotalOrders:        99,
		},
		Trend: []workbenchdto.OverviewTrendPoint{
			{Day: "2026-09-29", Orders: 1, NetSales: 10000, Views: 40, PrevOrders: 2, PrevNetSales: 8000, PrevViews: 30},
			{Day: "2026-10-05", Orders: 12, NetSales: 123450, Views: 60, PrevOrders: 8, PrevNetSales: 90000, PrevViews: 50},
		},
		CustomerTrend: []int64{4, 9},
		Top: []workbenchdto.OverviewTopProduct{
			{Rank: 1, ProductName: "TEO 香水 50ml", SKU: "TEO-50-01", Quantity: 5, Amount: 40000},
		},
		TopPages: []workbenchdto.OverviewTopPage{
			{Rank: 1, Path: "/blog/teo-50", Kind: "article", Views: 40},
			{Rank: 2, Path: "/about", Views: 7},
		},
	}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}

	doc, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	wantGranularity := map[string]string{"hour": "小时", "day": "天", "week": "周", "month": "月"}
	for _, link := range peAll(doc, func(n *html.Node) bool {
		return peEl(n, "a") && peClass(n, "gran-btn") && peClass(n.Parent, "gran-bar")
	}) {
		u, err := url.Parse(peAttr(link, "href"))
		if err != nil {
			t.Fatal(err)
		}
		key := u.Query().Get("granularity")
		label, ok := wantGranularity[key]
		if !ok || u.Path != "/admin" || u.Query().Get("range") != "week" || strings.TrimSpace(peText(link)) != label ||
			peClass(link, "is-active") != (key == "day") || (peAttr(link, "aria-current") == "true") != (key == "day") {
			t.Fatalf("趋势粒度链接或选中状态错误：%q %v", peText(link), link.Attr)
		}
		delete(wantGranularity, key)
	}
	if len(wantGranularity) != 0 {
		t.Fatalf("趋势粒度缺少 %v", wantGranularity)
	}

	for _, want := range []string{

		"订单数", "销售额", "¥1234.50", "¥102.88", "售出件数",
		"履约待办", "待发货", "待付款", "已付款", "历史总单", "99",
		"下单客户", "新客户", "7", "回头客", "30.0%",
		"流量与内容", "页面浏览", "456", "独立访客", "120", "文章浏览", "88", "10.0%",
		"stat-delta", "12.5%", "5.2%", "25.0%", "查看全部 →",
		"stat-inline-row",
		"stat-icon", "data-wb-sparkline",
		`data-points="10000,123450"`, `data-points="1,12"`, `data-points="4,9"`, `data-points="40,60"`,

		"data-home-tabs", "经营概览",
		"趋势（按天）", "排行榜（当前区间）", "热销商品", "热门页面", "TEO 香水 50ml", "TEO-50-01", "09-29",

		"date-filter", "data-wb-daterange", "name=\"range\"",

		`class="form-input date-filter-date"`,

		`name="from"`, `value="2026-09-29"`, `name="to"`, `value="2026-10-05"`,
		`action="/admin"`,

		`/admin/orders?from=2026-09-29`, `/admin/orders?status=paid`,
		`/admin/customers/overview?`, `/admin/traffic`,

		`data-tabs`, `role="tablist"`, "dash-panel-sales-tab", "dash-panel-views-tab",
		`id="dash-panel-sales"`, `id="dash-panel-views"`,
		"销售额与订单", "页面浏览", "排行维度", "热销商品", "热门页面",

		`data-compare-chart`, `data-compare-prev="1"`, `data-currency="¥"`,
		`data-compare-chart-items`, `data-sales="123450"`, `data-prev-sales="90000"`, `data-units="40"`,
		"虚线为上一等长周期同位置的值。",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("渲染结果应含 %q", want)
		}
	}

	if strings.Contains(out, "compare-chart-swatch--dash") {
		t.Error("当前周期折线图图例不应再带虚线类 compare-chart-swatch--dash")
	}

	if strings.Contains(out, "（区间已按上限截取）") {
		t.Error("未发生收敛时不该显示截取提示")
	}

	for _, gone := range []string{"站点工程", "页面总数", "最近更新的页面"} {
		if strings.Contains(out, gone) {
			t.Errorf("已下线的区块 %q 又出现在概览页上", gone)
		}
	}

	if !strings.Contains(out, `id="dash-panel-views" role="tabpanel" aria-labelledby="dash-panel-views-tab" hidden`) {
		t.Error("浏览量面板初始应带 hidden（选中态由 data-tabs 的那套 aria 属性表达）")
	}
	if strings.Contains(out, `id="dash-panel-sales" role="tabpanel" aria-labelledby="dash-panel-sales-tab" hidden`) {
		t.Error("销售额面板是默认选中的那个，不该带 hidden")
	}

	if !strings.Contains(out, `id="dash-panel-toppage" role="tabpanel" aria-labelledby="dash-panel-toppage-tab" hidden`) {
		t.Error("页面榜面板初始应带 hidden")
	}
	if strings.Contains(out, `id="dash-panel-topprod" role="tabpanel" aria-labelledby="dash-panel-topprod-tab" hidden`) {
		t.Error("热销商品面板是默认选中的那个，不该带 hidden")
	}

	if !strings.Contains(out, "/blog/teo-50") || !strings.Contains(out, "/about") {
		t.Error("页面排行应渲染路径")
	}
	if !strings.Contains(out, `class="badge badge-mute"`) {
		t.Error("页面类型 非空的行应渲染类型标签（空 Key 的行不渲染，见下一条）")
	}
	if strings.Contains(out, `class="badge badge-mute">`+"/about") {
		t.Error("页面类型 为空的行不该渲染类型标签")
	}
	if strings.Contains(out, "系统内部错误") {
		t.Error("端口已就绪时不该显示「系统内部错误」提示")
	}
}

func TestDashboardOverviewDegradesWhenOrderFails(t *testing.T) {
	data := adminShellData()
	data["ProjectCount"] = 1
	data["PageTotal"] = 0
	data["PagePublished"] = 0
	data["PageDraft"] = 0
	data["PageStale"] = 0
	data["RecentPages"] = []map[string]any{}
	data["Overview"] = workbenchdto.OverviewSnapshot{FailedBlocks: []string{"order"}}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
	if !strings.Contains(out, "系统内部错误") {
		t.Error("端口失败时应显示「系统内部错误」提示")
	}

	for _, bad := range []string{"今日订单", "今日销售额", "文章浏览", "待发货"} {
		if strings.Contains(out, bad) {
			t.Errorf("端口失败时不该渲染 KPI 卡 %q（一片 0 会被当成真实统计）", bad)
		}
	}
}

func TestDashboardSessionRailStartsCollapsed(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		data := adminShellData()
		data["CanUseAI"] = enabled
		data["canAccess"] = func(string, ...string) bool { return true }
		data["ActiveHomeTab"] = "ai"
		data["Overview"] = workbenchdto.OverviewSnapshot{}
		out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"/static/css/ai-workbench.css", "data-wb-bootstrap-url", `data-wb-rail-toggle aria-expanded="false"`, `id="ai-wb-rail-panel" hidden`} {
			if strings.Contains(out, marker) != enabled {
				t.Errorf("CanUseAI=%v，工作台初始状态异常 %q", enabled, marker)
			}
		}
	}
}

func TestDashboardChatWithoutHistory(t *testing.T) {
	data := adminShellData()
	data["CanUseAI"] = true
	data["ActiveHomeTab"] = "ai"
	data["InitialTaskID"] = "unavailable-task"
	data["canAccess"] = func(path string, _ ...string) bool { return path == "/api/ai/chat" }
	data["Overview"] = workbenchdto.OverviewSnapshot{}
	out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"data-wb-no-history", "data-wb-bootstrap-url", "data-wb-task-create", "data-wb-prompt"} {
		if !strings.Contains(out, marker) {
			t.Errorf("仅聊天权限缺少 %q", marker)
		}
	}
	for _, marker := range []string{"unavailable-task", "data-wb-rail-toggle", "data-wb-export-json", "data-wb-refresh-task", "ai-wb-rail-panel"} {
		if strings.Contains(out, marker) {
			t.Errorf("仅聊天权限不应展示 %q", marker)
		}
	}
}

func TestDashboardWorkflowAndKnowledgeAccess(t *testing.T) {
	const save = "/admin/knowledge/documents/save"
	for _, read := range []bool{false, true} {
		for _, write := range []bool{false, true} {
			data := adminShellData()
			data["ActiveHomeTab"] = "ai"
			data["CanUseAI"] = true
			data["Overview"] = workbenchdto.OverviewSnapshot{}
			data["canAccess"] = func(path string, method ...string) bool {
				switch path {
				case "/admin/knowledge":
					return read && len(method) == 1 && method[0] == "GET"
				case save:
					return write && len(method) == 1 && method[0] == "POST"
				}
				return true
			}
			data["resource"] = func(path, method string) *pageview.Resource {
				if write && path == save && method == "POST" {
					return &pageview.Resource{URL: path, Title: "导入文档"}
				}
				if strings.HasPrefix(path, "/admin/ai/workbench") {
					return &pageview.Resource{URL: path, Title: "工作台"}
				}
				return nil
			}
			out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
			if err != nil {
				t.Fatal(err)
			}
			for _, marker := range []string{`data-wb-workflow="operations"`, `data-wb-workflow="seo"`, `data-wb-workflow="reference"`, "data-wb-progress", "data-wb-reader", "data-wb-cache-detail", "data-wb-first-model", "data-wb-capabilities", "/admin/ai/workbench/manage?panel=memory", "/admin/ai/workbench/manage?panel=daily"} {
				if !strings.Contains(out, marker) {
					t.Errorf("缺少工作台入口 %q", marker)
				}
			}
			for _, marker := range []string{"data-wb-save-template", "data-wb-save-open", `action="/admin/knowledge/documents/save"`, `id="wb-doc-title"`, `id="wb-doc-content"`} {
				if strings.Contains(out, marker) != (read && write) {
					t.Errorf("知识库读=%v 写=%v，报告保存入口异常 %q", read, write, marker)
				}
			}
		}
	}
}

func TestDashboardReplicaPermissions(t *testing.T) {
	for _, denied := range []string{"", "/api/ai/chat", "/api/page/create"} {
		data := adminShellData()
		data["ActiveHomeTab"] = "ai"
		data["CanUseAI"] = true
		data["Overview"] = workbenchdto.OverviewSnapshot{}
		data["canAccess"] = func(path string, method ...string) bool { return path != denied }
		const experts = "/admin/ai/workbench/manage/experts"
		// 角色抽屉的 GET 路由使用 AI 聊天的 POST 授权。
		data["resource"] = func(path, method string) *pageview.Resource {
			if path == experts && method == "GET" && denied != "/api/ai/chat" {
				return &pageview.Resource{URL: path, Title: "角色管理"}
			}
			return nil
		}
		out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{`data-wb-manage="experts"`, `data-drawer-src="` + experts + `"`} {
			if strings.Contains(out, marker) != (denied != "/api/ai/chat") {
				t.Errorf("拒绝 %q 角色管理入口不符 %s", denied, marker)
			}
		}
		if strings.Contains(out, "data-wb-browser-diagnose") != (denied != "/api/ai/chat") {
			t.Errorf("拒绝 %q 浏览器诊断权限不符", denied)
		}
		if strings.Contains(out, "data-wb-guide-open") != (denied != "/api/ai/chat") || strings.Contains(out, "data-wb-guide-model") != (denied != "/api/ai/chat") {
			t.Errorf("拒绝 %q 工作台引导权限不符", denied)
		}
		if file := os.Getenv("GOWP_AI_BROWSER_FIXTURE"); file != "" && denied == "" {
			matchStart := strings.Index(out, `<template data-wb-match>`)
			matchEnd := strings.Index(out, `<template data-wb-step>`)
			if matchStart < 0 || matchEnd <= matchStart {
				t.Fatal("未找到角色匹配结果")
			}
			if err := os.WriteFile(file+".roleMatch", []byte(out[matchStart:matchEnd]), 0600); err != nil {
				t.Fatal(err)
			}
			startRoles := strings.Index(out, `<div class="ai-wb-compose-head"`)
			endRoles := strings.Index(out, `<div class="ai-wb-skill-edit"`)
			if startRoles < 0 || endRoles <= startRoles {
				t.Fatal("未找到工作台角色和报告选择器")
			}
			if err := os.WriteFile(file+".roles", []byte(out[startRoles:endRoles]), 0600); err != nil {
				t.Fatal(err)
			}
			startGuide := strings.Index(out, `<dialog class="ai-wb-reader ai-wb-guide"`)
			if startGuide < 0 {
				t.Fatal("未找到工作台引导弹窗")
			}
			guide, _, ok := strings.Cut(out[startGuide:], "</dialog>")
			if !ok {
				t.Fatal("工作台引导弹窗未闭合")
			}
			if err := os.WriteFile(file+".guide", []byte(guide+"</dialog>"), 0600); err != nil {
				t.Fatal(err)
			}
			start := strings.Index(out, "<details data-wb-browser")
			if start < 0 {
				t.Fatal("未找到本机浏览器")
			}
			panel, _, ok := strings.Cut(out[start:], "</details>")
			if !ok {
				t.Fatal("浏览器面板未闭合")
			}
			_, card, ok := strings.Cut(out, "<template data-wb-draft>")
			if !ok {
				t.Fatal("草稿确认模板未渲染")
			}
			card, _, ok = strings.Cut(card, "</template>")
			if !ok {
				t.Fatal("草稿确认模板未闭合")
			}
			_, seo, ok := strings.Cut(out, "<template data-wb-seo-template>")
			if !ok {
				t.Fatal("商品 SEO 建议模板未渲染")
			}
			seo, _, ok = strings.Cut(seo, "</template>")
			if !ok {
				t.Fatal("商品 SEO 建议模板未闭合")
			}
			if err := os.WriteFile(file+".seo", []byte("<template data-wb-seo-template>"+seo+"</template>"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file+".draft", []byte("<template data-wb-draft>"+card+"</template>"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(panel+"</details>"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, marker := range []string{"data-wb-snapshot-apply", "data-wb-snapshot-remove", "data-wb-replica-open", "data-wb-replica-result", `action="/admin/ai/workbench/replica"`} {
			if strings.Contains(out, marker) != (denied == "") {
				t.Errorf("拒绝 %q 入口不符 %s", denied, marker)
			}
		}
	}
}

func TestDashboardOperationOpener(t *testing.T) {
	for _, permitted := range []bool{false, true} {
		data := adminShellData()
		data["ActiveHomeTab"] = "ai"
		data["CanUseAI"] = true
		data["ActiveProjectID"] = "p"
		data["ActiveSiteID"] = "s"
		data["Overview"] = workbenchdto.OverviewSnapshot{}
		data["canAccess"] = func(path string, method ...string) bool { return path != "/api/ai/chat" || permitted }
		data["resource"] = func(path, method string) *pageview.Resource {
			if strings.HasPrefix(path, "/admin/ai/workbench") {
				return &pageview.Resource{URL: path, Title: "工作台"}
			}
			return nil
		}
		out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{`data-wb-manage="operations"`, `data-op-inbox`, `id="wb-operation-count"`, `data-drawer-src="/admin/ai/workbench/manage/operations?projectId=p&amp;siteId=s"`} {
			if strings.Contains(out, marker) != permitted {
				t.Errorf("授权 %v, 经营入口 %s", permitted, marker)
			}
		}
	}
}

func TestDashboardExpertResearchAccess(t *testing.T) {
	for _, permitted := range []bool{false, true} {
		data := adminShellData()
		data["ActiveHomeTab"] = "ai"
		data["CanUseAI"] = true
		data["ActiveProjectID"] = "p"
		data["Overview"] = workbenchdto.OverviewSnapshot{}
		data["canAccess"] = func(path string, method ...string) bool {
			return path == "/api/ai/chat" || permitted && path == "/admin/traffic/keywords"
		}
		out, err := render(t, newAdminTestSet(), "admin/dashboard", data)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"data-wb-specialist", "data-seo_research=", "data-handoff=", "data-inventory="} {
			if !strings.Contains(out, marker) {
				t.Errorf("工作台缺失 %s", marker)
			}
		}
		if strings.Contains(out, "data-wb-research-id") != permitted || strings.Contains(out, "data-wb-seo-template") != permitted {
			t.Errorf("报告选择器授权不符，期望授权 %v", permitted)
		}
	}
}
