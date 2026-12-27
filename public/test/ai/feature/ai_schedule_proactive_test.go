package feature

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	aidto "go_wp/internal/module/ai/dto"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	orderhttp "go_wp/internal/module/order/inbound/http"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestProactiveSchedule(t *testing.T) {
	for _, tc := range []struct {
		name           string
		current, calls int
		fail           bool
	}{{"solo", 6, 1, false}, {"team", 4, 3, false}, {"failure", 4, 1, true}} {
		t.Run(tc.name, func(t *testing.T) {
			db := support.NewMigratedPGTestDB(t)
			ctx := t.Context()
			const uid int64 = 51
			pid, sid, other := uuid.NewString(), uuid.NewString(), uuid.NewString()
			support.SeedProjectRow(t, db, pid, "经营报告")
			insert := func(query string, args ...any) {
				t.Helper()
				if err := db.Exec(query, args...).Error; err != nil {
					t.Fatal(err)
				}
			}
			insert(`INSERT INTO sites(id,project_id,code,name,status,is_default) VALUES (?,?,'A','本站','active',true),(?,?,'B','其他站','active',false)`, sid, pid, other, pid)
			e, err := casbin.NewMemoryEnforcerForTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(casbin.InstallEnforcerForTest(e))
			policy := func(ok bool, err error) {
				t.Helper()
				if !ok || err != nil {
					t.Fatal("策略变更", err)
				}
			}
			for _, path := range []string{"/api/project/list", "/api/sites/list", "/admin/orders", "/api/ai/session/list", "/api/ai/session/get", "/api/ai/session/events"} {
				policy(e.AddPolicy("51", path, "GET", path))
			}
			policy(e.AddPolicy("51", "/api/ai/chat", "POST", "ai:chat"))
			r := web.New(nil)
			view.InstallOnRouter(r)
			p := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
			states := &handoffAdminState{active: map[uint64]bool{51: true}}
			m := aihttp.NewAIModule(aihttp.AIDeps{Platform: p, Secret: testCipherSecret, AdminStates: states, WorkbenchCtx: operationTestScope{businessScope{id: pid, site: sid}}, CanAccess: func(_ context.Context, id int64, path, method string) (bool, error) {
				return mw.EnforceForUser(id, path, method)
			}})
			m.Setup()
			p.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
			(&orderhttp.OrderModule{Service: orderservice.NewService(orderservice.ServiceDeps{DB: db}), Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
			m.LinkOpenAPIRuntime(r, r.APIEntries()...)
			prepareManagerModel(t, ctx, m.Service)
			plan := &operationTransport{fail: tc.fail}
			m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: plan}})
			runner := aiservice.DailyRunner{Tasks: m.TaskService, Sessions: m.Sessions, States: states}
			req := aidto.ScheduleWriteReq{Frequency: "daily", Clock: "09:00", Goal: "计划私有目标", ProviderKey: "native-gateway", Model: "native-model", Workflow: "proactive"}
			req.ProjectID, req.SiteID = pid, sid
			invalid := req
			invalid.ProjectID, invalid.SiteID = "", ""
			if m.Service.WriteSchedule(ctx, uid, &invalid) == nil {
				t.Fatal("全局计划越权")
			}
			invalid = req
			invalid.Frequency = "page_live"
			if m.Service.WriteSchedule(ctx, uid, &invalid) == nil {
				t.Fatal("发布事件不应触发主动分析")
			}
			invalid = req
			invalid.Expert = "expert:" + uuid.NewString() + ":1"
			if m.Service.WriteSchedule(ctx, uid, &invalid) == nil {
				t.Fatal("不可固定额外角色")
			}
			if err := m.Service.WriteSchedule(ctx, uid, &req); err != nil {
				t.Fatal(err)
			}
			fetch := func() aimodel.Schedule {
				t.Helper()
				rows, err := m.Service.ListDailySchedules(ctx, uid, pid, sid)
				if err != nil || len(rows) != 1 {
					t.Fatal("缺少计划", err)
				}
				return rows[0]
			}
			run := func() error {
				row := fetch()
				cmd := aidto.ScheduleActionReq{Action: "run"}
				cmd.ProjectID, cmd.SiteID, cmd.ID, cmd.Version = pid, sid, row.ID, row.Version
				return runner.Control(ctx, uid, &cmd)
			}
			tasks := func(site string) *aidto.TaskListCountsResp {
				t.Helper()
				out, err := m.TaskService.ListWithCounts(ctx, uid, pid, site, "", "all", 20)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			seedOperationSales(t, db, pid, other, 8, 9000, 10)
			seedOperationSales(t, db, pid, other, 1, 9000, 1)
			if err := run(); err != nil || fetch().LastState != "idle" || len(plan.bodies) != 0 || len(tasks(sid).Tasks) != 0 {
				t.Fatal("未隔离其他站点或空轮付费", err)
			}
			// 只改变订单总笔数，已支付笔数和净额保持不变。
			for days, n := range map[int]int{8: 10, 1: tc.current} {
				seedOperationSales(t, db, pid, sid, days, 1100, 2)
				when := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days)
				for i := 2; i < n; i++ {
					insert(`INSERT INTO orders(project_id,source_site_id,order_no,status,total,attribution,create_time,update_time) VALUES (?,?,?,'pending',1100,'{}',?,?)`, pid, sid, uuid.NewString(), when, when)
				}
			}
			insert("UPDATE ai_schedule SET next_run=? WHERE id=?", time.Now().Add(-time.Minute), fetch().ID)
			err = runner.Run(ctx)
			result := fetch()
			if (err != nil) != tc.fail || result.LastTask == nil || len(plan.bodies) != tc.calls {
				t.Fatalf("结果 %s 请求 %d 次，期望 %d 次，错误 %v", result.LastState, len(plan.bodies), tc.calls, err)
			}
			for _, raw := range plan.bodies {
				if strings.Contains(raw, `"tools":`) || strings.Contains(raw, "paidOrders") || strings.Contains(raw, "netSalesCents") || strings.Contains(raw, "strictly-private") || !strings.Contains(raw, "proactive") || !strings.Contains(raw, req.Goal) {
					t.Fatal("模型证据越界或计划目标缺失")
				}
			}
			id := *result.LastTask
			if err := run(); err != nil || fetch().LastState != "idle" || len(plan.bodies) != tc.calls || len(tasks(sid).Tasks) != 1 {
				t.Fatal("同一异常重复执行", err)
			}
			if tc.fail {
				if result.LastState != "failed" {
					t.Fatal("失败被当作成功")
				}
				return
			}
			if result.LastState != "completed" || len(tasks("").Tasks) != 0 || tasks(sid).Completed != 1 {
				t.Fatal("错误的报告归属或状态", result.LastState)
			}
			task, err := m.TaskService.Get(ctx, uid, id)
			if err != nil || task.SessionID <= 0 || task.Budget.MaxModelRounds != tc.calls || task.Usage.ModelRounds != tc.calls || task.Usage.ToolCalls != 0 {
				t.Fatalf("报告或调用次数异常 %+v %v", task, err)
			}
			if _, err = m.TaskService.Create(ctx, uid, &aidto.TaskCreateReq{Goal: "复用会话", SessionID: task.SessionID}); err == nil {
				t.Fatal("经营报告不能附着到普通任务")
			}
			turns, err := m.TaskService.TaskTurns(ctx, uid, id, m.Sessions)
			raw, _ := json.Marshal(turns)
			if err != nil || turns.CanSend || !strings.Contains(string(raw), "请先核对订单渠道") || !strings.Contains(string(raw), "analyst") || strings.Contains(string(raw), req.Goal) {
				t.Fatal("报告回看失败或暴露计划目标", err)
			}
			if _, err = m.Sessions.GetSession(ctx, task.SessionID, uid); err != nil {
				t.Fatal(err)
			}
			checkReport := func(want string) {
				t.Helper()
				out, err := m.Service.WorkbenchManager(ctx, uid, &aidto.ManagerQuery{Panel: "daily", ManagerScope: aidto.ManagerScope{ProjectID: pid, SiteID: sid}})
				if err != nil || len(out.Schedules) != 1 {
					t.Fatal("读取计划列表", err)
				}
				if err := m.TaskService.AttachScheduleReports(ctx, uid, out); err != nil || out.Schedules[0].TaskID != want {
					t.Fatal("巡检报告入口权限错误", err)
				}
			}
			checkReport(id)
			policy(e.RemovePolicy("51", "/admin/orders", "GET", "/admin/orders"))
			checkReport("")
			if out := tasks(sid); len(out.Tasks) != 0 || out.Completed != 0 || out.ArchivedCount != 0 {
				t.Fatal("撤权后任务或计数仍可见")
			}
			if _, err = m.TaskService.Get(ctx, uid, id); err == nil {
				t.Fatal("撤权后任务详情仍可见")
			}
			if _, err = m.TaskService.TaskTurns(ctx, uid, id, m.Sessions); err == nil {
				t.Fatal("撤权后报告仍可见")
			}
			if _, err = m.TaskService.EventsAfter(ctx, uid, id, 0, 100); err == nil {
				t.Fatal("撤权后任务摘要仍可见")
			}
			if _, err = m.Sessions.GetSession(ctx, task.SessionID, uid); err == nil {
				t.Fatal("撤权后会话仍可见")
			}
			if _, _, err = m.Sessions.ListEvents(ctx, task.SessionID, 1, 20, uid); err == nil {
				t.Fatal("撤权后会话事件仍可见")
			}
			if _, err = m.TaskService.SetArchived(ctx, uid, id, true); err == nil {
				t.Fatal("撤权后仍可归档")
			}
		})
	}
}
