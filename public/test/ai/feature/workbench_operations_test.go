package feature

import (
	"context"
	"fmt"
	projectservice "go_wp/internal/module/project/service"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aihttp "go_wp/internal/module/ai/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	inventoryhttp "go_wp/internal/module/inventory/http"
	orderhttp "go_wp/internal/module/order/http"
	orderservice "go_wp/internal/module/order/service"
	producthttp "go_wp/internal/module/product/http"
	purchasehttp "go_wp/internal/module/purchase/http"
	seohttp "go_wp/internal/module/seo/http"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/rls"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

// 记录真实供应商协议，确保方案与定时巡检没有开放额外工具。
type operationTransport struct {
	fakeProtocol bool
	bodies       []string
	fail         bool
}

func (o *operationTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if err = r.Body.Close(); err != nil {
		return nil, err
	}
	o.bodies = append(o.bodies, string(data))
	if o.fail {
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"bad-request"}}`))}, nil
	}
	body := "data: " + `{"choices":[{"delta":{"content":"请先核对订单渠道"},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
	if o.fakeProtocol {
		body = strings.Replace(body, "请先核对订单渠道", "<｜｜DSML｜｜ calls><invoke name='knowledge_search'>", 1)
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestWorkbenchOperationsLifecycle(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	pid, sid := uuid.NewString(), uuid.NewString()
	support.SeedProjectRow(t, db, pid, "经营复查")
	if err := db.Exec(`INSERT INTO sites(id,project_id,code,name,status,is_default) VALUES (?,?,'A','本站','active',true)`, sid, pid).Error; err != nil {
		t.Fatal(err)
	}
	seedOperationSales(t, db, pid, sid, 8, 500, 12)
	seedOperationSales(t, db, pid, sid, 1, 500, 2)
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
	for _, actor := range []string{"51", "52"} {
		for _, path := range []string{"/api/project/list", "/admin/sites", "/admin/orders", "/admin/discounts", "/admin/ai/sessions", "/api/ai/session/get", "/api/ai/session/events"} {
			policy(e.AddPolicy(actor, path, "GET", path))
		}
		policy(e.AddPolicy(actor, "/api/ai/chat", "POST", "ai:chat"))
		policy(e.AddPolicy(actor, "/admin/discounts/save", "POST", "discount:save"))
	}
	uid := int64(51)
	view.SetAdminPort(view.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		ok, err := mw.EnforceForUser(uid, path, method)
		return ok && err == nil
	}})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) {
		if strings.HasPrefix(c.Request().URL.Path, "/admin/") {
			c.Set("user_id", uid)
			view.AttachScope(c)
		}
		c.Next()
	})
	moduleSettings := projectservice.NewService(db)
	p := &platform.Platform{DB: db, Router: r, API: r.Group("/api"), AdminPages: r.Group("/admin")}
	states := &handoffAdminState{active: map[uint64]bool{51: true, 52: true}}
	m := aihttp.NewAIModule(aihttp.AIDeps{Platform: p, Secret: testCipherSecret, AdminStates: states, WorkbenchCtx: operationTestScope{businessScope{id: pid, site: sid}}, CanAccess: func(_ context.Context, uid int64, path, method string) (bool, error) {
		return mw.EnforceForUser(uid, path, method)
	}})
	m.Setup()
	p.OpenAPI = r.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(m.Tokens)), mw.CasbinMiddleware(), mw.HTTPIdempotencyMiddleware(m.OpenAPIIdem, false)).WithMeta(mw.RouteAuthzMetaKey, mw.AuthzTarget{}).JSON()
	svc := orderservice.NewService(orderservice.ServiceDeps{DB: db})
	(&orderhttp.OrderModule{Service: svc, Deps: orderhttp.OrderDeps{Platform: p}}).Setup()
	inv := inventoryhttp.NewInventoryModule(inventoryhttp.InventoryDeps{Platform: p, Projects: businessProjects{}, ModuleSettings: moduleSettings})
	inv.Setup()
	po := purchasehttp.NewPurchaseModule(purchasehttp.PurchaseDeps{Platform: p, Projects: businessProjects{}, ModuleSettings: moduleSettings, Inventory: inv.Service, FX: businessFX{}})
	po.Setup()
	producthttp.NewProductModule(producthttp.ProductDeps{Platform: p, Projects: businessProjects{}, ModuleSettings: moduleSettings, MasterData: handoffChangesStub{}}).Setup()
	seohttp.NewSeoModule(seohttp.SeoDeps{Platform: p, Projects: businessProjects{}}).Setup()
	m.LinkOpenAPIRuntime(r, r.APIEntries()...)
	if err = r.Group("/admin/ai/workbench/manage").BindViews(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	prepareManagerModel(t, ctx, m.Service)
	post := func(path, kind, text string, status int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/admin/ai/"+path, strings.NewReader(text))
		req.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("操作 %s 返回 %d，期望 %d", path, w.Code, status)
		}
		if strings.HasSuffix(path, "/operation") && w.Header().Get("X-UI-Action") != "1" {
			t.Fatal("操作协议错误")
		}
		return w.Body.String()
	}
	metric := "orders"
	write := func(action, site, id string, v int64, note string, status int) {
		t.Helper()
		data := url.Values{"projectId": {pid}, "siteId": {site}, "metric": {metric}, "action": {action}, "id": {id}, "version": {strconv.FormatInt(v, 10)}, "note": {note}}
		post("workbench/manage/operation", "application/x-www-form-urlencoded", data.Encode(), status)
	}
	load := func(site, key string) aiservice.OperationRow {
		t.Helper()
		panel, err := m.OpenAPITools.Operations(ctx, uid, &aidto.ManagerScope{ProjectID: pid, SiteID: site}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range panel.Rows {
			if row.Signal.Metric == key {
				return row
			}
		}
		t.Fatalf("缺少指标 %s", key)
		return aiservice.OperationRow{}
	}
	if !load("", metric).CanStart {
		t.Fatal("未发现订单下滑")
	}
	write("start", "", "", 0, "", 200)
	write("start", "", "", 0, "", 409)
	first := load("", metric)
	if first.Action == nil || len(first.PreviewKinds) != 1 || first.PreviewKinds[0] != "discount" || first.Action.Baseline.Value != 2 || first.Action.Baseline.Previous != 12 {
		t.Fatal("基线或预演资格异常")
	}
	id := first.Action.ID
	if load(sid, metric).Action != nil {
		t.Fatal("站点读到工程行动")
	}
	write("handled", sid, id, 1, "站点已核查", 409)
	write("start", sid, "", 0, "", 200)
	local := load(sid, metric)
	if local.Action == nil || len(local.PreviewKinds) != 0 || !local.CanAssist {
		t.Fatal("站点行动应当仅可获取方案")
	}
	write("handled", sid, local.Action.ID, 1, "已人工核查订单渠道", 200)
	if human := load(sid, metric); human.Action.HandledBy != "manual" || human.HasExecuted {
		t.Fatal("人工处理不能充当代执行")
	}
	uid = 52
	if load("", metric).Action != nil {
		t.Fatal("跨账号读取")
	}
	write("handled", "", id, 1, "伪造处理", 409)
	uid = 51
	stream := func(req aidto.WorkbenchStreamReq) string {
		t.Helper()
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return post("workbench/stream", "application/json", string(raw), 200)
	}
	plan := new(operationTransport)
	m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: plan}})
	in := aidto.WorkbenchStreamReq{ProjectID: pid, OperationID: id, OperationMode: "plan", OperationVersion: 1, Input: "核查订单下降原因", ProviderKey: "native-gateway", Model: "native-model", ExecutionMode: "confirm"}
	text := stream(in)
	if len(plan.bodies) != 1 || !strings.Contains(plan.bodies[0], "operation_evidence") || strings.Contains(plan.bodies[0], `"tools":`) || !strings.Contains(text, "请先核对订单渠道") {
		t.Fatalf("方案请求异常，模型次数 %d", len(plan.bodies))
	}
	if len(load("", metric).Action.Contributors) != 0 {
		t.Fatal("通用助手被归给专家")
	}
	for _, expert := range []string{"security", "fake"} {
		in.OperationExpert = expert
		stream(in)
	}
	if len(plan.bodies) != 1 {
		t.Fatal("使用了不支持的方案角色")
	}
	for _, expert := range []string{"analyst", "analyst", "marketing"} {
		in.OperationExpert = expert
		answer := stream(in)
		if !strings.Contains(answer, `"kind":"done"`) || !strings.Contains(answer, `"kind":"role_match"`) || !strings.Contains(answer, `"base":"`+expert+`"`) || strings.Contains(plan.bodies[len(plan.bodies)-1], `"tools":`) {
			t.Fatalf("专家方案失败 %.500s", answer)
		}
	}
	plans := load("", metric).Action.Contributors
	if len(plan.bodies) != 4 || !strings.Contains(plan.bodies[1], "经营分析师") || !strings.Contains(plan.bodies[3], "营销顾问") || len(plans) != 2 || plans[0].Expert != "analyst" || plans[1].Expert != "marketing" {
		t.Fatalf("专家未实际参与或重复统计，模型请求 %d，专家记录 %v", len(plan.bodies), load("", metric).Action.Contributors)
	}
	for _, saved := range plans {
		turns, err := m.TaskService.TaskTurns(ctx, uid, saved.TaskID, m.Sessions)
		if err != nil || turns.Task.Status != "completed" || turns.Task.Usage.ModelRounds != 1 || !strings.Contains(string(turns.Task.SourceContext), `"expert"`) || !strings.Contains(string(turns.Task.SourceContext), saved.Expert) {
			t.Fatal("专家方案未绑定到对应的成功任务", err)
		}
	}
	plan.fail = true
	in.OperationExpert = "quality"
	if answer := stream(in); !strings.Contains(answer, `"kind":"error"`) || !slices.Equal(load("", metric).Action.Contributors, plans) {
		t.Fatalf("失败请求不应增加贡献 %.500s", answer)
	}
	plan.fail = false
	plan.fakeProtocol = true
	beforeCalls := len(plan.bodies)
	if answer := stream(in); !strings.Contains(answer, `"kind":"error"`) || strings.Contains(answer, "DSML") || len(plan.bodies) != beforeCalls+1 || !slices.Equal(load("", metric).Action.Contributors, plans) {
		t.Fatal("伪协议不能重试或记录为有效方案", answer)
	}
	plan.fakeProtocol = false
	in.OperationExpert = ""
	in.OperationMode = "preview"
	in.Input, in.ProviderKey, in.Model = "", "", ""
	in.OperationKind = "discount"
	in.OperationBody = `{"name":"首购九折","percentOff":10,"firstOrder":true}`
	mock := &reuseTransport{name: "call_api", args: "{}"}
	m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: mock}})
	for _, change := range []func(*aidto.WorkbenchStreamReq){
		func(q *aidto.WorkbenchStreamReq) { q.ExecutionMode = "full" },
		func(q *aidto.WorkbenchStreamReq) { q.OperationExpert = "quality" },
		func(q *aidto.WorkbenchStreamReq) { q.Input = "同时启用折扣" },
		func(q *aidto.WorkbenchStreamReq) { q.Model = "native-model" },
		func(q *aidto.WorkbenchStreamReq) { q.ProviderKey = "native-gateway" },
		func(q *aidto.WorkbenchStreamReq) { q.ReasoningEffort = "high" },
		func(q *aidto.WorkbenchStreamReq) { q.AssistMode = "team" },
		func(q *aidto.WorkbenchStreamReq) { q.OperationKind = "purchase" },
		func(q *aidto.WorkbenchStreamReq) { q.OperationBody = "" },
		func(q *aidto.WorkbenchStreamReq) { q.OperationMode = "plan" },
		func(q *aidto.WorkbenchStreamReq) { q.OperationVersion++ },
		func(q *aidto.WorkbenchStreamReq) { q.SiteID = sid },
		func(q *aidto.WorkbenchStreamReq) { q.SiteID = sid; q.OperationID = local.Action.ID },
		func(q *aidto.WorkbenchStreamReq) { q.Workflow = "operations" },
	} {
		bad := in
		change(&bad)
		stream(bad)
	}
	if mock.calls != 0 {
		t.Fatal("无权限或混用其他模式仍请求了模型")
	}
	if len(load("", metric).Pending) != 0 {
		t.Fatal("无效表单产生预演卡")
	}
	text = stream(in)
	preview := load("", metric)
	if mock.calls != 0 || len(preview.Pending) != 1 || preview.CanHandle || len(preview.PreviewKinds) != 0 || !strings.Contains(text, preview.Pending[0].ID) {
		t.Fatalf("待确认卡未与行动绑定，模型调用 %d，卡片 %d", mock.calls, len(preview.Pending))
	}
	verifyPreview := func(taskID, wire string) {
		t.Helper()
		turns, err := m.TaskService.TaskTurns(ctx, 51, taskID, m.Sessions)
		if err != nil || turns.Task.Usage.ModelRounds != 0 || turns.Task.Usage.ToolCalls != 1 || len(turns.PendingActions) != 1 || !strings.Contains(wire, `"kind":"done"`) || strings.Count(wire, `"kind":"action_confirm"`) != 1 {
			t.Fatalf("预演任务缺失、收费或跳过确认 %+v %v %.600s", turns, err, wire)
		}
	}
	card := preview.Pending[0]
	verifyPreview(card.TaskID, text)
	write("handled", "", id, 1, "抢先处理", 409)
	stream(in)
	if mock.calls != 0 {
		t.Fatal("重复预演仍调用模型")
	}
	if rules, err := svc.ListDiscountRules(ctx, pid); err != nil || len(rules) != 0 {
		t.Fatal("预演产生真实写入", err)
	}
	confirm := "actions/" + card.ID + "/confirm"
	task, err := m.TaskService.Get(ctx, uid, card.TaskID)
	if err != nil || task.SessionID == 0 {
		t.Fatal("未绑定独立会话", err)
	}
	if _, err := m.Sessions.GetSession(ctx, task.SessionID, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Sessions.AppendEvent(ctx, aidto.AppendEventReq{UserID: uid, SessionID: task.SessionID, Kind: "user", Content: "普通追加"}); err == nil {
		t.Fatal("通用入口不应追加行动会话")
	}

	policy(e.RemovePolicy("51", "/admin/orders", "GET", "/admin/orders"))
	post(confirm, "application/json", "{}", 403)
	if _, err := m.TaskService.TaskTurns(ctx, uid, plans[0].TaskID, m.Sessions); err == nil {
		t.Fatal("撤权后仍能回看专家方案")
	}
	if _, err := m.Sessions.GetSession(ctx, task.SessionID, uid); err == nil {
		t.Fatal("撤权后可从通用会话读取预演内容")
	}
	if _, err := m.Sessions.ExportSession(ctx, task.SessionID, uid, nil, 0); err == nil {
		t.Fatal("撤权后仍能导出预演会话")
	}
	if _, _, err := m.Sessions.ListEvents(ctx, task.SessionID, 1, 100, uid); err == nil {
		t.Fatal("撤权后仍能读预演事件")
	}

	if row := load("", metric); row.Action != nil || len(row.Pending) != 0 {
		t.Fatal("撤权后泄漏历史行动")
	}
	if _, err := m.TaskService.TaskTurns(ctx, 51, card.TaskID, m.Sessions); err == nil {
		t.Fatal("撤权后仍能读绑定会话")
	}
	policy(e.AddPolicy("51", "/admin/orders", "GET", "/admin/orders"))
	turns, err := m.TaskService.TaskTurns(ctx, 51, card.TaskID, m.Sessions)
	if err != nil || turns.CanSend || len(turns.PendingActions) != 1 {
		t.Fatal("恢复确认卡失败", err)
	}
	post(confirm, "application/json", "{}", 200)
	post(confirm, "application/json", "{}", 409)
	if rules, err := svc.ListDiscountRules(ctx, pid); err != nil || len(rules) != 1 || rules[0].Status != 0 || rules[0].Actions[0].Value != 10 {
		t.Fatal("确认未恰好创建一个停用规则", err)
	}
	if row := load("", metric); !row.HasExecuted || len(row.PreviewKinds) != 0 || !row.CanHandle {
		t.Fatal("真实执行状态未被采用")
	}
	write("handled", "", id, 1, "", 200)
	write("handled", "", id, 1, "", 409)
	handled := load("", metric)
	if handled.Action.HandledBy != "assistant" || handled.CanRecheck || handled.Action.Reason != "waiting" {
		t.Fatal("处理来源错误或未等待完整观测期")
	}
	write("recheck", "", id, 2, "", 409)
	base := first.Action.Baseline
	today := time.Now().UTC().Truncate(24 * time.Hour)
	base.From, base.To = today.AddDate(0, 0, -16).Format(time.DateOnly), today.AddDate(0, 0, -10).Format(time.DateOnly)
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = rls.InProjectScope(ctx, db, pid, func(tx *gorm.DB) error {
		return tx.Model(&aimodel.Operation{}).Where("id=?", id).Updates(map[string]any{"baseline": string(raw), "handled_at": today.AddDate(0, 0, -9)}).Error
	}); err != nil {
		t.Fatal(err)
	}
	seedOperationSales(t, db, pid, sid, 2, 500, 5)
	write("recheck", "", id, 2, "", 200)
	reviewed := load("", metric)
	if !reviewed.CanLearn || reviewed.Action.Comparison != "improved" || reviewed.Action.Latest.Value != 7 || reviewed.Action.Learned {
		t.Fatal("复查比较或经验默认值错误")
	}
	checkExperts := func(owner int64, site string, included bool) {
		t.Helper()
		panel, err := m.OpenAPITools.Operations(ctx, owner, &aidto.ManagerScope{ProjectID: pid, SiteID: site}, false)
		if err != nil {
			t.Fatal(err)
		}
		var want []aiservice.OperationContribution
		if included {
			want = []aiservice.OperationContribution{{Expert: "analyst", Improved: 1}, {Expert: "marketing", Improved: 1}}
		}
		if !slices.Equal(panel.Contributions, want) {
			t.Fatalf("专家复查结果与当前权限或范围不符 %+v", panel.Contributions)
		}
	}
	checkExperts(uid, "", true)
	checkExperts(uid, sid, false)
	checkExperts(52, "", false)
	policy(e.RemovePolicy("51", "/admin/orders", "GET", "/admin/orders"))
	checkExperts(uid, "", false)
	policy(e.AddPolicy("51", "/admin/orders", "GET", "/admin/orders"))
	write("learn", "", id, 3, "先分渠道核对订单，再决定是否给出优惠", 200)
	if row := load("", metric); !row.CanForget || row.CanLearn {
		t.Fatal("仅用户认可后可复用")
	}
	reviewTool := func(state string) string {
		t.Helper()
		list, err := m.OpenAPITools.ToolManager(ctx, uid, aidto.ManagerScope{ProjectID: pid})
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if tool.Metric == metric && tool.State == state {
				return url.Values{"projectId": {pid}, "toolKey": {tool.ToolKey}, "version": {strconv.FormatInt(tool.Version, 10)}}.Encode()
			}
		}
		t.Fatalf("未找到复查工具 %s", state)
		return ""
	}
	const form = "application/x-www-form-urlencoded"
	proposed := reviewTool("suggested")
	post("workbench/manage/review", form, proposed, 409)
	post("workbench/manage/tool", form, proposed+"&action=enable", 200)
	enabled := reviewTool("enabled")
	post("workbench/manage/review", form, proposed, 409)
	live := post("workbench/manage/review", form, enabled, 200)
	if !strings.Contains(live, "data-operation-review") || !strings.Contains(live, "先分渠道核对订单") || !strings.Contains(live, "\n7\n") {
		t.Fatalf("缺少实时指标或已确认步骤 %s", live)
	}
	write("forget", "", id, 4, "", 200)
	post("workbench/manage/review", form, enabled, 409)
	if row := load("", metric); row.Action.Learned || row.CanForget {
		t.Fatal("经验撤销失败")
	}
	write("reopen", "", id, 5, "", 200)
	next := load("", metric)
	checkExperts(uid, "", true)
	if next.Action.ID == id || len(next.Pending) > 0 || next.HasExecuted || len(next.Action.Contributors) != 0 {
		t.Fatal("新轮次继承了已执行状态")
	}
	runner := aiservice.DailyRunner{Tasks: m.TaskService, Sessions: m.Sessions, States: states}
	sub := aidto.ScheduleWriteReq{Frequency: "daily", Clock: "09:00", Goal: "复查经营异常", ProviderKey: "native-gateway", Model: "native-model", Workflow: "operations"}
	sub.ProjectID = pid
	if err := m.Service.WriteSchedule(ctx, uid, &sub); err != nil {
		t.Fatal(err)
	}
	plan.bodies = nil
	m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: plan}})
	run := func() {
		t.Helper()
		schedules, err := m.Service.ListDailySchedules(ctx, uid, pid, "")
		if err != nil || len(schedules) != 1 {
			t.Fatal("巡检计划不存在", err)
		}
		cmd := aidto.ScheduleActionReq{Action: "run"}
		cmd.ProjectID, cmd.ID, cmd.Version = pid, schedules[0].ID, schedules[0].Version
		if err := runner.Control(ctx, uid, &cmd); err != nil {
			t.Fatal(err)
		}
	}
	run()
	suggestion := load("", "paidOrders")
	if suggestion.Action == nil || !suggestion.CanAccept {
		t.Fatal("巡检未产生待核查建议")
	}
	run()
	if old, other := load("", metric), load("", "paidOrders"); old.Action.ID != next.Action.ID || old.Action.Version != 1 || other.Action.ID != suggestion.Action.ID || other.Action.Version != 1 {
		t.Fatal("重复巡检覆盖既有立项或重复发现")
	}
	if len(plan.bodies) != 2 {
		t.Fatalf("巡检额外收费请求 %d", len(plan.bodies))
	}
	for _, raw := range plan.bodies {
		for _, field := range []string{"orders", "paidOrders", "netSalesCents", "views", "visitors", "notIndexed", "draftProducts", "outOfStock", "lowStock", "400字", "预留占满", "库存处理后可立即复查", "以面板当前判断为准"} {
			if !strings.Contains(raw, field) {
				t.Fatalf("日报缺少 %s", field)
			}
		}
		if !strings.Contains(raw, `"max_tokens":8192`) || strings.Contains(raw, `"reasoning_effort"`) {
			t.Fatal("日报预算或默认推理参数错误")
		}
		if strings.Contains(raw, "下一轮可发送的具体预演请求") || !strings.Contains(raw, `"stream":true`) || strings.Contains(raw, `"tools":`) || strings.Contains(raw, "先分渠道核对订单") {
			t.Fatal("巡检非流式、开放工具或携带已遗忘经验")
		}
	}

	// 同一真实工作台上逐项验收跨模块草稿。模型只决定是否请求预演，不能代填或改写参数。
	for _, path := range []string{"/api/inventory/stock/alert", "/api/inventory/stock/list", "/admin/inventory/warehouses", "/api/inventory/source/list", "/admin/products", "/api/product/get"} {
		policy(e.AddPolicy("51", path, "GET", path))
	}
	for _, path := range []string{"/api/product/update", "/api/inventory/purchase/create", "/api/seo/audit"} {
		policy(e.AddPolicy("51", path, "POST", path))
	}
	wh, source, product := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	checkCount := func(sql string, want int, args ...any) {
		t.Helper()
		var count int
		if err := db.Raw(sql, args...).Scan(&count).Error; err != nil || count != want {
			t.Fatalf("持久化核对 %d，期望 %d %v", count, want, err)
		}
	}
	exec(`INSERT INTO inventory_warehouses (id,project_id,code,name) VALUES (?,?,'A','备货仓')`, wh, pid)
	exec(`INSERT INTO inventory_sources (id,project_id,code,name) VALUES (?,?,'SUP','采购来源')`, source, pid)
	exec(`INSERT INTO inventory_stocks(project_id,warehouse_id,sku_code,quantity,reserved_quantity,track_quantity)
	VALUES (?,?,'ITEM1',0,0,true),(?,?,'ITEM2',0,0,true),(?,?,'ITEM3',8,0,true)`, pid, wh, pid, wh, pid, wh)
	exec(`INSERT INTO products(id,project_id,name,slug,status) VALUES(?,?,'春日种植箱','spring','draft')`, product, pid)
	exec(`INSERT INTO seo_index_snapshots(project_id,report_date,indexed,not_indexed,total,reason_sum) VALUES (?,CURRENT_DATE-1,7,3,10,3)`, pid)
	buy := fmt.Sprintf(`{"warehouseId":"%s","sourceId":"%s","code":"PO-137","quantity":7,"skuCode":"ITEM1","unitPrice":"4.28","currency":"CNY"}`, wh, source)
	copyBody := fmt.Sprintf(`{"productId":"%s","subtitle":"春播季新品"}`, product)
	seoBody := fmt.Sprintf(`{"productId":"%s","seoTitle":"家庭种植箱","seoDescription":"春播季阳台种植箱"}`, product)
	for _, tc := range []struct{ metric, kind, body string }{
		{"outOfStock", "purchase", buy}, {"draftProducts", "product", copyBody}, {"notIndexed", "seo", seoBody},
	} {
		metric = tc.metric
		before := load("", metric)
		if !before.CanStart || before.CanSuggestSEO != (tc.kind != "purchase") || before.CanSuggestSEO && len(before.Products) != 1 {
			t.Fatalf("立项前 SEO 建议资格 %s %+v", metric, before)
		}
		write("start", "", "", 0, "", 200)
		first := load("", metric)
		if first.CanSuggestSEO != (tc.kind != "purchase") {
			t.Fatalf("立项后 SEO 建议资格 %s", metric)
		}
		if first.Action == nil || !slices.Contains(first.PreviewKinds, tc.kind) {
			t.Fatalf("%s 未获得预演资格 %+v", metric, first.PreviewKinds)
		}
		q := aidto.WorkbenchStreamReq{ProjectID: pid, OperationID: first.Action.ID, OperationMode: "preview", OperationVersion: first.Action.Version, OperationKind: tc.kind, OperationBody: tc.body, ExecutionMode: "confirm"}
		*mock = reuseTransport{name: "call_api", args: "{}"}
		m.Service.Link(aiservice.AILinkDeps{HTTPClient: &http.Client{Transport: mock}})
		if tc.kind == "purchase" {
			if len(first.Sources) != 1 || len(first.Warehouses) != 1 || len(first.Stocks) != 2 {
				t.Fatalf("采购候选错误 %+v %+v %+v", first.Sources, first.Warehouses, first.Stocks)
			}
			bad := q
			bad.OperationBody = strings.Replace(q.OperationBody, "ITEM1", "ITEM3", 1)
			stream(bad)
			if mock.calls != 0 {
				t.Fatal("非预警 SKU 触发模型")
			}
		} else if len(first.Products) != 1 || first.Products[0].ID != product {
			t.Fatalf("商品候选错误 %+v", first.Products)
		}
		bad := q
		bad.OperationBody = strings.TrimSuffix(q.OperationBody, "}") + `,"dryRun":false}`
		stream(bad)
		if len(load("", metric).Pending) != 0 || mock.calls != 0 {
			t.Fatal("越过预演参数限制")
		}
		answer := stream(q)
		state := load("", metric)
		if mock.calls != 0 || len(state.Pending) != 1 || !strings.Contains(answer, state.Pending[0].ID) {
			t.Fatalf("%s 无唯一确认卡，调用 %d，待处理 %d，响应 %.300s", tc.kind, mock.calls, len(state.Pending), answer)
		}
		verifyPreview(state.Pending[0].TaskID, answer)
		confirm := "actions/" + state.Pending[0].ID + "/confirm"
		switch tc.kind {
		case "purchase":
			// 修改存档后不能凭原确认卡执行另一份表单。还原后继续验证实时风险及权限。
			exec(`UPDATE ai_pending_action SET body_json=jsonb_set(body_json,'{quantity}','8') WHERE action_uid=?`, state.Pending[0].ID)
			post(confirm, "application/json", "{}", 409)
			exec(`UPDATE ai_pending_action SET body_json=jsonb_set(body_json,'{quantity}','7') WHERE action_uid=?`, state.Pending[0].ID)
			checkCount("SELECT count(*) FROM inventory_purchase_orders WHERE project_id=?", 0, pid)
			exec("UPDATE inventory_stocks SET quantity=4 WHERE project_id=? AND sku_code='ITEM1'", pid)
			post(confirm, "application/json", "{}", 409)
			exec("UPDATE inventory_stocks SET quantity=0 WHERE project_id=? AND sku_code='ITEM1'", pid)
			policy(e.RemovePolicy("51", "/api/inventory/stock/list", "GET", "/api/inventory/stock/list"))
			post(confirm, "application/json", "{}", 403)
			policy(e.AddPolicy("51", "/api/inventory/stock/list", "GET", "/api/inventory/stock/list"))
			post(confirm, "application/json", "{}", 200)
			checkCount("SELECT count(*) FROM inventory_purchase_orders WHERE project_id=? AND status='draft' AND code='PO-137'", 1, pid)
			checkCount("SELECT count(*) FROM inventory_stocks WHERE project_id=? AND sku_code='ITEM1' AND quantity=0", 1, pid)
		case "product":
			policy(e.RemovePolicy("51", "/api/product/update", "POST", "/api/product/update"))
			post(confirm, "application/json", "{}", 403)
			if _, err := m.TaskService.TaskTurns(ctx, 51, state.Pending[0].TaskID, m.Sessions); err == nil {
				t.Fatal("撤销商品写权限后仍能读取预演明细")
			}
			policy(e.AddPolicy("51", "/api/product/update", "POST", "/api/product/update"))
			checkCount("SELECT count(*) FROM products WHERE id=? AND subtitle='春播季新品'", 0, product)
			post(confirm, "application/json", "{}", 200)
			checkCount("SELECT count(*) FROM products WHERE id=? AND status='draft' AND subtitle='春播季新品'", 1, product)
		case "seo":
			checkCount("SELECT count(*) FROM products WHERE id=? AND seo_title='家庭种植箱'", 0, product)
			exec("UPDATE products SET subtitle='运营手动更新' WHERE id=?", product)
			post(confirm, "application/json", "{}", 409)
			checkCount("SELECT count(*) FROM products WHERE id=? AND seo_title='家庭种植箱'", 0, product)
			// 被拒绝的早期版本必须取消，按新版本重新预演。
			post("actions/"+state.Pending[0].ID+"/cancel", "application/json", "{}", 200)
			*mock = reuseTransport{name: "call_api", args: "{}"}
			stream(q)
			state = load("", metric)
			if len(state.Pending) != 2 {
				t.Fatalf("取消后无法再次预演 %+v", state.Pending)
			}
			confirm = "actions/" + state.Pending[0].ID + "/confirm"
			post(confirm, "application/json", "{}", 200)
			checkCount("SELECT count(*) FROM products WHERE id=? AND status='draft' AND subtitle='运营手动更新' AND seo_title='家庭种植箱' AND seo_description='春播季阳台种植箱'", 1, product)
		}
		post(confirm, "application/json", "{}", 409)
		write("handled", "", first.Action.ID, first.Action.Version, "", 200)
		if row := load("", metric); row.Action.HandledBy != "assistant" || !row.HasExecuted {
			t.Fatalf("执行未绑定 %s", tc.kind)
		}
	}
}
