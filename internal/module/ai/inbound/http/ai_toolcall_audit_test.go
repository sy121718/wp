package aihttp

import (
	"context"
	"errors"
	"go_wp/pkg/pagination"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gsessions "github.com/gorilla/sessions"
	"go_wp/pkg/web"

	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

// 审计页 / 审计 JSON 接口的链路判据：身份只从请求上下文来，筛选条件被服务层归一，
// 页面失败走共享 HTML 错误出口（不是 JSON），内部原文不出现在响应里。

const (
	aiToolCallAuditSessionName = "ai-toolcall-audit-test"
	aiToolCallAuditCSRF        = "ai-toolcall-audit-csrf"
	aiToolCallAuditUser        = int64(11)
)

type aiToolCallAuditStub struct {
	rows  []aimodel.AIToolCallLogEntity
	total int64
	err   error

	calls     int
	gotFilter aimodel.ToolCallLogFilter
	gotOffset int
	gotLimit  int
}

func (s *aiToolCallAuditStub) ListPage(_ context.Context, f aimodel.ToolCallLogFilter, resolve pagination.Range) ([]aimodel.AIToolCallLogEntity, int64, error) {
	s.calls++
	s.gotFilter = f
	s.gotOffset, s.gotLimit = resolve(s.total)
	if s.err != nil {
		return nil, 0, s.err
	}
	return s.rows, s.total, nil
}

// newAIToolCallAuditRouter 按 routers 的同一方式接线：协议标记 + 失败写出器 + 真模板。
func newAIToolCallAuditRouter(t *testing.T, stub *aiToolCallAuditStub, userID int64) *web.Router {
	t.Helper()

	if err := logger.Init(logger.Config{BaseDir: filepath.Join(t.TempDir(), "logs")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logger.Close() })
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatal(err)
	}
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	pageview.SetAdminPort(pageview.AdminPort{CSRFToken: func(*web.Ctx) string { return aiToolCallAuditCSRF }})

	svc := aiservice.NewSessionService(nil, nil, nil, nil, nil, stub)

	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	router.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) {
		t.Errorf("模板失败：%v", err)
	}))
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	// 生产在基础层挂请求取词作用域：模板的 t 来自执行期 VarMap（T7 后统一为 t）。
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	store := gsessions.NewCookieStore([]byte("ai-toolcall-audit-test-secret-32bytes"))
	router.Use(func(c *web.Ctx) {
		sess, err := store.Get(c.Request(), "ai-toolcall-audit")
		if err != nil {
			c.Next()
			return
		}
		c.Set("session", sess)
		c.Next()
	})
	router.Use(func(c *web.Ctx) {
		c.Set(aiSessionsRenderPermKey, map[string]bool{"ai:toolcall_list": true})
		c.Set(aiSessionsRenderButtonKey, map[string]bool{})
		if userID > 0 {
			c.Set("user_id", userID)
		}
		c.Next()
	})

	pageHandle := NewHandle(nil, AIPagePorts{Sessions: svc})
	router.GET("/admin/ai/audit", pageHandle.AuditPage)
	router.GET("/admin/my/ai-audit", pageHandle.MyAuditPage)

	apiHandle := NewToolCallAuditHandle(svc)
	router.JSON().GET("/api/ai/toolcall/list", apiHandle.List)
	if err := router.Group("/admin/ai").BindViews(); err != nil {
		t.Fatal(err)
	}
	if err := router.Group("/admin/my").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func aiToolCallAuditRow(id int64, tool, status string, truncated bool) aimodel.AIToolCallLogEntity {
	return aimodel.AIToolCallLogEntity{
		ID:               id,
		SessionID:        7,
		UserID:           aiToolCallAuditUser,
		ToolName:         tool,
		ArgumentsSummary: "{\"q\":\"x\"}",
		ResultSummary:    "ok",
		ResultLen:        2,
		Truncated:        truncated,
		Status:           status,
		ErrorKey:         "ErrInternal",
		LatencyMs:        12,
		CreateTime:       time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC),
	}
}

func aiToolCallAuditGet(t *testing.T, stub *aiToolCallAuditStub, userID int64, target string) *httptest.ResponseRecorder {
	t.Helper()
	router := newAIToolCallAuditRouter(t, stub, userID)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestAIToolCallAuditPageRendersRowsAndEscapesSummaries(t *testing.T) {
	row := aiToolCallAuditRow(9, "content.write", "ok", true)
	row.ArgumentsSummary = "<script>alert(1)</script>"
	stub := &aiToolCallAuditStub{rows: []aimodel.AIToolCallLogEntity{row}, total: 1}

	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/admin/ai/audit")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("正常审计页应为 200，实际 %d body=%s", rec.Code, body)
	}
	for _, want := range []string{"content.write", "<code>", "已剪枝", "id=\"ai-audit-from\""} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q：%s", want, body)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatalf("摘要必须转义输出：%s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("摘要应以转义形式出现在参数列：%s", body)
	}
	// 普通管理员使用登录身份，不能读取他人审计。
	if stub.gotFilter.UserID != aiToolCallAuditUser {
		t.Fatalf("共享审计页应按登录身份查询，实际 %d", stub.gotFilter.UserID)
	}
}

func TestMyToolCallAuditPageUsesTrustedIdentity(t *testing.T) {
	row := aiToolCallAuditRow(10, "content.write", "ok", false)
	stub := &aiToolCallAuditStub{rows: []aimodel.AIToolCallLogEntity{row}, total: 1}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/admin/my/ai-audit?user_id=999")
	if rec.Code != http.StatusOK {
		t.Fatalf("我的审计页应为 200，实际 %d", rec.Code)
	}
	if stub.gotFilter.UserID != aiToolCallAuditUser {
		t.Fatalf("我的审计页应使用可信身份 %d，实际 %d", aiToolCallAuditUser, stub.gotFilter.UserID)
	}
	if !strings.Contains(rec.Body.String(), "我的工具调用") {
		t.Fatalf("我的审计页标题未切换：%s", rec.Body.String())
	}
}

func TestAIToolCallAuditPageEmptyState(t *testing.T) {
	stub := &aiToolCallAuditStub{}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/admin/ai/audit")
	if rec.Code != http.StatusOK {
		t.Fatalf("空页应为 200，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "还没有工具调用记录") {
		t.Fatalf("空态应命中共享空态组件：%s", rec.Body.String())
	}
}

func TestAIToolCallAuditPageInvalidParamRendersHTMLError(t *testing.T) {
	stub := &aiToolCallAuditStub{}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/admin/ai/audit?status=bogus")
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法状态应为 400，实际 %d body=%s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("页面失败必须是 HTML，实际 %q", ct)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Fatalf("应渲染共享 HTML 错误区：%s", body)
	}
	if strings.Contains(body, "\"code\"") || strings.Contains(body, "data-table") {
		t.Fatalf("页面失败不得回 JSON 或渲染列表壳：%s", body)
	}
	if stub.calls != 0 {
		t.Fatalf("校验失败不应查库，实际调用 %d 次", stub.calls)
	}
}

func TestAIToolCallAuditPageMissingIdentityRendersUnauthorized(t *testing.T) {
	stub := &aiToolCallAuditStub{}
	rec := aiToolCallAuditGet(t, stub, 0, "/admin/my/ai-audit")
	body := rec.Body.String()
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("缺身份应为 401，实际 %d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Fatalf("缺身份也应渲染 HTML 错误区：%s", body)
	}
	if stub.calls != 0 {
		t.Fatalf("缺身份不得查库，实际调用 %d 次", stub.calls)
	}
}

func TestAIToolCallAuditPageHidesInternalErrorText(t *testing.T) {
	const rawErrText = `pq: relation "ai_tool_call_log" does not exist (SQLSTATE 42P01)`
	stub := &aiToolCallAuditStub{err: errors.New(rawErrText)}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/admin/ai/audit")
	body := rec.Body.String()
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("读库失败应为 500，实际 %d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Fatalf("应渲染共享 HTML 错误区：%s", body)
	}
	for _, leak := range []string{"SQLSTATE", "42P01", "pq:", "ai_tool_call_log"} {
		if strings.Contains(body, leak) {
			t.Fatalf("内部原文泄漏 %q：%s", leak, body)
		}
	}
}

func TestAIToolCallAuditListUsesContextIdentityAndKeepsFilters(t *testing.T) {
	stub := &aiToolCallAuditStub{rows: []aimodel.AIToolCallLogEntity{aiToolCallAuditRow(3, "content.write", "ok", false)}, total: 41}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser,
		"/api/ai/toolcall/list?user_id=999&status=ok&page=3&size=5&from=2026-11-01&to=2026-11-02")
	if rec.Code != http.StatusOK {
		t.Fatalf("列表接口应为 200，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.gotFilter.UserID != aiToolCallAuditUser {
		t.Fatalf("共享列表接口按登录身份查询，查询串里的 user_id 不参与：实际 %d", stub.gotFilter.UserID)
	}
	if stub.gotFilter.Status != "ok" {
		t.Fatalf("状态筛选未透传：%+v", stub.gotFilter)
	}
	if got := stub.gotFilter.From.Format("2006-01-02 15:04"); got != "2026-11-01 00:00" {
		t.Fatalf("起始日应按站点时区解析，实际 %s", got)
	}
	// 结束日含当天：to=11-02 → 开区间上界 11-03 00:00。
	if got := stub.gotFilter.To.Format("2006-01-02 15:04"); got != "2026-11-03 00:00" {
		t.Fatalf("结束日应含当天，实际 %s", got)
	}
	if stub.gotOffset != 10 || stub.gotLimit != 5 {
		t.Fatalf("分页未按 page/size 计算：offset=%d limit=%d", stub.gotOffset, stub.gotLimit)
	}
	body := rec.Body.String()
	for _, want := range []string{"\"total\":41", "\"page\":3", "\"size\":5", "content.write", "\"truncated\":false"} {
		if !strings.Contains(body, want) {
			t.Fatalf("JSON 缺少 %q：%s", want, body)
		}
	}
	if strings.Contains(body, "ErrInternal") {
		t.Fatalf("错误 key 不得进入 JSON：%s", body)
	}
}

func TestAIToolCallAuditListRejectsInvalidParamAsJSON(t *testing.T) {
	stub := &aiToolCallAuditStub{}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/api/ai/toolcall/list?session=-3")
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法会话 id 应为 400，实际 %d body=%s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("数据接口失败应是 JSON，实际 %q", ct)
	}
	if stub.calls != 0 {
		t.Fatalf("校验失败不应查库，实际调用 %d 次", stub.calls)
	}
}

func TestAIToolCallAuditHugePageDoesNotOverflow(t *testing.T) {
	stub := &aiToolCallAuditStub{total: 201}
	rec := aiToolCallAuditGet(t, stub, aiToolCallAuditUser, "/api/ai/toolcall/list?page=9223372036854775807&size=100")
	if rec.Code != http.StatusOK {
		t.Fatalf("极大页码不应失败，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.calls != 1 || stub.gotOffset != 200 {
		t.Fatalf("越界时应只查一次末页，实际 %d 次，偏移 %d", stub.calls, stub.gotOffset)
	}
	if stub.gotLimit != 100 {
		t.Fatalf("size 应被夹到上限 100，实际 %d", stub.gotLimit)
	}
}
