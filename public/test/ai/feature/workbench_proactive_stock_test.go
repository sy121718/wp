package feature

import (
	"context"
	projectservice "go_wp/internal/module/project/service"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aihttp "go_wp/internal/module/ai/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	inventoryhttp "go_wp/internal/module/inventory/http"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/rls"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 真实库存和通知事务。模型传输只记录请求，便于精确核对同范围并发计划是否重复调用。
type stockNoticeTransport struct {
	sync.Mutex
	operationTransport
}

func (s *stockNoticeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.Lock()
	defer s.Unlock()
	return s.operationTransport.RoundTrip(r)
}

func TestProactiveStockNotices(t *testing.T) {
	ctx := t.Context()
	db := support.NewMigratedPGTestDB(t)
	pid, sid, wh := uuid.NewString(), uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "库存主动提醒")
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	policy := func(ok bool, err error) {
		t.Helper()
		if !ok || err != nil {
			t.Fatal(err)
		}
	}
	const permission = "/api/inventory/stock/alert"
	const uid = int64(51)
	for _, actor := range []string{"51", "52"} {
		for _, path := range []string{"/api/project/list", "/admin/sites", permission, "/api/ai/session/events", "/api/ai/session/get", "/admin/ai/sessions"} {
			policy(e.AddPolicy(actor, path, "GET", path))
		}
		policy(e.AddPolicy(actor, "/api/ai/chat", "POST", "ai:chat"))
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	moduleSettings := projectservice.NewService(db)
	platform := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
	states := &handoffAdminState{active: map[uint64]bool{51: true, 52: true}}
	m := aihttp.NewAIModule(aihttp.AIDeps{Platform: platform, Secret: testCipherSecret, AdminStates: states, WorkbenchCtx: operationTestScope{businessScope{id: pid, site: sid}}, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return mw.EnforceForUser(uid, path, method)
	}})
	m.Setup()
	platform.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
	inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: platform, Projects: businessProjects{}, ModuleSettings: moduleSettings}).Setup()
	m.LinkOpenAPIRuntime(r, r.APIEntries()...)
	prepareManagerModel(t, ctx, m.Service)
	mock := new(stockNoticeTransport)
	m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: mock}})
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO sites(id,project_id,code,name,status,is_default) VALUES (?,?,'A','本站','active',true)", sid, pid)
	exec("INSERT INTO inventory_warehouses(id,project_id,code,name) VALUES (?,?,'A','仓库')", wh, pid)
	exec(`INSERT INTO inventory_stocks(project_id,warehouse_id,sku_code,quantity,reserved_quantity,track_quantity,remark)
 VALUES (?,?,'A',0,0,true,'strictly-private'),(?,?,'B',4,4,true,''),(?,?,'C',2,0,true,'')`, pid, wh, pid, wh, pid, wh)
	stock := func(value int) {
		t.Helper()
		exec("UPDATE inventory_stocks SET quantity=? WHERE project_id=? AND sku_code='A'", value, pid)
	}
	q := aidto.ManagerScope{ProjectID: pid}
	runner := aiservice.DailyRunner{Tasks: m.TaskService, Sessions: m.Sessions, States: states}
	for _, clock := range []string{"09:00", "10:00"} {
		request := aidto.ScheduleWriteReq{Frequency: "daily", Clock: clock, Goal: "核对库存风险", ProviderKey: "native-gateway", Model: "native-model", Workflow: "proactive"}
		request.ProjectID = pid
		if err := m.Service.WriteSchedule(ctx, uid, &request); err != nil {
			t.Fatal("保存主动计划", err)
		}
	}
	plans := func() []aimodel.Schedule {
		t.Helper()
		schedules, err := m.Service.ListDailySchedules(ctx, uid, pid, "")
		if err != nil || len(schedules) != 2 {
			t.Fatal("计划数量", len(schedules), err)
		}
		return schedules
	}
	run := func(item aimodel.Schedule) error {
		return runner.Control(ctx, uid, &aidto.ScheduleActionReq{Action: "run", ManagerRecord: aidto.ManagerRecord{ManagerScope: q, ID: item.ID, Version: item.Version}})
	}
	once := func() {
		t.Helper()
		if err := run(plans()[0]); err != nil {
			t.Fatal("执行主动计划", err)
		}
	}
	panel := func(owner int64, site string, light bool) *aiservice.OperationPanel {
		t.Helper()
		out, err := m.OpenAPITools.Operations(ctx, owner, &aidto.ManagerScope{ProjectID: pid, SiteID: site}, light)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	notice := func(metric string) aiservice.OperationNotice {
		t.Helper()
		for _, n := range panel(uid, "", false).Notices {
			if n.Metric == metric {
				return n
			}
		}
		t.Fatalf("未发现 %s 通知", metric)
		return aiservice.OperationNotice{}
	}
	change := func(n aiservice.OperationNotice, action string) error {
		req := aidto.OperationWriteReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: q, ID: n.ActionID, Version: n.Version}, Metric: n.Metric, Action: action}
		switch action {
		case "read":
			req.NoticeID = n.ID
		case "handled":
			req.Note = "已到货"
		}
		return m.OpenAPITools.WriteOperation(ctx, uid, &req)
	}
	done := make(chan error, 2)
	for _, item := range plans() {
		go func() { done <- run(item) }()
	}
	firstErr, secondErr := <-done, <-done
	if firstErr != nil || secondErr != nil {
		t.Fatal("并发计划", firstErr, secondErr)
	}
	notices := panel(uid, "", false)
	if len(notices.Notices) != 2 || notices.Unread != 2 || notices.Count != 2 || panel(uid, "", true).Unread != 2 || len(mock.bodies) != 3 {
		t.Fatalf("同一风险重复生成、数量或分工异常，调用 %d，提醒 %+v", len(mock.bodies), notices.Notices)
	}
	first := notices.Notices[0]
	if !first.Selected || first.TaskID == "" || first.Kind != "risk" || first.Metric != "outOfStock" || first.Version != 1 || first.Signal.Value != 1 || first.Expert != "supply" || first.Reviewer != "quality" || notices.Notices[1].Selected || notices.Notices[1].TaskID != "" {
		t.Fatalf("报告没有绑定到唯一最高优先级 %+v", first)
	}
	for _, raw := range mock.bodies {
		if strings.Contains(raw, "strictly-private") || strings.Contains(raw, `"tools":`) {
			t.Fatal("报告越界")
		}
	}
	if panel(52, "", true).Unread != 0 || panel(uid, sid, false).Unread != 0 {
		t.Fatal("跨账号、站点泄漏")
	}
	policy(e.RemovePolicy("51", permission, "GET", permission))
	if panel(uid, "", true).Unread != 0 || len(panel(uid, "", false).Notices) != 0 || change(first, "read") == nil {
		t.Fatal("失权仍能读取或确认提醒")
	}
	policy(e.AddPolicy("51", permission, "GET", permission))
	if change(first, "read") != nil || change(first, "read") != nil || panel(uid, "", true).Unread != 1 {
		t.Fatal("已读操作不幂等")
	}
	once()
	if len(mock.bodies) != 3 || notice(first.Metric).Unread || notice(first.Metric).Version != 1 {
		t.Fatal("重复触发或已读改变业务版本")
	}
	if err := change(first, "accept"); err != nil {
		t.Fatal(err)
	}
	if err := change(notice(first.Metric), "handled"); err != nil {
		t.Fatal(err)
	}
	stock(5)
	once()
	review := notice(first.Metric)
	if review.Kind != "review" || review.Comparison != "improved" || !review.Unread || review.Baseline.Value != 1 || review.Signal.Value != 0 || review.TaskID == "" || review.Version != 4 || review.HasLesson || len(mock.bodies) != 4 {
		t.Fatalf("自动复查没有按基线比较或被误去重 %+v，调用 %d", review, len(mock.bodies))
	}
	if change(first, "read") == nil {
		t.Fatal("旧提醒覆盖新提醒")
	}
	once()
	if n := notice(first.Metric); n.ID != review.ID || n.Recovered || n.TaskID != review.TaskID || len(mock.bodies) != 4 {
		t.Fatal("重复健康读数不应撤掉复查报告")
	}
	stock(0)
	once()
	recurrent := notice(first.Metric)
	if recurrent.Kind != "relapse" || recurrent.ID == review.ID || recurrent.Improved != 1 || recurrent.TaskID == "" || change(review, "read") == nil {
		t.Fatalf("复发或旧通知隔离异常 %+v", recurrent)
	}
	once()
	if len(mock.bodies) != 7 {
		t.Fatalf("复发重复通知 %d", len(mock.bodies))
	}
	if err := change(notices.Notices[1], "dismiss"); err != nil {
		t.Fatal(err)
	}
	once()
	if len(mock.bodies) != 7 || notice("lowStock").ID != notices.Notices[1].ID {
		t.Fatal("搁置后重复唤起相同风险")
	}
	exec("UPDATE inventory_stocks SET quantity=0 WHERE project_id=? AND sku_code='C'", pid)
	once()
	worse := notice(first.Metric)
	if worse.Kind != "worse" || worse.ID == recurrent.ID || worse.Signal.Value != 2 || worse.TaskID == "" {
		t.Fatalf("显著恶化未重新提醒 %+v", worse)
	}
	if err := rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
		return aimodel.AttachOperationReportTx(tx, aimodel.ToolScope{ProjectID: pid, OwnerID: uid}, recurrent.ActionID, recurrent.Version, recurrent.ID, first.TaskID)
	}); err != nil {
		t.Fatal(err)
	}
	if notice(first.Metric).TaskID != worse.TaskID {
		t.Fatal("迟到报告覆盖当前行动")
	}

	exec("UPDATE inventory_stocks SET quantity=5 WHERE project_id=? AND sku_code IN ('A','C')", pid)
	once()
	if !notice(first.Metric).Recovered {
		t.Fatal("已恢复风险没有结束本轮")
	}
	stock(0)
	mock.fail = true
	if err := run(plans()[0]); err == nil {
		t.Fatal("模型异常应向执行者返回失败")
	}
	mock.fail = false
	failed := notice(first.Metric)
	before := len(mock.bodies)
	if failed.ID == worse.ID || !failed.Unread || !failed.Selected || failed.Kind != "relapse" || failed.TaskID != "" {
		t.Fatalf("失败不应丢失提醒或伪造报告 %+v", failed)
	}
	if err := rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
		return aimodel.AttachOperationReportTx(tx, aimodel.ToolScope{ProjectID: pid, OwnerID: uid}, worse.ActionID, worse.Version, worse.ID, worse.TaskID)
	}); err != nil {
		t.Fatal(err)
	}
	once()
	if n := notice(first.Metric); n.ID != failed.ID || n.TaskID != "" || len(mock.bodies) != before {
		t.Fatal("模型失败后重复请求或错误接收迟到的报告")
	}
}
