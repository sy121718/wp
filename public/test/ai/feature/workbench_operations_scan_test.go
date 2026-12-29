package feature

import (
	"context"
	projectservice "go_wp/internal/module/project/service"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/http"
	aiservice "go_wp/internal/module/ai/service"
	analyticshttp "go_wp/internal/module/analytics/http"
	inventoryhttp "go_wp/internal/module/inventory/http"
	orderhttp "go_wp/internal/module/order/http"
	orderservice "go_wp/internal/module/order/service"
	producthttp "go_wp/internal/module/product/http"
	projectdto "go_wp/internal/module/project/dto"
	seohttp "go_wp/internal/module/seo/http"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 每笔订单另写一条不同访客的浏览记录。该日归属按 UTC 确定，客户标记不能进入经营面板。
func seedOperationSales(t *testing.T, db *gorm.DB, projectID, siteID string, daysAgo, amount, orders int) {
	t.Helper()
	when := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -daysAgo)
	var site any
	if siteID != "" {
		site = siteID
	}
	for i := 0; i < orders; i++ {
		id := uuid.NewString()
		if err := db.Exec(`INSERT INTO orders(project_id,source_site_id,order_no,status,total,attribution,create_time,update_time) VALUES (?,?,?,'paid',?,'{}',?,?)`, projectID, site, id, amount, when, when).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO page_views(project_id,site_id,path,visitor_hash,viewed_at) VALUES (?,?,'/strictly-private',?,?)`, projectID, site, id, when).Error; err != nil {
			t.Fatal(err)
		}
	}
}

type operationTestScope struct{ businessScope }

func (s operationTestScope) ListSites(context.Context, string) ([]aicontract.WorkbenchSite, error) {
	return []aicontract.WorkbenchSite{{ID: s.site, ProjectID: s.id, Name: "本站"}}, nil
}

func TestWorkbenchOperationsScan(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid, sid, other, wh := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "经营工程")
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	policy := func(ok bool, err error) {
		t.Helper()
		if !ok || err != nil {
			t.Fatalf("配置角色失败 %v", err)
		}
	}
	for _, path := range []string{"/api/project/list", "/admin/sites", "/admin/orders", "/api/analytics/summary", "/api/inventory/stock/alert", "/admin/products"} {
		policy(e.AddPolicy("51", path, "GET", path))
	}
	policy(e.AddPolicy("51", "/api/ai/chat", "POST", "ai:chat"))
	policy(e.AddPolicy("51", "/api/seo/audit", "POST", "/api/seo/audit"))
	r := web.New(nil)
	view.InstallOnRouter(r)
	moduleSettings := projectservice.NewService(db)
	p := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
	m := aihttp.NewAIModule(aihttp.AIDeps{Platform: p, AdminStates: &handoffAdminState{active: map[uint64]bool{51: true}}, WorkbenchCtx: operationTestScope{businessScope{id: pid, site: sid}}, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return mw.EnforceForUser(uid, path, method)
	}})
	m.Setup()
	p.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware()).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
	(&orderhttp.OrderModule{Service: orderservice.NewService(orderservice.ServiceDeps{DB: db}), Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
	analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsDeps{Platform: p, Projects: businessProjects{}, Pepper: "test"}).Setup()
	inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: p, Projects: businessProjects{}, ModuleSettings: moduleSettings}).Setup()
	seo := seohttp.NewSeoModule(seohttp.SeoDeps{Platform: p, Projects: handoffProjectStub{rows: []projectdto.ProjectResp{{ID: pid}}}})
	seo.Setup()
	producthttp.NewProductModule(producthttp.ProductDeps{Platform: p, Projects: businessProjects{}, ModuleSettings: moduleSettings, MasterData: handoffChangesStub{}}).Setup()
	m.LinkOpenAPIRuntime(r, r.APIEntries()...)
	insert := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	insert(`INSERT INTO sites(id,project_id,code,name,status,is_default) VALUES (?,?,'A','本站','active',true),(?,?,'B','其他站','active',false)`, sid, pid, other, pid)
	scan := func(site string) map[string]aiservice.OperationRow {
		t.Helper()
		out, err := m.OpenAPITools.Operations(t.Context(), 51, &aidto.ManagerScope{ProjectID: pid, SiteID: site}, false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(out)
		if err != nil || strings.Contains(string(raw), "strictly-private") {
			t.Fatal("原始业务内容泄漏或面板无法读取", err)
		}
		rows := map[string]aiservice.OperationRow{}
		for _, r := range out.Rows {
			rows[r.Signal.Metric] = r
		}
		if len(rows) != 9 {
			t.Fatalf("指标不完整 %v", rows)
		}
		return rows
	}
	for _, r := range scan("") {
		if r.Signal.Status != "empty" || r.Signal.Advice == "" || r.CanStart || r.Signal.HasValue {
			t.Fatalf("空工程不得按零或异常处理 %+v", r.Signal)
		}
	}
	seedOperationSales(t, db, pid, sid, 8, 1200, 5)
	seedOperationSales(t, db, pid, sid, 1, 1200, 1)
	seedOperationSales(t, db, pid, other, 1, 20000, 1)
	seedOperationSales(t, db, pid, sid, 0, 20000, 1)
	insert(`INSERT INTO seo_index_snapshots(project_id,report_date,indexed,not_indexed,total,reason_sum) VALUES (?,CURRENT_DATE-1,7,3,10,3)`, pid)
	insert(`INSERT INTO seo_crawl_runs(project_id,start_url,status,max_pages,max_depth,started_at) VALUES (?,'https://public.example.org/strictly-private','running',1,0,NOW()-interval '2 hours')`, pid)
	insert(`INSERT INTO products(project_id,name,slug) VALUES (?,'strictly-private','draft-1')`, pid)
	insert(`INSERT INTO inventory_warehouses(id,project_id,code,name) VALUES (?,?,'WH','备货仓')`, wh, pid)
	insert(`INSERT INTO inventory_stocks(project_id,warehouse_id,sku_code,quantity,reserved_quantity,track_quantity,remark)
		VALUES (?,?,'A',0,0,true,'strictly-private'),(?,?,'B',4,4,true,''),(?,?,'C',0,0,false,'')`, pid, wh, pid, wh, pid, wh)
	rows := scan("")
	// 诊断和后台面板都只读，只有后台任务回收过期抓取。
	var state string
	if err := db.Table("seo_crawl_runs").Where("project_id = ?", pid).Select("status").Scan(&state).Error; err != nil || state != "running" {
		t.Fatalf("只读审计改变抓取状态 %q %v", state, err)
	}
	if panel, err := seo.Service.CrawlPanel(t.Context(), pid, 0); err != nil || panel.SelectedRun.Status != "running" {
		t.Fatalf("只读面板改变抓取状态 %+v %v", panel, err)
	}
	seo.Service.ResumeRunningJobs(t.Context())
	if panel, err := seo.Service.CrawlPanel(t.Context(), pid, 0); err != nil || panel.SelectedRun.Status != "failed" {
		t.Fatalf("后台未清理过期抓取 %+v %v", panel, err)
	}
	for metric, value := range map[string]int64{"netSalesCents": 21200, "orders": 2, "paidOrders": 2, "views": 2, "visitors": 2, "outOfStock": 1, "lowStock": 1, "draftProducts": 1, "notIndexed": 3} {
		if s := rows[metric].Signal; !s.HasValue || s.Status != "success" || s.Value != value {
			t.Fatalf("工程指标 %s 实际 %+v", metric, s)
		}
	}
	if !rows["outOfStock"].CanStart || rows["outOfStock"].Signal.Sample != 2 || rows["notIndexed"].Signal.Sample != 10 {
		t.Fatal("样本或风险不正确")
	}
	site := scan(sid)
	if s := site["netSalesCents"]; s.Signal.Value != 1200 || s.Signal.Previous != 6000 || s.Signal.Percent != -80 || !s.CanStart || site["views"].Signal.Value != 1 {
		t.Fatal("站点订单或流量范围错误", s)
	}
	for _, metric := range []string{"draftProducts", "outOfStock", "lowStock", "notIndexed"} {
		if row := site[metric]; row.Signal.Status != "skipped" || row.Signal.HasValue || row.CanStart {
			t.Fatal("站点越权", metric)
		}
	}
	t.Run("ReviewTool", func(t *testing.T) {
		testOperationReviewTool(t, m.OpenAPITools, pid, sid, func(qty int) {
			insert(`UPDATE inventory_stocks SET quantity=? WHERE project_id=? AND sku_code='A'`, qty, pid)
		}, func(allow bool) {
			if allow {
				policy(e.AddPolicy("51", "/api/inventory/stock/alert", "GET", "/api/inventory/stock/alert"))
			} else {
				policy(e.RemovePolicy("51", "/api/inventory/stock/alert", "GET", "/api/inventory/stock/alert"))
			}
		})
	})
	policy(e.RemovePolicy("51", "/api/inventory/stock/alert", "GET", "/api/inventory/stock/alert"))
	policy(e.RemovePolicy("51", "/admin/orders", "GET", "/admin/orders"))
	rows = scan("")
	for _, metric := range []string{"netSalesCents", "orders", "paidOrders", "lowStock", "outOfStock"} {
		if row := rows[metric]; row.Signal.Status != "forbidden" || row.Signal.HasValue || row.CanStart {
			t.Fatal("撤权后未失效", metric, row)
		}
	}
	if rows["views"].Signal.Value != 2 {
		t.Fatal("单一来源撤权影响其他可读项")
	}
}

func testOperationReviewTool(t *testing.T, p *aiservice.OpenAPIToolProvider, pid, sid string, stock func(int), grant func(bool)) {
	const lesson = "复查补货周期"
	const key = "my_review_outOfStock"
	q := aidto.ManagerScope{ProjectID: pid}
	record := aidto.ManagerRecord{ManagerScope: q}
	action := func(verb, note string) {
		t.Helper()
		if err := p.WriteOperation(t.Context(), 51, &aidto.OperationWriteReq{ManagerRecord: record, Action: verb, Metric: "outOfStock", Note: note}); err != nil {
			t.Fatal(verb, err)
		}
		if verb == "start" || verb == "reopen" {
			rows, err := p.Operations(t.Context(), 51, &q, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows.Rows {
				if row.Signal.Metric == "outOfStock" && row.Action != nil {
					record.ID, record.Version = row.Action.ID, row.Action.Version
					return
				}
			}
			t.Fatal("未找到当前行动")
		}
		record.Version++
	}
	tool := func(state string) int64 {
		t.Helper()
		panel, err := p.ToolManager(t.Context(), 51, q)
		if err != nil {
			t.Fatal(err)
		}
		if state == "" {
			if len(panel.Tools) > 0 || panel.Pending != 0 {
				t.Fatalf("无有效经验或权限时出现提议 %+v", panel)
			}
			return 0
		}
		if len(panel.Tools) != 1 || panel.Tools[0].ToolKey != key || panel.Tools[0].Metric != "outOfStock" || panel.Tools[0].State != state || panel.Tools[0].Lesson != lesson || (panel.Pending == 1) != (state == "suggested") {
			t.Fatalf("预期 %s，实际 %+v", state, panel)
		}
		return panel.Tools[0].Version
	}
	decide := func(state, verb string) {
		t.Helper()
		if err := p.DecideTool(t.Context(), 51, &aidto.ToolDecisionReq{ManagerScope: q, ToolKey: key, Version: tool(state), Action: verb}); err != nil {
			t.Fatal(err)
		}
	}
	run := func(site, args string, status aienums.ToolCallStatus, experience bool) {
		t.Helper()
		ctx := aiservice.WithOverview(t.Context(), 51, pid, site)
		res, err := p.Run(ctx, 51, key, args)
		if err != nil || res.Status != status || strings.Contains(res.Text, lesson) != experience || strings.Contains(res.Text, "strictly-private") || strings.Contains(res.Text, "lowStock") || status == aienums.ToolCallStatusOK && !strings.Contains(res.Text, `"metric":"outOfStock"`) {
			t.Fatalf("复查工具结果与范围不符 %+v %v", res, err)
		}
	}
	action("start", "")
	action("handled", "strictly-private")
	stock(4)
	action("recheck", "")
	tool("")
	action("learn", lesson)
	first := tool("suggested")
	run("", "{}", aienums.ToolCallStatusForbidden, false)
	decide("suggested", "enable")
	run("", `{"projectId":"other"}`, aienums.ToolCallStatusArgsError, false)
	run(sid, "{}", aienums.ToolCallStatusForbidden, false)
	run("", "{}", aienums.ToolCallStatusOK, true)
	grant(false)
	run("", "{}", aienums.ToolCallStatusForbidden, false)
	tool("")
	grant(true)
	stock(0)
	run("", "{}", aienums.ToolCallStatusOK, false)
	tool("enabled")
	stock(4)
	run("", "{}", aienums.ToolCallStatusOK, true)
	decide("enabled", "disable")
	run("", "{}", aienums.ToolCallStatusForbidden, false)
	decide("disabled", "enable")
	action("forget", "")
	tool("")
	run("", "{}", aienums.ToolCallStatusForbidden, false)
	action("learn", lesson)
	if err := p.DecideTool(t.Context(), 51, &aidto.ToolDecisionReq{ManagerScope: q, ToolKey: key, Version: first, Action: "enable"}); err == nil {
		t.Fatal("旧提议不应能启用新工具")
	}
	decide("suggested", "enable")
	stock(0)
	action("recheck", "")
	tool("")
	run("", "{}", aienums.ToolCallStatusForbidden, false)
	stock(4)
	action("recheck", "")
	tool("")
	action("learn", lesson)
	decide("suggested", "enable")
	stock(0)
	action("reopen", "")
	tool("")
	run("", "{}", aienums.ToolCallStatusForbidden, false)
}
