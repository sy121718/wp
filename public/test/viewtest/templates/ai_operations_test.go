package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/lang"
)

func TestOperationPanelFixture(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	signal := aiservice.OperationSignal{Metric: "netSalesCents", Source: "orders", Currency: "CNY", Unit: "cents", Status: "success", Priority: "high", Advice: "checkRevenue", Actionable: true, From: "2026-01-10", To: "2026-01-16", PreviousFrom: "2026-01-03", PreviousTo: "2026-01-09", Direction: "down", Value: 120099, Previous: 200000, Difference: -79901, Percent: -39.95, HasValue: true, HasPrevious: true, HasDifference: true, HasPercent: true}
	now := time.Date(2026, 1, 17, 9, 30, 0, 0, time.Local)
	action := aiservice.OperationAction{ID: "3be12f8d-f79f-4ab6-821f-5420809e22ef", Version: 7, Metric: signal.Metric, State: "open", Baseline: signal}
	reviewed := action
	reviewed.State = "reviewed"
	reviewed.HandledBy = "manual"
	reviewed.Note = "<script>hidden()</script>"
	reviewed.HandledAt = &now
	reviewed.CheckedAt = &now
	reviewed.Comparison = "improved"
	reviewed.Latest = &signal
	panels := map[string]aiservice.OperationRow{
		"empty":    {},
		"initial":  {Signal: signal, CanStart: true},
		"open":     {Signal: signal, Action: &action, CanAssist: true, PreviewKinds: []string{"discount"}, CanHandle: true, CanDismiss: true},
		"pending":  {Signal: signal, Action: &action, Pending: []aimodel.OperationAttempt{{Status: "pending", TaskID: "task-a", Path: "/api/v1/discounts/drafts", Method: "POST"}}},
		"reviewed": {Signal: signal, Action: &reviewed, CanLearn: true, CanRepeat: true, CanRecheck: true},
	}
	for _, code := range []string{"zh-CN", "en-US"} {
		for key, row := range panels {
			panel := aiservice.OperationPanel{Experts: []string{"analyst", "marketing"}}
			if key == "reviewed" {
				reviewed.Contributors = []aiservice.OperationPlan{{Expert: "analyst", TaskID: "c6ff241d-7471-4331-a542-74c3f9287821"}}
				panel.Contributions = []aiservice.OperationContribution{{Expert: "analyst", Improved: 1}, {Incomparable: 1}}
			}
			if key != "empty" {
				panel.ProjectID = "p"
				panel.ProjectName = "Shop A"
				panel.CanSchedule = true
				panel.Ready = true
				panel.Rows = []aiservice.OperationRow{row, {Signal: aiservice.OperationSignal{Metric: "views", Source: "analytics", Status: "forbidden"}}, {Signal: aiservice.OperationSignal{Metric: "orders", Source: "orders", Status: "success", HasValue: true}}}
			}
			if key == "open" || key == "initial" {
				for _, metric := range []string{"outOfStock", "draftProducts"} {
					r := row
					r.Signal.Metric = metric
					r.CanSuggestSEO = metric == "draftProducts"
					r.Signal.Source = "inventory"
					if row.Action != nil {
						a := action
						a.Metric = metric
						r.Action = &a
						r.PreviewKinds = []string{"purchase"}
						r.Sources = []aiservice.OperationOption{{ID: "11111111-1111-4111-8111-111111111111", Name: "供应商"}}
						r.Warehouses = []aiservice.OperationOption{{ID: "22222222-2222-4222-8222-222222222222", Name: "广州仓"}}
						r.Stocks = []aiservice.OperationStock{{WarehouseID: r.Warehouses[0].ID, SKUCode: "STOCK-1"}}
						if metric == "draftProducts" {
							r.Signal.Source = "products"
							r.PreviewKinds = []string{"product", "seo"}
							r.Products = []aiservice.OperationOption{{ID: "33333333-3333-4333-8333-333333333333", Name: "草稿商品 <script>hidden()</script>"}}
						}
					}
					panel.Rows = append(panel.Rows, r)
				}
			}
			scope := groupDRenderScopeFor(code)
			scope.Translate = func(key, fallback string) string {
				entry, ok := seed.Lookup(code, key)
				if !ok {
					t.Errorf("%s 缺少 %s", code, key)
					return fallback
				}
				return entry.Value
			}
			out, err := render(t, reviewSet(t), "admin/ai/drawers/operations.html", panel, scope)
			if err != nil {
				t.Fatalf("%s %s: %v", code, key, err)
			}
			if !strings.Contains(out, "data-drawer-fragment") || strings.Contains(out, "<template") || strings.Contains(out, "<svg") || strings.Contains(out, "<script") {
				t.Fatalf("受限标签 %s: %.350s", key, out)
			}
			if key != "empty" {
				for _, value := range []string{"1200.99", "-799.01", "-39.95%", "data-operation-gap", "data-operation-value>\n0\n", "Shop A"} {
					if !strings.Contains(out, value) {
						t.Errorf("%s 缺少 %s", key, value)
					}
				}
			}
			if (key == "open" || key == "initial") != strings.Contains(out, "data-op-suggestion") {
				t.Error("建议带入资格", key)
			}
			if (key == "open") != strings.Contains(out, "data-operation-assist") {
				t.Error("操作资格", key)
			}
			for _, kind := range []string{"discount", "purchase", "product", "seo"} {
				if (key == "open") != strings.Contains(out, `data-op-kind="`+kind+`"`) {
					t.Errorf("预演资格异常 %s %s", kind, key)
				}
			}
			if key == "reviewed" && (!strings.Contains(out, `data-plan-by="analyst"`) || !strings.Contains(out, `data-reviewed-expert="analyst"`)) {
				t.Fatal("缺少真实参与和复查记录")
			}
			if key == "reviewed" && !strings.Contains(out, "2026-01-17 09:30") {
				t.Error("缺少处理时间")
			}
			if code == "en-US" && key == "initial" && !strings.Contains(out, "Net sales") {
				t.Error("英文未取词")
			}
			if dir := os.Getenv("GOWP_AI_OPERATIONS_FIXTURE"); dir != "" && code == "zh-CN" {
				if err := os.WriteFile(filepath.Join(dir, key+".html"), []byte(out), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestOperationReviewTools(t *testing.T) {
	tools := aiservice.ToolManager{
		ProjectName: "示例商城", Scope: aimodel.ToolScope{ProjectID: "p"},
		Tools: []aiservice.ManagedTool{{
			ReusableTool: aimodel.ReusableTool{ToolKey: "my_review_outOfStock", State: "suggested", Version: 2, UseCount: 4, Evidence: 3, LastSeen: time.Date(2026, 1, 17, 9, 30, 0, 0, time.UTC)},
			Metric:       "outOfStock", Lesson: "核对订单后补货", Path: "/api/v1/inventory/alerts", Allowed: true, CanEnable: true, CanIgnore: true,
			Permissions: []string{"GET /api/inventory/stock/alert"},
		}},
	}
	out, err := render(t, reviewSet(t), "admin/ai/drawers/tools.html", tools, groupDRenderScopeFor("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"经营复查", "实物库存不足", "只读复查当前指标", "核对订单后补货", "工具调用次数 4", "确认启用", "GET /api/inventory/stock/alert"} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s", want)
		}
	}
	if strings.Contains(out, "data-tool-review") {
		t.Fatal("未启用工具出现复查入口")
	}
	tools.Tools[0].State = "enabled"
	tools.Tools[0].CanEnable, tools.Tools[0].CanIgnore = false, false
	tools.Tools[0].CanDisable, tools.Tools[0].CanReview = true, true
	scope := groupDRenderScopeFor("en-US")
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	scope.Translate = func(key, fallback string) string {
		if entry, ok := seed.Lookup("en-US", key); ok {
			return entry.Value
		}
		return fallback
	}
	enabled, err := render(t, reviewSet(t), "admin/ai/drawers/tools.html", tools, scope)
	if err != nil || !strings.Contains(enabled, "Run read-only review") || !strings.Contains(enabled, "data-tool-review") {
		t.Fatalf("未显示复查入口 %v %s", err, enabled)
	}
	if dir := os.Getenv("GOWP_AI_OPERATIONS_FIXTURE"); dir != "" {
		item := aiservice.OperationSignal{Source: "inventory", Metric: "outOfStock", Unit: "stockRows", HasValue: true, Value: 1, From: "2026-01-17"}
		base := item
		base.Value = 4
		fragment, err := render(t, reviewSet(t), "admin/ai/components/operation_review.html", aiservice.OperationReview{Current: item, Baseline: &base, Comparison: "improved", Experience: "核对到货周期再补货"}, groupDRenderScopeFor("zh-CN"))
		if err != nil {
			t.Fatal(err)
		}
		localized, err := render(t, reviewSet(t), "admin/ai/drawers/tools.html", tools, groupDRenderScopeFor("zh-CN"))
		if err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"tools": localized, "review": fragment} {
			if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if strings.Contains(out, "成功查询次数") || strings.Contains(out, "<template") {
		t.Fatal("复查误用普通工具的证据或受限标签")
	}
}

func TestOperationSnapshotPresentation(t *testing.T) {
	panel := aiservice.OperationPanel{Ready: true, ProjectID: "p", ProjectName: "Shop", Rows: []aiservice.OperationRow{
		{Signal: aiservice.OperationSignal{Metric: "notIndexed", Source: "seo", Status: "success", Priority: "high", HasValue: true, Value: 5, From: "2026-01-10", To: "2026-01-10"}},
		{Signal: aiservice.OperationSignal{Metric: "outOfStock", Source: "inventory", Status: "success", Priority: "high", HasValue: true, Value: 2, From: "2026-01-12", To: "2026-01-12"}},
	}}
	out, err := render(t, reviewSet(t), "admin/ai/drawers/operations.html", panel, groupDRenderScopeFor("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"data-drawer-readonly", "当前快照", "报告日期", "2026-01-10", "快照日期", "2026-01-12"} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s", want)
		}
	}
	if strings.Contains(out, "暂无可比上期") {
		t.Error("快照不应提示上期缺失")
	}
}
