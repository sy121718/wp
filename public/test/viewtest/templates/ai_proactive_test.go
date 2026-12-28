package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	workbenchdto "go_wp/internal/module/workbench/dto"
	pageview "go_wp/pkg/view"
	"go_wp/public/lang"
)

func TestProactiveFixture(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	save := func(name, raw string) {
		t.Helper()
		if dir := os.Getenv("GOWP_AI_OPERATIONS_FIXTURE"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)
	base := aiservice.OperationSignal{Metric: "paidOrders", Source: "orders", Status: "success", Priority: "high", Unit: "count", HasValue: true, Value: 2, From: "2026-12-05", To: "2026-12-11", Advice: "checkPayment"}
	current := base
	current.Value, current.Previous, current.Percent, current.HasPercent, current.HasPrevious, current.HasDifference, current.Difference = 7, 12, -41.67, true, true, true, -5
	current.From, current.To = "2026-12-20", "2026-12-26"
	current.Direction = "down"
	alert := aiservice.OperationNotice{ID: "acac4567-1111-4444-8888-0123456789ab", ActionID: "beac4567-1111-4444-8888-0123456789ab", Version: 2, Metric: base.Metric, Source: base.Source, Kind: "review", Comparison: "improved", Priority: "high", Expert: "analyst", Reviewer: "quality", CreatedAt: now, Signal: current, Baseline: base, Selected: true, Unread: true, Improved: 2, Worse: 1, HasLesson: true, TaskID: "12444567-1111-4444-8888-0123456789ab"}
	stock := aiservice.OperationSignal{Metric: "outOfStock", Source: "inventory", Status: "success", Priority: "medium", Unit: "count", Value: 8, HasValue: true, Actionable: true, From: "2026-12-27", To: "2026-12-27", Advice: "replenish"}
	risk := aiservice.OperationNotice{ID: "acac4567-2222-4444-8888-0123456789ab", ActionID: "beac4567-2222-4444-8888-0123456789ab", Version: 1, Metric: stock.Metric, Source: stock.Source, Signal: stock, Kind: "risk", Priority: "medium", CreatedAt: now}
	reviewed := aiservice.OperationAction{ID: alert.ActionID, Version: 2, Metric: alert.Metric, State: "reviewed", Comparison: "improved", Baseline: base, Latest: &current, CheckedAt: &now}
	suggested := aiservice.OperationAction{ID: risk.ActionID, Version: 1, Metric: risk.Metric, State: "suggested", Baseline: stock}
	rows := []aiservice.OperationRow{{Signal: current, Notice: &alert, Action: &reviewed, CanLearn: true}, {Signal: stock, Notice: &risk, Action: &suggested, CanAccept: true, CanDismiss: true}}
	access := true
	can := func(path string, method ...string) bool { return access || path != "/api/ai/session/events" }
	panel := map[string]any{"ProjectID": "p", "ProjectName": "晴窗园艺", "SiteID": "", "SiteName": "", "Ready": true, "Count": 1, "Unread": 1, "CanSchedule": true, "Rows": rows, "Notices": []aiservice.OperationNotice{alert, risk}, "Experts": []string{}, "Contributions": []aiservice.OperationContribution{}, "canAccess": can}
	for _, code := range []string{"zh-CN", "en-US"} {
		sc := groupDRenderScopeFor(code)
		sc.Translate = func(k, fallback string) string {
			ent, ok := seed.Lookup(code, k)
			if !ok {
				t.Errorf("缺少 %s %s", code, k)
				return fallback
			}
			return ent.Value
		}
		renderOne := func(template string, data any) string {
			t.Helper()
			out, err := render(t, reviewSet(t), "admin/ai/"+template+".html", data, sc)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "<template") || strings.Contains(out, "<script") || strings.Contains(out, "<svg") {
				t.Fatal("存在禁止的抽屉节点")
			}
			return out
		}
		access = false
		if strings.Contains(renderOne("drawers/operations", panel), alert.TaskID) {
			t.Fatal("没有历史权限仍暴露报告入口")
		}
		access = true
		inbox := renderOne("drawers/operations", panel)
		for _, field := range []string{"data-op-report", "task=" + alert.TaskID, "project=p", "data-op-read", "value=\"read\"", "name=\"noticeId\"", "data-op-review-values", "data-op-jump=\"paidOrders\"", "data-operation-schedule=\"proactive\""} {
			if !strings.Contains(inbox, field) {
				t.Fatalf("缺少提醒标记 %s", field)
			}
		}
		if strings.Count(inbox, "data-op-review-values") != 1 || strings.Count(inbox, "data-op-notice=") != 2 {
			t.Fatal("通知数量或表单重复")
		}
		sample, _, _ := strings.Cut(inbox, "</article>")
		if strings.Contains(sample, "-41.67") || !strings.Contains(sample, "2026-12-05") || !strings.Contains(sample, "2026-12-20") {
			t.Fatal("复查提醒混入了上一周的环比")
		}
		count := renderOne("components/operation_count", panel)
		if !strings.Contains(count, "data-op-unread-count") {
			t.Fatal("未展示独立的未读数")
		}
		schedule := renderOne("drawers/manage", map[string]any{"canAccess": can, "Query": aidto.ManagerQuery{ManagerScope: aidto.ManagerScope{ProjectID: "p"}, Panel: "daily"}, "ProjectName": "晴窗园艺", "ScheduleExperts": []any{}, "Schedules": []any{}, "Paging": aiservice.WorkbenchManager{}.Paging, "CanWatchPages": false})
		if !strings.Contains(schedule, "data-plan-terms") || !strings.Contains(schedule, `value="proactive"`) {
			t.Fatal("没有主动经营选项或费用说明")
		}
		if code == "zh-CN" {
			save("inbox", inbox)
			save("inbox-count", count)
			save("active-plan", schedule)
		}
	}
	data := adminShellData()
	data["ActiveHomeTab"] = "ai"
	data["CanUseAI"] = true
	data["ActiveProjectID"] = "p"
	data["ActiveSiteID"] = ""
	data["Overview"] = workbenchdto.OverviewSnapshot{}
	data["canAccess"] = can
	data["resource"] = func(path, method string) *pageview.Resource {
		if method == "GET" && strings.HasPrefix(path, "/admin/ai/workbench/") && can(path, method) {
			return &pageview.Resource{URL: path, Title: "工作台"}
		}
		return nil
	}
	html, err := render(t, newAdminTestSet(), "admin/dashboard", data)
	if err != nil {
		t.Fatal(err)
	}
	save("active-dashboard", html)
	data["ActiveProjectID"] = ""
	for _, mode := range []string{"optional", "personal"} {
		data["canAccess"] = func(path string, method ...string) bool { return mode != "personal" || path != "/api/project/list" }
		html, err = render(t, newAdminTestSet(), "admin/dashboard", data)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, "data-wb-skill-list") || !strings.Contains(html, "data-ai-target=") {
			t.Fatal("个人空间缺失技能或范围预检")
		}
		save(mode+"-dashboard", html)
	}
}
