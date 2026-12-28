package feature

import (
	"context"
	"fmt"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	fxcontract "go_wp/internal/module/fx/contract"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	projectcontract "go_wp/internal/module/project/contract"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	purchaseservice "go_wp/internal/module/purchase/service"
	json "go_wp/pkg/jsonx"
	"time"

	"github.com/google/uuid"
	admindto "go_wp/internal/module/admin/dto"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	aicontract "go_wp/internal/module/ai/contract"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aiservice "go_wp/internal/module/ai/service"
	orderhttp "go_wp/internal/module/order/inbound/http"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
	"strings"
	"testing"
)

type businessAudit struct{ records []admindto.AuditLogRecord }

func (a *businessAudit) RecordAudit(_ context.Context, r admindto.AuditLogRecord) {
	a.records = append(a.records, r)
}

type businessFX struct{ fxcontract.Service }

func (businessFX) BaseCurrency(context.Context, string) (string, error) { return "CNY", nil }

type businessProjects struct{ projectcontract.ProjectReader }

func (businessProjects) ResolveProjectID(_ context.Context, id string) (string, error) {
	return id, nil
}

type businessScope struct {
	managerScope
	id, site string
}

func (b businessScope) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: b.id, Name: "工程"}}, nil
}

func (b businessScope) ListSites(ctx context.Context, pid string) ([]aicontract.WorkbenchSite, error) {
	if b.site == "" || pid != b.id {
		return nil, nil
	}
	return []aicontract.WorkbenchSite{{ID: b.site, ProjectID: pid, Name: "本站"}}, nil
}

func (b businessScope) GetSite(ctx context.Context, pid, id string) (*aicontract.WorkbenchSite, error) {
	if b.site == id && pid == b.id {
		return &aicontract.WorkbenchSite{ID: id, ProjectID: pid, Name: "本站"}, nil
	}
	return nil, nil
}

func TestWorkbenchBusinessConfirmation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid := uuid.NewString()
	site := uuid.NewString()
	support.SeedProjectRow(t, db, pid, "业务工程")
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	policy := func(ok bool, err error) {
		t.Helper()
		if !ok || err != nil {
			t.Fatalf("策略写入 %v", err)
		}
	}
	policy(e.AddPolicy("51", "/api/ai/chat", "POST", "ai:chat"))
	policy(e.AddPolicy("51", "/api/project/list", "GET", "project:list"))
	policy(e.AddPolicy("51", "/admin/discounts", "GET", "discount:list"))
	policy(e.AddPolicy("51", "/admin/discounts/save", "POST", "discount:save"))
	r := web.New(nil)
	view.InstallOnRouter(r)
	p := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
	m := aihttp.NewAIModule(aihttp.AIDeps{Platform: p, AdminStates: &handoffAdminState{active: map[uint64]bool{51: true}}, WorkbenchCtx: businessScope{id: pid, site: site}, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return mw.EnforceForUser(uid, path, method)
	}})
	m.Setup()
	audit := new(businessAudit)
	p.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware(), adminhttp.AuditMiddleware(audit), mw.HTTPIdempotencyMiddleware(m.OpenAPIIdem, false)).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
	svc := orderservice.NewService(orderservice.ServiceDeps{DB: db})
	(&orderhttp.OrderModule{Service: svc, Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
	inv := inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: p, Projects: businessProjects{}})
	inv.Setup()
	po := purchasehttp.NewPurchaseModule(purchasehttp.PurchaseDeps{Platform: p, Projects: businessProjects{}, Inventory: inv.Service})
	po.Service.Link(purchaseservice.PurchaseLinkDeps{FX: businessFX{}})
	po.Setup()
	mailhttp.NewMailModule(mailhttp.MailDeps{Platform: p}).Setup()
	analyticshttp.NewAnalyticsModule(analyticshttp.AnalyticsDeps{Platform: p, Projects: businessProjects{}, Pepper: "test"}).Setup()
	m.LinkOpenAPIRuntime(r, r.APIEntries()...)
	for _, path := range []string{"/api/sites/list", "/api/inventory/warehouse/list", "/api/inventory/stock/list", "/api/inventory/stock/alert", "/api/inventory/purchase/list", "/api/inventory/source/list", "/api/mail/account/list", "/api/mail/template/list", "/api/mail/segment/list", "/api/mail/campaign/list", "/admin/orders", "/api/analytics/summary"} {
		policy(e.AddPolicy("51", path, "GET", path))
	}
	for _, path := range []string{"/api/inventory/warehouse/create", "/api/inventory/warehouse/update", "/api/inventory/transfer/create", "/api/inventory/purchase/create", "/api/inventory/purchase/update", "/api/mail/campaign/save"} {
		policy(e.AddPolicy("51", path, "POST", path))
	}
	ctx := aiservice.WithOverview(context.Background(), 51, pid, "")
	run := func(t *testing.T, c context.Context, args string) aiservice.ToolRunResult {
		t.Helper()
		res, err := m.OpenAPITools.Run(c, 51, "call_api", args)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	const write = `{"method":"POST","path":"/api/v1/discounts/drafts","body":{"name":"首购九折","percentOff":10,"firstOrder":true}}`
	const read = `{"method":"GET","path":"/api/v1/discounts"}`
	for _, bad := range []context.Context{context.Background(), aiservice.WithOverview(ctx, 51, "", ""), aiservice.WithOverview(ctx, 51, pid, "a"), aiservice.WithOverview(ctx, 52, pid, ""), aiservice.WithToolExecutionMode(ctx, aiservice.ExecModeReadOnly)} {
		if res := run(t, bad, write); res.Status != aienums.ToolCallStatusForbidden {
			t.Fatalf("越权 %v", res)
		}
	}
	for _, bad := range []string{strings.Replace(write, "10,", "101,", 1), strings.Replace(write, "10,", `10,"status":1,`, 1), strings.Replace(write, "10,", `10,"projectId":"other",`, 1)} {
		if res := run(t, ctx, bad); res.ActionConfirm != nil || res.Status == aienums.ToolCallStatusOK {
			t.Fatalf("错误参数通过 %v", res)
		}
	}
	preview := func() string {
		t.Helper()
		res := run(t, aiservice.WithToolExecutionMode(ctx, aiservice.ExecModeFull), write)
		if res.ActionConfirm == nil || !strings.Contains(res.ActionConfirm.Summary, "首购九折") {
			t.Fatalf("未预演 %v", res)
		}
		return res.ActionConfirm.ActionID
	}
	uid := preview()
	if res := run(t, ctx, read); res.Status != aienums.ToolCallStatusOK || strings.Contains(res.Text, "首购九折") {
		t.Fatalf("预演写入 %v", res)
	}
	policy(e.RemovePolicy("51", "/admin/discounts/save", "POST", "discount:save"))
	if res, err := m.PendingActions.Confirm(ctx, 51, uid); err != nil || res == nil || res.StatusCode != 403 {
		t.Fatalf("撤权后写入 %v", res)
	}
	policy(e.AddPolicy("51", "/admin/discounts/save", "POST", "discount:save"))
	uid = preview()
	res, err := m.PendingActions.Confirm(ctx, 51, uid)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("确认结果 %v %v", res, err)
	}
	if _, err = m.PendingActions.Confirm(ctx, 51, uid); err == nil {
		t.Fatal("确认重放")
	}
	if len(audit.records) == 0 {
		t.Fatal("未记录代办写入审计")
	}
	latest := audit.records[len(audit.records)-1]
	if latest.OperatorID != 51 || latest.ProjectID != pid || latest.Path != "/api/v1/discounts/drafts" || latest.StatusCode != 200 || strings.Contains(latest.QuerySummary, "首购九折") {
		t.Fatalf("审计记录异常 %#v", latest)
	}
	rules, err := svc.ListDiscountRules(ctx, pid)
	if err != nil || len(rules) != 1 || len(rules[0].Conditions) != 1 || len(rules[0].Actions) != 1 || rules[0].Status != 0 || rules[0].Actions[0].Value != 10 || rules[0].Conditions[0].Kind != "first_order" {
		t.Fatalf("真实规则 %v %v", rules, err)
	}
	if out := run(t, ctx, read); out.Status != aienums.ToolCallStatusOK || !strings.Contains(out.Text, "首购九折") {
		t.Fatalf("无法读回 %v", out)
	}
	insert := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	commit := func(t *testing.T, c context.Context, path, body string) string {
		t.Helper()
		out := run(t, c, `{"method":"POST","path":"/api/v1/`+path+`","body":`+body+`}`)
		if out.ActionConfirm == nil {
			t.Fatalf("未预演 %s %v", path, out)
		}
		result, err := m.PendingActions.Confirm(c, 51, out.ActionConfirm.ActionID)
		if err != nil || result == nil || result.StatusCode != 200 {
			t.Fatalf("提交 %s %v %v", path, result, err)
		}
		var data struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if json.Unmarshal(result.Result, &data) != nil || data.Data.ID == "" {
			t.Fatalf("没有返回 ID %s", result.Result)
		}
		return data.Data.ID
	}
	get := func(t *testing.T, c context.Context, path, expect string) string {
		t.Helper()
		out := run(t, c, `{"method":"GET","path":"/api/v1/`+path+`"}`)
		if out.Status != aienums.ToolCallStatusOK || !strings.Contains(out.Text, expect) || strings.Contains(out.Text, "strictly-private") {
			t.Fatalf("读取 %s %v", path, out)
		}
		return out.Text
	}
	t.Run("折扣改名和过期预演", func(t *testing.T) {
		get(t, ctx, "discounts", `"enabled":false`)
		args := fmt.Sprintf(`{"id":"%s","name":"首单九折","expectedName":"首购九折"}`, rules[0].ID)
		stale := run(t, ctx, `{"method":"POST","path":"/api/v1/discounts/drafts/rename","body":`+args+`}`)
		commit(t, ctx, "discounts/drafts/rename", args)
		if stale.ActionConfirm == nil {
			t.Fatalf("改名预演失败 %v", stale)
		}
		updated, err := m.PendingActions.Confirm(ctx, 51, stale.ActionConfirm.ActionID)
		if err != nil || updated == nil || updated.StatusCode != 409 {
			t.Fatalf("过期修改未拦截 %v %v", updated, err)
		}
		get(t, ctx, "discounts", "首单九折")
	})
	t.Run("仓库库存和采购", func(t *testing.T) {
		if res := run(t, aiservice.WithToolExecutionMode(ctx, aiservice.ExecModeDraftOnly), `{"method":"POST","path":"/api/v1/inventory/warehouses","body":{"code":"A1","name":"上海仓"}}`); res.Status != aienums.ToolCallStatusForbidden {
			t.Fatal("草稿模式可建仓")
		}
		wh := commit(t, ctx, "inventory/warehouses", `{"code":"A1","name":"上海仓"}`)
		wh2 := commit(t, ctx, "inventory/warehouses", `{"code":"B1","name":"广州仓"}`)
		commit(t, ctx, "inventory/warehouses/rename", fmt.Sprintf(`{"name":"上海仓一号","expectedName":"上海仓","id":"%s"}`, wh))
		get(t, ctx, "inventory/warehouses", "上海仓一号")
		stock := uuid.NewString()
		insert(t, `INSERT INTO inventory_stocks (id,project_id,warehouse_id,sku_code,quantity,track_quantity,remark) VALUES (?,?,?,'STOCK1',12,true,'strictly-private')`, stock, pid, wh)
		get(t, ctx, "inventory/alerts", `"total":1`)
		get(t, ctx, "inventory/stocks", stock)
		transfer := commit(t, ctx, "inventory/transfers", fmt.Sprintf(`{"fromWarehouseId":"%s","toWarehouseId":"%s","stockId":"%s","quantity":4}`, wh, wh2, stock))
		var status string
		if err := db.Table("inventory_transfers").Where("id = ?", transfer).Select("status").Scan(&status).Error; err != nil || status != "requested" {
			t.Fatalf("调拨状态 %s %v", status, err)
		}
		get(t, ctx, "inventory/stocks", `"available":12`)
		source := uuid.NewString()
		insert(t, `INSERT INTO inventory_sources (id,project_id,code,name,contact_phone) VALUES (?,?,'SRC','测试供应商','strictly-private')`, source, pid)
		get(t, ctx, "purchase/sources", source)
		body := fmt.Sprintf(`{"sourceId":"%s","warehouseId":"%s","code":"PO-001","skuCode":"STOCK1","quantity":10,"unitPrice":"3.97","currency":"CNY"}`, source, wh)
		poID := commit(t, ctx, "purchase/drafts", body)
		get(t, ctx, "purchase", `"status":"draft"`)
		commit(t, ctx, "purchase/drafts/remark", fmt.Sprintf(`{"id":"%s","expectedRemark":"","remark":"下周到货"}`, poID))
		get(t, ctx, "purchase", "下周到货")
		get(t, ctx, "inventory/stocks", `"available":12`)
	})
	t.Run("全局邮件草稿不外发", func(t *testing.T) {
		global := aiservice.WithOverview(ctx, 51, "", "")
		if out := run(t, ctx, `{"method":"GET","path":"/api/v1/mail/options"}`); out.Status != aienums.ToolCallStatusForbidden {
			t.Fatal("工程放行全局邮件")
		}
		get(t, global, "mail/options", `"accountsTotal":0`)
		get(t, global, "mail/options", `"accounts":[]`)
		insert(t, `INSERT INTO mail_accounts(id,name,purpose,from_email) VALUES(9911,'营销账号','marketing','strictly-private@example.com')`)
		insert(t, `INSERT INTO mail_templates(id,template_key,name,subject,body_html) VALUES(9912,'weekly-test','营销模板','周报','strictly-private')`)
		insert(t, `INSERT INTO mail_segments(id,name,condition_json) VALUES(9913,'分群','{}'::jsonb)`)
		get(t, global, "mail/options", "9911")
		policy(e.RemovePolicy("51", "/api/mail/template/list", "GET", "/api/mail/template/list"))
		if r := run(t, global, `{"method":"GET","path":"/api/v1/mail/options"}`); r.Status != aienums.ToolCallStatusForbidden {
			t.Fatalf("撤权后仍能读取候选 %v", r)
		}
		policy(e.AddPolicy("51", "/api/mail/template/list", "GET", "/api/mail/template/list"))
		id := commit(t, global, "mail/drafts", `{"accountId":9911,"templateId":9912,"segmentId":9913,"name":"周报","subject":"本周快讯"}`)
		get(t, global, "mail/campaigns", "本周快讯")
		commit(t, global, "mail/drafts/subject", `{"id":`+id+`,"expectedSubject":"本周快讯","subject":"本周精选"}`)
		get(t, global, "mail/campaigns", "本周精选")
		var count int64
		if err := db.Table("mail_campaigns").Where("id = ? AND status = 'draft' AND scheduled_at IS NULL AND sent_count = 0", id).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("邮件意外排期或发送 %d %v", count, err)
		}
	})
	t.Run("跨模块分析", func(t *testing.T) {
		second := uuid.NewString()
		insert(t, `INSERT INTO sites (id,project_id,code,name,status,is_default) VALUES (?,?,'A','本站','active',true),(?,?,'B','其他站','active',false)`, site, pid, second, pid)
		now := time.Now().UTC().AddDate(0, 0, -1)
		for n, sid := range []string{site, second, second} {
			insert(t, `INSERT INTO orders (project_id,source_site_id,order_no,status,total,attribution,create_time,update_time) VALUES (?,?,?,'paid',1250,'{}',?,?)`, pid, sid, fmt.Sprintf("ORD-BIZ-%d", n), now, now)
			insert(t, `INSERT INTO page_views (project_id,site_id,path,visitor_hash,viewed_at) VALUES (?,?, '/strictly-private',?,?)`, pid, sid, fmt.Sprintf("visitor-%d", n), now)
		}
		analyze := func(c context.Context) string {
			t.Helper()
			result, err := m.OpenAPITools.Run(c, 51, "business_analysis", `{"days":3}`)
			if err != nil || result.Status != aienums.ToolCallStatusOK || strings.Contains(result.Text, "strictly-private") {
				t.Fatalf("分析 %v %v", err, result)
			}
			return result.Text
		}
		siteCtx := aiservice.WithOverview(ctx, 51, pid, site)
		if raw := analyze(siteCtx); !strings.Contains(raw, `"orders":1`) || !strings.Contains(raw, `"views":1`) || !strings.Contains(raw, `"netSalesCents":1250`) || strings.Contains(raw, `"orders":3`) {
			t.Fatalf("跨站 %s", raw)
		}
		if raw := analyze(ctx); !strings.Contains(raw, `"orders":3`) || !strings.Contains(raw, `"views":3`) || !strings.Contains(raw, `"netSalesCents":3750`) {
			t.Fatalf("工程 %s", raw)
		}
		policy(e.RemovePolicy("51", "/admin/orders", "GET", "/admin/orders"))
		if raw := analyze(ctx); strings.Contains(raw, `"orders":`) || !strings.Contains(raw, `"views":3`) {
			t.Fatalf("撤权后 %s", raw)
		}
	})
}
