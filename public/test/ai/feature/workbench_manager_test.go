package feature

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aihttp "go_wp/internal/module/ai/inbound/http"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestWorkbenchManagerHTTP(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	for _, id := range []string{"1", "2"} {
		if _, err = enforcer.AddPolicy(id, "/api/ai/chat", "POST", "ai:chat"); err != nil {
			t.Fatal(err)
		}
	}
	uid := int64(1)
	view.SetAdminPort(view.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		ok, err := mw.EnforceForUser(uid, path, method)
		return ok && err == nil
	}})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("internal/templates", true))
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { c.Set("user_id", uid); view.AttachScope(c); c.Next() })
	module := aihttp.NewAIModule(aihttp.AIDeps{WorkbenchCtx: managerScope{}, PageEvents: receiptSource{}, Platform: &platform.Platform{DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin")}, Secret: testCipherSecret})
	module.Setup()
	if err := router.Group("/admin/ai/workbench/manage").BindViews(); err != nil {
		t.Fatal(err)
	}
	serve := func(path string, form url.Values, status int) string {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, "/admin/ai/workbench/manage"+path, strings.NewReader(form.Encode()))
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		body := rec.Body.String()
		if rec.Code != status {
			t.Fatalf("%s %s 预期状态 %d，实际 %d：%.1300s", method, path, status, rec.Code, body)
		}
		if status == 200 && form != nil && rec.Header().Get("X-UI-Action") != "1" {
			t.Fatal("写入未使用 Action")
		}
		if status == 200 && form == nil {
			if !strings.Contains(body, "data-drawer-fragment") || !strings.Contains(body, "<form") {
				t.Fatalf("抽屉缺少根标记或表单")
			}
			for _, tag := range []string{"<svg", "<template", "<script", "<style", "<link", "<iframe", "<meta", "<object", "<embed", "data-write-auto", "data-write-oob", "formaction="} {
				if strings.Contains(strings.ToLower(body), tag) {
					t.Fatalf("抽屉含受限标记 %s %s", tag, path)
				}
			}
		}
		return body
	}
	uid = 3
	serve("?panel=memory", nil, 403)
	uid = 1
	serve("?panel=memory&projectId=other", nil, 403)
	serve("?panel=memory&siteId=bad", nil, 400)
	serve("?panel=daily", nil, 200)
	serve("/recall", url.Values{"action": {"pause"}}, 200)
	if !strings.Contains(serve("?panel=memory", nil, 200), `value="resume"`) {
		t.Fatal("暂停记忆按钮未更新")
	}
	uid = 2
	if !strings.Contains(serve("?panel=memory", nil, 200), `value="pause"`) {
		t.Fatal("开关串到其他账号")
	}
	uid = 1
	serve("/recall", url.Values{"action": {"resume"}}, 200)
	mem := url.Values{"category": {"fact"}, "key": {"折扣"}, "content": {"活动 <script>不可信</script>"}}
	serve("/memory", mem, 200)
	serve("/memory", mem, 409)
	var row aimodel.Memory
	if err := db.Where("owner_id=1").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	body := serve("?panel=memory&category=fact&search="+url.QueryEscape("活动"), nil, 200)
	if !strings.Contains(body, row.ID) || strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, "/manage/forget") || strings.Contains(body, "<html") {
		t.Fatalf("记忆抽屉渲染错误 %.2000s", body)
	}
	if strings.Contains(serve("?panel=memory&category=preference", nil, 200), row.ID) {
		t.Fatal("类别筛选失效")
	}
	mem.Set("id", row.ID)
	mem.Set("version", "1")
	mem.Set("category", "preference")
	mem.Set("key", "促销")
	mem.Set("content", "原价展示")
	uid = 2
	serve("/memory", mem, 409)
	if strings.Contains(serve("?panel=memory", nil, 200), row.ID) {
		t.Fatal("跨账号泄漏")
	}
	uid = 1
	serve("/memory", mem, 200)
	serve("/memory", mem, 409)
	del := url.Values{"id": {row.ID}, "version": {"1"}}
	serve("/forget", del, 409)
	del.Set("version", "2")
	serve("/forget", del, 200)
	if strings.Contains(serve("?panel=memory", nil, 200), row.ID) {
		t.Fatal("删除后仍有记录")
	}

	if strings.Contains(serve("?panel=memory", nil, 200), "data-business-background") {
		t.Fatal("全局记忆不应设置工程背景")
	}
	for _, path := range []string{"/api/project/list", "/api/sites/list"} {
		if _, err := enforcer.AddPolicy("1", path, "GET", "project:list"); err != nil {
			t.Fatal(err)
		}
	}
	const page = "?panel=memory&projectId=p&siteId=a"
	body = serve(page, nil, 200)
	if !strings.Contains(body, "data-business-background") || !strings.Contains(body, `value="project/background"`) || !strings.Contains(body, "品牌、目标市场") {
		t.Fatalf("缺少工程背景录入 %s", body)
	}
	brief := url.Values{"category": {"fact"}, "key": {"project/background"}, "projectId": {"p"}, "siteId": {"a"}, "content": {"晴窗园艺 <script>禁止脚本</script>"}}
	serve("/memory", brief, 200)
	serve("/memory", brief, 409)
	body = serve(page, nil, 200)
	if strings.Count(body, "晴窗园艺") != 1 || !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, "版本 1") {
		t.Fatalf("背景预填、转义或普通列表去重失败 %s", body)
	}
	if strings.Contains(serve("?panel=memory&projectId=p&siteId=b", nil, 200), "晴窗园艺") {
		t.Fatal("背景跨站点可见")
	}
	brief.Set("content", "password=hidden")
	serve("/memory", brief, 400)
	brief.Set("content", strings.Repeat("界", 801))
	serve("/memory", brief, 400)
	prepareManagerModel(t, ctx, module.Service)
	sch := url.Values{"goal": {"核对上周销售"}, "clock": {"09:25"}, "providerKey": {"native-gateway"}, "model": {"native-model"}, "frequency": {"weekly"}, "weekday": {"7"}}
	serve("/schedule", sch, 200)
	var plan aimodel.Schedule
	if err = db.Where("owner_id=1").Take(&plan).Error; err != nil {
		t.Fatal(err)
	}
	local := plan.NextRun.In(time.FixedZone("中国标准时间", 8*3600))
	if local.Weekday() != time.Sunday || local.Format("15:04") != "09:25" {
		t.Fatalf("北京时间不符：%v", local)
	}
	body = serve("?panel=daily", nil, 200)
	if strings.Contains(body, `data-confirm=""`) || !strings.Contains(body, "可能收取费用") || !strings.Contains(body, "data-confirm-danger") {
		t.Fatal("巡检确认提示不正确")
	}
	for _, part := range []string{plan.ID, "09:25", "核对上周销售", "/manage/control", "value=\"7\" selected", "value=\"run\""} {
		if !strings.Contains(body, part) {
			t.Fatalf("缺少 %q，抽屉为 %s", part, body)
		}
	}
	task, err := module.TaskService.Create(ctx, uid, &aidto.TaskCreateReq{Goal: plan.Goal, SourceEntry: "daily"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&aimodel.Schedule{}).Where("id=?", plan.ID).Updates(map[string]any{"last_task": task.ID, "last_state": "completed"}).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(serve("?panel=daily", nil, 200), task.ID) {
		t.Fatal("无事件权限可查看任务入口")
	}
	if _, err = enforcer.AddPolicy("1", "/api/ai/session/events", "GET", "ai:events"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(serve("?panel=daily", nil, 200), "task="+task.ID) {
		t.Fatal("单次会话权限下缺少任务入口")
	}
	control := url.Values{"action": {"pause"}, "id": {plan.ID}, "version": {strconv.FormatInt(plan.Version, 10)}}
	uid = 2
	serve("/control", control, 409)
	uid = 1
	serve("/control", control, 200)
	serve("/control", control, 409)
	body = serve("?panel=daily", nil, 200)
	if strings.Contains(body, `data-confirm=""`) || !strings.Contains(body, `value="resume"`) || strings.Contains(body, `value="run"`) {
		t.Fatal("暂停后不应允许立即运行")
	}
	sch.Set("id", plan.ID)
	sch.Set("version", "2")
	sch.Set("frequency", "workdays")
	sch.Set("clock", "16:50")
	serve("/schedule", sch, 200)
	control.Set("version", "3")
	control.Set("action", "resume")
	serve("/control", control, 200)
	control.Set("version", "4")
	control.Set("action", "delete")
	serve("/control", control, 200)
	if strings.Contains(serve("?panel=daily", nil, 200), plan.ID) {
		t.Fatal("删除后计划仍然存在")
	}
	for _, path := range []string{"/api/project/list", "/api/sites/list"} {
		if _, err = enforcer.AddPolicy("1", path, "GET", "read"); err != nil {
			t.Fatal(err)
		}
	}
	sitePanel := "?panel=daily&projectId=p&siteId=a"
	if strings.Contains(serve(sitePanel, nil, 200), `value="page_live"`) {
		t.Fatal("无页面读取权限仍可订阅")
	}
	sch.Del("id")
	sch.Del("version")
	sch.Set("projectId", "p")
	sch.Set("siteId", "a")
	sch.Set("frequency", "page_live")
	serve("/schedule", sch, 403)
	if _, err = enforcer.AddPolicy("1", "/api/page/list", "GET", "page:list"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(serve(sitePanel, nil, 200), `value="page_live"`) {
		t.Fatal("缺少订阅方式")
	}
	serve("/schedule", sch, 200)
	html := serve(sitePanel, nil, 200)
	if !strings.Contains(html, `value="page_live" selected`) || !strings.Contains(html, "检查新发布") {
		t.Fatal("已存的发布订阅未能恢复")
	}
	scope := aidto.ManagerScope{ProjectID: "p", SiteID: "a"}
	m, e := module.Service.SaveExpert(ctx, uid, aidto.ExpertWriteReq{ManagerScope: scope, ExpertProfile: aidto.ExpertProfile{Name: "<每日编辑>", Base: "editor", Enabled: true, Instructions: "不要回显私有指令"}})
	if e != nil {
		t.Fatal(e)
	}
	p := m.Profiles[0]
	ref := "expert:" + p.ID + ":1"
	sch.Set("expert", ref)
	serve("/schedule", sch, 200)
	html = serve(sitePanel, nil, 200)
	if !strings.Contains(html, `value="`+ref+`" selected`) || !strings.Contains(html, "&lt;每日编辑&gt;") || strings.Contains(html, p.Instructions) {
		t.Fatal("巡检个人角色未选中、未转义或泄露指令")
	}
	if _, e := module.Service.ChangeExpert(ctx, uid, aidto.ExpertActionReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: scope, ID: p.ID, Version: p.Version}, Action: "disable"}); e != nil {
		t.Fatal(e)
	}
	html = serve(sitePanel, nil, 200)
	if !strings.Contains(html, `value="`+ref+`" selected`) || !strings.Contains(html, "角色已变更或不可用") || strings.Contains(html, "每日编辑") {
		t.Fatal("停用后没有保留失效提示，或错误回落为无角色")
	}
	serve("/schedule", sch, 403)

}

func prepareManagerModel(t *testing.T, ctx context.Context, svc *aiservice.Service) {
	t.Helper()
	provider, err := svc.SaveProvider(ctx, &aidto.SaveProviderReq{ProviderKey: "native-gateway", DisplayName: "自接网关", BaseURL: sessionSendBaseURL, Protocol: aienums.ProtocolOpenAIChatCompletions, APIKey: testPlainKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SaveModels(ctx, &aidto.SaveModelsReq{ProviderID: provider.ID, Version: provider.Version, Models: []aidto.ModelEntry{{ID: "native-model", ContextWindow: 128000}}}); err != nil {
		t.Fatal(err)
	}
}

type managerScope struct {
	aicontract.WorkbenchContextPort
}

func (managerScope) ListProjects(context.Context) ([]aicontract.WorkbenchProject, error) {
	return []aicontract.WorkbenchProject{{ID: "p", Name: "工程"}}, nil
}

func (managerScope) ListSites(context.Context, string) ([]aicontract.WorkbenchSite, error) {
	return []aicontract.WorkbenchSite{{ID: "a", ProjectID: "p", Name: "站点 A"}, {ID: "b", ProjectID: "p", Name: "站点 B"}}, nil
}

func (m managerScope) GetSite(ctx context.Context, project, id string) (*aicontract.WorkbenchSite, error) {
	rows, _ := m.ListSites(ctx, project)
	for _, r := range rows {
		if r.ID == id && project == r.ProjectID {
			return &r, nil
		}
	}
	return nil, nil
}

type managerChat struct {
	aiservice.ChatPort
	calls            atomic.Int32
	started, release chan struct{}
}

func (m *managerChat) Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error) {
	if m.calls.Add(1) == 1 {
		close(m.started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.release:
		}
		return &aidto.ChatResult{ToolCalls: []aidto.ToolCall{{ID: "unexpected", Name: "personal_memory", Arguments: `{"action":"save","category":"fact","key":"不应保存","content":"禁止无人值守写入"}`}}}, nil
	}
	return &aidto.ChatResult{Output: "巡检已返回"}, nil
}

func (m *managerChat) ChatStream(ctx context.Context, req *aidto.ChatReq, onDelta func(aiservice.StreamDelta)) (*aidto.ChatResult, error) {
	if onDelta == nil || len(req.Tools) != 0 {
		return nil, errors.New("经营巡检必须使用只读流式报告")
	}
	result, err := m.Chat(ctx, req)
	if err == nil {
		onDelta(aiservice.StreamDelta{Text: result.Output})
	}
	return result, err
}

func TestWorkbenchManagerRun(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	svc := aiservice.NewService(db, testCipherSecret, nil)
	access := aiservice.WorkbenchAccess{Chat: true, ListProjects: true, ListSites: true, ListSessions: true}
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: managerScope{}, Access: func(int64) (aiservice.WorkbenchAccess, error) { return access, nil }}})
	prepareManagerModel(t, ctx, svc)
	chat := &managerChat{started: make(chan struct{}), release: make(chan struct{})}
	tools := aiservice.NewOpenAPIToolProvider(nil, nil)
	tools.LinkAssistant(svc)
	states := &handoffAdminState{active: map[uint64]bool{1: true}}
	runner := aiservice.DailyRunner{Tasks: aiservice.NewTaskService(db, svc), Sessions: aiservice.NewSessionService(db, chat, tools, nil, nil, nil), States: states}
	id, err := svc.CreateDailySchedule(ctx, 1, "p", "a", "09:00", "只读巡检", "native-gateway", "native-model")
	if err != nil {
		t.Fatal(err)
	}
	due := func() {
		t.Helper()
		if err := db.Model(&aimodel.Schedule{}).Where("id=?", id).Update("next_run", time.Now().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
	}
	fetch := func() aimodel.Schedule {
		t.Helper()
		var row aimodel.Schedule
		if err := db.Where("id=?", id).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	conflict := func(err error) {
		t.Helper()
		if code, ok := facing.StatusOf(err); !ok || code != 409 {
			t.Fatalf("预期版本或作用域冲突，实际 %v", err)
		}
	}
	rec := aidto.ManagerRecord{ManagerScope: aidto.ManagerScope{ProjectID: "p", SiteID: "a"}, ID: id, Version: 1}
	action := aidto.ScheduleActionReq{ManagerRecord: rec, Action: "run"}
	action.SiteID = "b"
	conflict(runner.Control(ctx, 1, &action))
	action.SiteID = "a"
	due()
	done := make(chan error, 1)
	go func() { done <- runner.Control(ctx, 1, &action) }()
	select {
	case err = <-done:
		t.Fatalf("模型尚未开始即结束 %v", err)
	case <-chat.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// 上游仍未返回；行锁已释放，定时与另一手动请求均不应再次领取。
	locked := fetch()
	if locked.Version != 2 || locked.RunID == nil || locked.LastTask == nil || locked.LastState != "running" || !locked.NextRun.After(time.Now()) {
		t.Fatalf("领取状态有误 %+v", locked)
	}
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"run", "delete", "pause"} {
		other := action
		other.Action = op
		other.Version = locked.Version
		conflict(runner.Control(ctx, 1, &other))
	}
	close(chat.release)
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	after := fetch()
	if after.RunID != nil || after.StartedAt == nil || after.FinishedAt == nil || after.LastTask == nil || *after.LastTask != *locked.LastTask || after.Version != 3 || after.NextRun != locked.NextRun {
		t.Fatalf("结算状态有误 %+v", after)
	}
	task, err := runner.Tasks.Get(ctx, 1, *after.LastTask)
	if err != nil || task.SessionID == 0 || task.Status != after.LastState || task.ProjectID != "p" || task.SiteID != "a" || (task.Status != "completed" && task.Status != "partial_completed") {
		t.Fatalf("任务有误 %+v %v", task, err)
	}
	var count int64
	if err = db.Table("ai_memory").Count(&count).Error; err != nil || count != 0 || chat.calls.Load() != 2 {
		t.Fatalf("定时任务违规写入或重复调用 %d %d %v", count, chat.calls.Load(), err)
	}
	rec.Version = after.Version
	edit := aidto.ScheduleWriteReq{ManagerRecord: rec, ProviderKey: "native-gateway", Model: "native-model", Clock: "09:00", Frequency: "workdays", Workflow: "operations", Goal: "检查订单"}
	if err = svc.WriteSchedule(ctx, 1, &edit); err != nil {
		t.Fatal(err)
	}
	due()
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	flow := fetch()
	if flow.LastTask == nil || *flow.LastTask == *after.LastTask || flow.Version != 6 || chat.calls.Load() != 3 {
		t.Fatalf("未执行工作流 %+v", flow)
	}
	if err = db.Table("ai_task_event").Where("task_id=? AND event_kind='workflow_step'", *flow.LastTask).Count(&count).Error; err != nil || count < 4 {
		t.Fatalf("缺少巡检取证记录 %d %v", count, err)
	}
	access.ListSites = false
	due()
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if row := fetch(); row.LastState != "denied" || row.LastTask != nil || chat.calls.Load() != 3 {
		t.Fatalf("站点撤权后仍运行 %+v", row)
	}
	access.ListSites = true
	states.set(1, false)
	due()
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if row := fetch(); row.LastState != "denied" || row.LastTask != nil || chat.calls.Load() != 3 {
		t.Fatalf("账号停用后仍运行 %+v", row)
	}
	// 模拟进程在领取后中断；轮询仅回收过期令牌，迟到的回执不能覆盖后来结果。
	states.set(1, true)
	if err = db.Model(&aimodel.Schedule{}).Where("id=?", id).Updates(map[string]any{
		"run_id": uuid.NewString(), "started_at": time.Now().Add(-time.Hour), "last_state": "running",
	}).Error; err != nil {
		t.Fatal(err)
	}
	stale := fetch()
	if err = runner.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if row := fetch(); row.RunID != nil || row.LastState != "interrupted" || row.Version != stale.Version+1 || chat.calls.Load() != 3 {
		t.Fatalf("过期任务被重放 %+v", row)
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		n, writeErr := aimodel.NewTaskModel(db).FinishScheduleTx(tx, &stale, "completed", nil, time.Now())
		if n != 0 {
			t.Error("迟到的回执改变了计划")
		}
		return writeErr
	}); err != nil {
		t.Fatal(err)
	}
}

type managerNavigation struct {
	admincontract.NavigationService
	calls int
}

func (m *managerNavigation) BuildAuthorizedTree(_ context.Context, allowed func(string, string) bool) ([]admincontract.MenuTreeNode, error) {
	m.calls++
	entries := []admincontract.MenuTreeNode{
		{Title: "人员", Path: "/admin/user", Method: "GET"},
		{Title: "隐藏", IsHidden: 1, Children: []admincontract.MenuTreeNode{{Title: "不可见", Path: "/admin/secret", Method: "GET"}}},
		{Title: "外链", Path: "/admin/external", Method: "GET", ExternalURL: "https://example.invalid"},
		{Title: "操作", Path: "/admin/actions", Method: "POST"},
		{Title: "异常", Path: "/admin/../api/login", Method: "GET"},
		{Title: "编码", Path: "/admin/%252E", Method: "GET"},
	}
	if allowed("/admin/posts", "GET") {
		entries = append(entries, admincontract.MenuTreeNode{Title: "文章", Path: "/admin/posts", Method: "GET"})
	}
	return entries, nil
}

func TestWorkbenchManagerCapabilities(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	e, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(e))
	for _, p := range [][4]string{
		{"1", "/api/ai/chat", "POST", "ai:chat"},
		{"1", "/api/project/list", "GET", "project:list"},
		{"1", "/api/sites/list", "GET", "site:list"},
		{"1", "/admin/posts", "GET", "content:list"},
		{"1", "/api/v1/orders", "GET", "order:list"},
		{"1", "/api/v1/orders/{id}", "PATCH", "order:edit"},
		{"1", "/api/v1/orders", "POST", "order:create"},
		{"2", "/api/ai/chat", "POST", "ai:chat"},
		{"2", "/api/v1/products", "GET", "product:list"},
	} {
		if _, err = e.AddPolicy(p[0], p[1], p[2], p[3]); err != nil {
			t.Fatal(err)
		}
	}
	uid := int64(1)
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("internal/templates", true))
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { c.Set("user_id", uid); view.AttachScope(c); c.Next() })
	nav := new(managerNavigation)
	module := aihttp.NewAIModule(aihttp.AIDeps{
		Platform:     &platform.Platform{DB: db, Router: router, API: router.Group("/api"), AdminPages: router.Group("/admin")},
		AdminStates:  &handoffAdminState{active: map[uint64]bool{1: true, 2: true}},
		WorkbenchCtx: managerScope{}, Navigation: nav,
		CanAccess: func(_ context.Context, owner int64, path, method string) (bool, error) {
			return mw.EnforceForUser(owner, path, method)
		},
	})
	module.Setup()
	if err := router.Group("/admin/ai/workbench/capabilities").BindViews(); err != nil {
		t.Fatal(err)
	}
	query := struct {
		ProjectID    string `form:"projectId"`
		SourceSiteID string `form:"sourceSiteId"`
	}{}
	entries := []web.APIRoute{
		{Pattern: "/api/v1/orders", Method: "GET", Meta: web.APIMeta{Domain: "orders", Summary: "订单列表", Query: query}},
		{Pattern: "/api/v1/orders/{id}", Method: "PATCH", Meta: web.APIMeta{Domain: "orders", Summary: "修改订单", SupportsDryRun: true, Query: query}},
		{Pattern: "/api/v1/orders", Method: "POST", Meta: web.APIMeta{Domain: "orders", Summary: "创建订单", Query: query}},
		{Pattern: "/api/v1/products", Method: "GET", Meta: web.APIMeta{Domain: "products", Summary: "商品列表", Query: query}},
	}
	gate := web.New(nil)
	caps, domain := mw.OpenAPIDiscoveryHandlers(entries)
	var calls []string
	v1 := gate.Group("/api/v1", mw.OpenAPIAuthMiddleware(aihttp.NewOpenAPITokenVerifier(module.Tokens)), func(c *web.Ctx) {
		calls = append(calls, c.Request().URL.Path)
		c.Next()
	}).JSON()
	v1.GET("/capabilities.json", caps)
	v1.GET("/openapi/{file...}", domain)
	module.LinkOpenAPIRuntime(gate, entries...)
	get := func(query string, expect int) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/admin/ai/workbench/capabilities?"+query, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != expect {
			t.Fatalf("请求 %q 预期 %d，实际 %d %.800s", query, expect, w.Code, body)
		}
		if expect == 200 && (!strings.Contains(body, "data-drawer-fragment") || !strings.Contains(body, "data-drawer-readonly") || strings.Contains(body, "<svg") || strings.Contains(body, "<template") || !strings.Contains(w.Header().Get("Cache-Control"), "no-store")) {
			t.Fatalf("抽屉不是无缓存的片段 %s", body)
		}
		return body
	}
	body := get("projectId=p&siteId=a", 200)
	if len(calls) != 1 || calls[0] != "/api/v1/capabilities.json" || nav.calls != 0 || !strings.Contains(body, "domain=orders") || strings.Contains(body, "domain=products") || !strings.Contains(body, "站点 A") {
		t.Fatalf("目录没有按需加载 %v %s", calls, body)
	}
	body = get("domain=orders&projectId=p&siteId=a", 200)
	if len(calls) != 2 || calls[1] != "/api/v1/openapi/orders.json" || !strings.Contains(body, "订单列表") || !strings.Contains(body, "修改订单") || strings.Count(body, "当前范围不可用") != 2 || !strings.Contains(body, "范围受限（2）") {
		t.Fatalf("域详情范围不正确 %v %s", calls, body)
	}
	body = get("panel=pages&search="+url.QueryEscape("文章"), 200)
	if !strings.Contains(body, `href="/admin/posts"`) || strings.Contains(body, "/admin/user") || nav.calls != 1 || len(calls) != 2 {
		t.Fatalf("菜单搜索不正确 %s", body)
	}
	body = get("projectId=p&domain=orders&availability=confirm", 200)
	for _, want := range []string{"本类全部（3）", "可查询（1）", "需确认（1）", "不可预演（1）", "修改订单", "预演后确认", "OpenAPI"} {
		if !strings.Contains(body, want) {
			t.Fatalf("操作盘点缺少 %q %s", want, body)
		}
	}
	if strings.Contains(body, "创建订单") || strings.Contains(body, "订单列表") || strings.Contains(body, "商品列表") {
		t.Fatalf("仅应展示获授权且需确认的操作 %s", body)
	}
	body = get("projectId=p&domain=orders&availability=unsupported", 200)
	if !strings.Contains(body, "创建订单") || !strings.Contains(body, "无法预演，此模式下不可执行") || strings.Contains(body, "修改订单") {
		t.Fatalf("没有预演的操作不可当作可执行 %s", body)
	}
	body = get("projectId=p&domain=orders&availability=read&search="+url.QueryEscape("创建"), 200)
	if !strings.Contains(body, "没有匹配的操作") || !strings.Contains(body, "本类全部（3）") || strings.Contains(body, "创建订单") {
		t.Fatalf("联合筛选或盘点基数错误 %s", body)
	}
	get("domain=orders&availability=unsafe", 400)
	body = get("panel=pages", 200)
	for _, bad := range []string{"/admin/secret", "/admin/external", "/admin/actions", "/admin/..", "/admin/%"} {
		if strings.Contains(body, bad) {
			t.Fatalf("不安全路径 %q", bad)
		}
	}
	get("domain=../orders", 400)
	get("projectId=p&siteId=unavailable", 403)
	get("domain=products", 404)
	uid = 2
	body = get("", 200)
	if strings.Contains(body, "domain=orders") || !strings.Contains(body, "domain=products") {
		t.Fatalf("跨账号权限泄露 %s", body)
	}
	if strings.Contains(get("panel=pages", 200), "/admin/posts") {
		t.Fatal("菜单跨账号")
	}
	uid = 1
	if _, err = e.RemovePolicy("1", "/api/v1/orders", "GET", "order:list"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(get("domain=orders", 200), "订单列表") {
		t.Fatal("撤权没有立即生效")
	}
	if _, err = e.RemovePolicy("1", "/api/ai/chat", "POST", "ai:chat"); err != nil {
		t.Fatal(err)
	}
	get("", 403)
}

func TestWorkbenchManagerMemoryIsolation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := aiservice.NewService(db, testCipherSecret, nil)
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: managerScope{}, Access: func(int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: true, ListProjects: true, ListSites: true}, nil
	}}})
	for _, site := range []string{"a", "b"} {
		if err := svc.SavePersonalMemory(ctx, 1, "p", site, "fact", "仓库", "位置-"+site); err != nil {
			t.Fatal(err)
		}
	}
	q := aidto.ManagerQuery{ManagerScope: aidto.ManagerScope{ProjectID: "p", SiteID: "a"}, Panel: "memory", Search: "位置"}
	out, err := svc.WorkbenchManager(ctx, 1, &q)
	if err != nil || len(out.Memories) != 1 || out.Memories[0].Content != "位置-a" || out.Paging.Total != 1 {
		t.Fatalf("跨站点搜索泄漏 %+v %v", out, err)
	}
	record := aidto.ManagerRecord{ManagerScope: q.ManagerScope, ID: out.Memories[0].ID, Version: 1}
	record.SiteID = "b"
	if err = svc.RemoveMemory(ctx, 1, &record); err == nil {
		t.Fatal("跨站点删除成功")
	}
	record.SiteID = "a"
	if err = svc.RemoveMemory(ctx, 1, &record); err != nil {
		t.Fatal(err)
	}
	if err = svc.SavePersonalMemory(ctx, 1, "p", "a", "fact", "仓库", "位置-新"); err != nil {
		t.Fatal(err)
	}
	if err = svc.RemoveMemory(ctx, 1, &record); err == nil {
		t.Fatal("旧版本删除了同名新记忆")
	}
	out, err = svc.WorkbenchManager(ctx, 1, &q)
	if err != nil || len(out.Memories) != 1 || out.Memories[0].ID == record.ID || out.Memories[0].Content != "位置-新" {
		t.Fatalf("同名记忆不正确 %+v %v", out, err)
	}
}

func TestWorkbenchBackground(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := aiservice.NewService(db, testCipherSecret, nil)
	svc.Link(aiservice.AILinkDeps{Pages: aiservice.PageSources{Context: managerScope{}, Access: func(uid int64) (aiservice.WorkbenchAccess, error) {
		return aiservice.WorkbenchAccess{Chat: uid == 1 || uid == 2, ListProjects: true, ListSites: true}, nil
	}}})
	scope := aidto.ManagerScope{ProjectID: "p", SiteID: "a"}
	q := aidto.ManagerQuery{ManagerScope: scope, Panel: "memory"}
	list := func() *aiservice.WorkbenchManager {
		t.Helper()
		out, err := svc.WorkbenchManager(ctx, 1, &q)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	check := func(uid int64, site, workflow string, want bool) {
		t.Helper()
		req := aidto.WorkbenchStreamReq{ProjectID: "p", SiteID: site, Workflow: workflow, Input: "给我一些新思路"}
		if workflow == "reference" {
			req.Images = []string{"image"}
		}
		turn, err := svc.WorkbenchInput(ctx, uid, &req)
		if err != nil || strings.Contains(turn.Memory, "晴窗园艺") != want || strings.Contains(turn.Input, "晴窗园艺") {
			t.Fatalf("背景隔离错误 uid=%d site=%s workflow=%s %q %v", uid, site, workflow, turn.Memory, err)
		}
	}
	check(1, "a", "", false)
	write := aidto.MemoryWriteReq{ManagerRecord: aidto.ManagerRecord{ManagerScope: scope}, Category: "fact", Key: list().BackgroundKey, Content: "晴窗园艺，目标家庭用户"}
	if err := svc.WriteMemory(ctx, 1, &write); err != nil {
		t.Fatal(err)
	}
	if err := svc.WriteMemory(ctx, 1, &write); err == nil {
		t.Fatal("同名新增覆盖已有背景")
	}
	if err := svc.SavePersonalMemory(ctx, 1, "p", "a", "fact", write.Key, "未经版本检查"); err == nil {
		t.Fatal("工具不应覆盖已有背景")
	}
	if err := svc.DeletePersonalMemory(ctx, 1, "p", "a", "", write.Key); err == nil {
		t.Fatal("工具不应按名称删除背景")
	}
	if suggestions, err := aiservice.NewTaskService(db, svc).SuggestPrompts(ctx, 1, "p", "a", 4); err != nil || len(suggestions) > 0 {
		t.Fatalf("经营背景不应作为快捷提问 %+v %v", suggestions, err)
	}
	bg := list().Background
	if bg == nil || bg.Version != 1 {
		t.Fatal("缺少背景预填")
	}
	write.ID, write.Version, write.Content = bg.ID, bg.Version, "晴窗园艺，只写真实卖点"
	if err := svc.WriteMemory(ctx, 1, &write); err != nil {
		t.Fatal(err)
	}
	if err := svc.WriteMemory(ctx, 1, &write); err == nil {
		t.Fatal("旧版背景覆盖成功")
	}
	var recent []aimodel.Memory
	for i := 0; i < 105; i++ {
		recent = append(recent, aimodel.Memory{MemoryScope: bg.MemoryScope, MemoryKey: "建议" + strconv.Itoa(i), Category: "preference", Version: 1, Content: "突出新思路", UpdateTime: time.Now().UTC().Add(time.Minute)})
	}
	if err := db.Create(&recent).Error; err != nil {
		t.Fatal(err)
	}
	if got := list(); got.Background == nil || got.Background.Version != 2 || got.Paging.Total != 105 {
		t.Fatalf("置顶背景与分页冲突 %+v", got.Paging)
	}
	for _, wf := range []string{"", "seo", "reference"} {
		check(1, "a", wf, true)
	}
	check(1, "b", "", false)
	check(1, "", "", false)
	check(2, "a", "", false)
	for _, form := range []aidto.FabAskFormReq{{Guide: true}, {Writing: true, Block: true}, {Writing: true}} {
		form.ProjectID, form.SiteID = "p", "a"
		req, _, err := svc.FabInput(ctx, 1, &form, "写作")
		if err != nil || strings.Contains(req.MemoryContext, "晴窗园艺") || ((form.Guide || form.Block) && req.MemoryContext != "") || (form.Writing && !form.Block && !strings.Contains(req.MemoryContext, "突出新思路")) {
			t.Fatalf("讲解、编辑器或填表记忆上下文错误 %+v %v", req, err)
		}
	}
	if _, err := svc.WorkbenchInput(ctx, 1, &aidto.WorkbenchStreamReq{ProjectID: "other", SiteID: "a", Input: "新思路"}); err == nil {
		t.Fatal("非授权工程仍可查询")
	}
	for _, action := range []string{"pause", "resume"} {
		if err := svc.SwitchMemory(ctx, 1, &aidto.MemorySwitchReq{ManagerScope: scope, Action: action}); err != nil {
			t.Fatal(err)
		}
		check(1, "a", "seo", action == "resume")
	}
	write.Version = 2
	if err := svc.RemoveMemory(ctx, 1, &write.ManagerRecord); err != nil {
		t.Fatal(err)
	}
	check(1, "a", "", false)
}
