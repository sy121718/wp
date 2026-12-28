package templates

import (
	"go_wp/pkg/view"
	"strings"
	"testing"
)

func followupCanAccess(allow map[string]bool) func(string, ...string) bool {
	return func(path string, method ...string) bool {
		m := "GET"
		if len(method) > 0 && method[0] != "" {
			m = method[0]
		}
		return allow[m+" "+path]
	}
}

func aiReviewProbeData(allow map[string]bool, approvals, verdicts, tasks []map[string]any) map[string]any {
	return groupDData(map[string]any{
		"Selected":  "pr1",
		"Projects":  []map[string]any{{"ID": "pr1", "Name": "站点一"}, {"ID": "pr2", "Name": "站点二"}},
		"Approvals": approvals, "Verdicts": verdicts, "Tasks": tasks,
		"canAccess": followupCanAccess(allow),
	})
}

func TestAiReviewRendersVerdictSwitchAndActionsByPermission(t *testing.T) {
	approvals := []map[string]any{{
		"ID": "ap1", "Operation": "product.update", "Target": "spu-1",
		"ExpiresAt": "2026-01-01 10:00", "CanDecide": true,
	}}
	verdicts := []map[string]any{
		{"JobID": "job-1", "Decision": "pass", "Writer": "w", "Reviewer": "r", "Note": "", "CreatedAt": "2026-01-01 10:00"},
		{"JobID": "job-2", "Decision": "revise", "Writer": "w", "Reviewer": "r", "Note": "补充证据", "CreatedAt": "2026-01-01 10:01"},
		{"JobID": "job-3", "Decision": "rejected", "Writer": "w", "Reviewer": "r", "Note": "不合格", "CreatedAt": "2026-01-01 10:02"},
	}
	tasks := []map[string]any{{"ID": "tk1", "Title": "审核任务", "Query": "q", "URL": "https://example.com", "Evidence": "ev", "CreatedAt": "2026-01-01 10:03"}}

	allowAll := map[string]bool{
		"POST /admin/ai/review/approval": true,
		"POST /admin/ai/review/verdict":  true,
	}
	out := renderAdminPage(t, "ai/review.html", aiReviewProbeData(allowAll, approvals, verdicts, tasks))
	for _, want := range []string{
		`<label class="sr-only" for="review-project">工程</label>`,
		`class="col-actions">处理<`,
		`action="/admin/ai/review/approval"`,
		`action="/admin/ai/review/verdict"`,
		`通过`, `返工`, `拒绝`,
		`审核任务`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("审核页（有权限）缺少 %q", want)
		}
	}
	if strings.Contains(out, "{{") {
		t.Error("审核页输出残留模板语法")
	}

	// 无写权限：操作列不输出（也不出现操作表单），结论徽标仍按分支渲染。
	out = renderAdminPage(t, "ai/review.html", aiReviewProbeData(map[string]bool{}, approvals, verdicts, tasks))
	for _, unwanted := range []string{`class="col-actions"`, `/admin/ai/review/approval`, `/admin/ai/review/verdict`} {
		if strings.Contains(out, unwanted) {
			t.Errorf("审核页（无写权限）不应出现 %q", unwanted)
		}
	}
	if !strings.Contains(out, "返工") || !strings.Contains(out, "拒绝") {
		t.Error("审核页无写权限时结论徽标分支丢失")
	}

	// 空态：有权限时审批表跨 3 业务列 + 操作列 = 4；无权限时为 3。
	empty := renderAdminPage(t, "ai/review.html", aiReviewProbeData(allowAll, nil, nil, nil))
	if !strings.Contains(empty, `colspan="4"`) {
		t.Error("审核页空态（有权限）应跨 4 列（3 业务列 + 操作列）")
	}
	emptyNoPerm := renderAdminPage(t, "ai/review.html", aiReviewProbeData(map[string]bool{}, nil, nil, nil))
	if !strings.Contains(emptyNoPerm, `colspan="3"`) {
		t.Error("审核页空态（无权限）应跨 3 列")
	}
	for _, want := range []string{"没有待审批写动作", "还没有复核结论", "没有待审核任务"} {
		if !strings.Contains(empty, want) {
			t.Errorf("审核页空态缺少 %q", want)
		}
	}
}

func warehouseOverviewProbeData() map[string]any {
	return groupDData(map[string]any{
		"SelectedProject": "pr1",
		"From":            "2026-01-01",
		"To":              "2026-01-31",
		"Projects":        []map[string]any{{"ID": "pr1", "Name": "站点一"}, {"ID": "pr2", "Name": "站点二"}},
		"Stats": map[string]any{
			"EnabledWarehouses": 2, "StockCurrency": "USD", "StockValue": 1234.5, "TotalOnHand": 10, "TotalAvailable": 8,
			"TotalReserved": 1, "InTransit": 1, "PeriodOutQty": 5,
			"OutAlertCount": 1, "LowAlertCount": 2, "OverAlertCount": 0,
			"OutAlertWidth": 10.0, "LowAlertWidth": 20.0, "OverAlertWidth": 0.0,
			"LowAlertX": 10.0, "OverAlertX": 30.0,
			"Warehouses": []map[string]any{{"WarehouseName": "苏州仓", "WarehouseCode": "SZ", "SKUCount": 1, "OnHand": 10, "Available": 8, "StockValue": 100.0, "PeriodOut": 5, "OutSharePct": 50.0}},
			"TopSkus":    []map[string]any{{"SKUCode": "TEE", "Name": "T 恤", "PeriodOut": 5, "SharePct": 100.0, "DailyAvg": 0.5, "Available": 8, "DOS": 16.0}},
		},
	})
}

func TestWarehouseOverviewDateRangeUsesCompactFilterLabels(t *testing.T) {
	out := renderAdminPage(t, "overview/warehouse_overview.html", warehouseOverviewProbeData())
	for _, want := range []string{
		`<label class="sr-only" for="whov-from">开始日期</label>`,
		`<label class="sr-only" for="whov-to">结束日期</label>`,
		`id="whov-from" name="from"`,
		`id="whov-to" name="to"`,
		`name="preset" value="custom"`,
		`data-wb-sep-toggle`,
		`苏州仓`, `TEE`, `USD 1234.50`, `USD 100.00`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("仓库总览缺少 %q", want)
		}
	}
	// x-field filter sr-only 不生成外层 .filter-field 容器（已有容器），只补读屏标签。
	for _, bad := range []string{`<div class="filter-field"><label class="sr-only" for="whov-from"`, `for="whov-from">开始日期</label><label`} {
		if strings.Contains(out, bad) {
			t.Errorf("仓库总览日期标签不应额外包一层：%q", bad)
		}
	}
	if strings.Contains(out, "{{") {
		t.Error("仓库总览输出残留模板语法")
	}
}

func articleCategoriesProbeData(allow map[string]bool, rows []map[string]any) map[string]any {
	return groupDData(map[string]any{
		"ProjectID": "pr1", "SiteID": "", "Keyword": "",
		"Projects":  []map[string]any{{"ID": "pr1", "Name": "站点一"}, {"ID": "pr2", "Name": "站点二"}},
		"Rows":      rows,
		"canAccess": followupCanAccess(allow),
		"resource": func(u, m string) *view.Resource {
			title := "资源"
			if m == "GET" {
				if strings.HasPrefix(u, "/admin/article-categories/new?") && !allow["POST /api/content/create"] {
					return nil
				}
				title = "新建分类"
			}
			return &view.Resource{URL: u, Title: title}
		},
	})
}

func TestArticleCategoriesPageTableDrawerAndFormOwnership(t *testing.T) {
	rows := []map[string]any{
		{"ID": "cat-1", "Title": "行业资讯", "ProjectID": "pr1", "Depth": 0, "ArchivePath": "/blog/new", "ArticleCount": 3, "Published": true, "HasCustomLanding": false},
		{"ID": "cat-2", "Title": "厂商动态", "ProjectID": "pr1", "ParentID": "cat-1", "ParentTitle": "行业资讯", "Depth": 1, "ArchivePath": "/blog/category/vendors"},
	}
	allowAll := map[string]bool{
		"POST /api/content/create": true, "POST /api/content/update": true, "POST /api/content/delete": true,
	}
	out := renderAdminPage(t, "content/article_categories.html", articleCategoriesProbeData(allowAll, rows))
	for _, want := range []string{
		`data-drawer-open`, `data-drawer-src="/admin/article-categories/new?projectId=pr1"`,
		`class="col-actions">操作<`,
		`data-drawer-title="新建分类"`,
		`id="artcat-del-cat-1"`, `action="/admin/article-categories/delete"`, `data-confirm=`,
		`form="artcat-del-cat-1"`,
		`name="ids" value="cat-1"`, `data-check-all`,
		`data-write-target="result"`, `data-write-swap="innerHTML"`, `data-write-reload`,
		`data-write-result`, `data-write-status`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("文章分类页（全权限）缺少 %q", want)
		}
	}
	// 生成的删除表单必须带 data-write 属性与 CSRF 隐藏域，且不是嵌套在批量表单内。
	if !strings.Contains(out, `form data-write method="post" action="/admin/article-categories/delete"`) {
		t.Error("文章分类删除表单缺少 x-action 生成的 data-write 标记")
	}
	if !strings.Contains(out, `name="csrf_token" value="tok"`) {
		t.Error("文章分类删除表单缺少 CSRF 隐藏域")
	}

	// 只读（无任何写权限）：不渲染新建抽屉、操作列、勾选列与删除表单。
	out = renderAdminPage(t, "content/article_categories.html", articleCategoriesProbeData(map[string]bool{}, rows))
	for _, unwanted := range []string{`data-drawer-src="/admin/article-categories/new`, `col-actions`, `/admin/article-categories/delete`, `data-check-all`} {
		if strings.Contains(out, unwanted) {
			t.Errorf("文章分类页（只读）不应出现 %q", unwanted)
		}
	}
	if !strings.Contains(out, "行业资讯") {
		t.Error("文章分类页只读时仍应渲染行数据")
	}

	// 仅查看无删除：有操作列（因为 canUpdate 可单独授予）时无勾选列；空态跨 6 + 1 = 7。
	onlyUpdate := map[string]bool{"POST /api/content/update": true}
	empty := renderAdminPage(t, "content/article_categories.html", articleCategoriesProbeData(onlyUpdate, nil))
	if strings.Contains(empty, `data-check-all`) {
		t.Error("无删除权限时不应渲染全选列")
	}
	if !strings.Contains(empty, `colspan="7"`) {
		t.Error("无删除权限的空态应跨 7 列（6 业务列 + 操作列）")
	}
	full := renderAdminPage(t, "content/article_categories.html", articleCategoriesProbeData(allowAll, nil))
	if !strings.Contains(full, `colspan="8"`) {
		t.Error("全权限空态应跨 8 列（勾选 + 6 业务列 + 操作列）")
	}
	if !strings.Contains(full, "还没有文章分类") {
		t.Error("空态文案丢失")
	}
}
