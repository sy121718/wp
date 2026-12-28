package aihttp

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gsessions "github.com/gorilla/sessions"
	"go_wp/pkg/web"

	"go_wp/internal/middleware/builtin"
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	text "go_wp/pkg/view/jet"
)

const (
	aiSessionsRenderPermKey   = "perm_set"
	aiSessionsRenderButtonKey = "button_set"

	aiSessionsRenderSessionName = "ai-sessions-render-test"
	aiSessionsRenderCSRF        = "render-test-csrf-token"
)

var aiSessionsPageTestLogDirs sync.Map

type aiSessionsRenderStub struct {
	rows               []aidto.Session
	total              int64
	listErr            error
	usageErr, callsErr error

	usageCalls   int
	trendCalls   int
	optionsCalls int
}

func (s *aiSessionsRenderStub) ListSessionsFiltered(_ context.Context, _ aidto.SessionQuery, page, size int) (pagination.Result[aidto.Session], error) {
	if s.listErr != nil {
		return pagination.Result[aidto.Session]{}, s.listErr
	}
	return pagination.NewResult(s.rows, s.total, page, size), nil
}

func (s *aiSessionsRenderStub) SessionModelUsageOf(context.Context, []int64) (map[int64][]aidto.SessionModelUsage, error) {
	return map[int64][]aidto.SessionModelUsage{}, s.usageErr
}

func (s *aiSessionsRenderStub) SessionCallsOf(context.Context, []int64) (map[int64]aidto.SessionCalls, error) {
	return map[int64]aidto.SessionCalls{}, s.callsErr
}

func (s *aiSessionsRenderStub) SessionUsageOf(context.Context, aidto.SessionQuery) (aidto.SessionUsage, error) {
	s.usageCalls++
	return aidto.SessionUsage{}, nil
}

func (s *aiSessionsRenderStub) SessionTrend(context.Context, aidto.SessionQuery, int) (aidto.SessionTrend, error) {
	s.trendCalls++
	return aidto.SessionTrend{Series: []aidto.TrendSeries{}}, nil
}

func (s *aiSessionsRenderStub) SessionFilterOptions(context.Context, int64) (aidto.SessionFilterOptions, error) {
	s.optionsCalls++
	return aidto.SessionFilterOptions{
		Providers: []string{},
		Models:    []string{},
		Creators:  []aidto.SessionCreatorOption{},
	}, nil
}

func (s *aiSessionsRenderStub) GetSession(context.Context, int64, int64) (*aidto.SessionDetail, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不加载详情")
}

func (s *aiSessionsRenderStub) ListEvents(context.Context, int64, int, int, int64) ([]aidto.SessionEventItem, int64, error) {
	return nil, 0, errors.New("aiSessionsRenderStub: 用例不加载事件")
}

func (s *aiSessionsRenderStub) AppendEvent(context.Context, aidto.AppendEventReq) (*aidto.AppendEventResult, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不写事件")
}

func (s *aiSessionsRenderStub) RenameSession(context.Context, aidto.RenameSessionReq, int64) (*aidto.Session, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不改名")
}

func (s *aiSessionsRenderStub) Fold(context.Context, aidto.FoldReq, int64) (*aidto.FoldResult, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不折叠")
}

func (s *aiSessionsRenderStub) FoldPlan(context.Context, aidto.FoldPlanReq, int64) (*aidto.FoldPlanResult, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不算折叠方案")
}

func (s *aiSessionsRenderStub) SendMessage(context.Context, aidto.SendMessageReq) (*aidto.SendMessageResult, error) {
	return nil, errors.New("aiSessionsRenderStub: 用例不发消息")
}

type aiSessionsRenderProviders struct{}

func (aiSessionsRenderProviders) ListProviders(context.Context) ([]aidto.Provider, error) {
	return []aidto.Provider{}, nil
}

type aiSessionsRenderProvidersWithCard struct{ p aidto.Provider }

func (s aiSessionsRenderProvidersWithCard) ListProviders(context.Context) ([]aidto.Provider, error) {
	return []aidto.Provider{s.p}, nil
}

func newAISessionsPageTestRouter(t *testing.T, svc sessionServicePort) *web.Router {
	t.Helper()
	return newAISessionsPageTestRouterWithProviders(t, svc, aiSessionsRenderProviders{})
}

func newAISessionsPageTestRouterWithProviders(t *testing.T, svc sessionServicePort, providers providerLister) *web.Router {
	t.Helper()
	router, _ := newAISessionsPageTestRouterWithAccess(t, svc, providers, aiSessionsRenderAccess)
	return router
}

// 会话列表、供应商列表和卡片操作均按路由与方法授权。
var aiSessionsRenderAccess = map[string]bool{
	"GET /admin/ai/sessions": true, "GET /admin/ai/providers": true,
	"POST /api/ai/provider/save": true, "POST /api/ai/provider/status": true, "POST /api/ai/provider/delete": true,
}

func newAISessionsPageTestRouterWithAccess(t *testing.T, svc sessionServicePort, providers providerLister, allowed map[string]bool) (*web.Router, *httptest.ResponseRecorder) {
	t.Helper()

	logDir := filepath.Join(t.TempDir(), "logs")
	aiSessionsPageTestLogDirs.Store(t.Name(), logDir)
	if err := logger.Init(logger.Config{BaseDir: logDir}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = logger.Close() })
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatal(err)
	}

	// 页面渲染的请求事实由应用装配注入：测试按 routers 的同一方式接 CSRF 与 CanAccess 端口。
	pageview.SetAdminPort(pageview.AdminPort{
		CSRFToken: func(c *web.Ctx) string {
			tok, err := builtin.EnsureCSRFToken(c)
			if err != nil {
				return ""
			}
			return tok
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == "POST" && path == "/api/ai/provider/status" {
				return &pageview.Resource{Title: "切换状态"}
			}
			if method == "POST" && path == "/api/ai/provider/delete" {
				return &pageview.Resource{Title: "删除供应商"}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return allowed[method+" "+path]
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { t.Errorf("模板失败：%v", err) }))
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	// 生产在基础层挂请求取词作用域：模板的 t 来自执行期 VarMap（T7 后统一为 t）。
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	store := gsessions.NewCookieStore([]byte("ai-sessions-page-render-test-secret-32b"))
	router.Use(func(c *web.Ctx) {
		sess, err := store.Get(c.Request(), aiSessionsRenderSessionName)
		if err != nil {
			c.Next()
			return
		}
		c.Set("session", sess)
		c.Next()
	})
	router.Use(func(c *web.Ctx) {
		if raw, ok := c.Get("session"); ok {
			if s := raw.(*gsessions.Session); s != nil {
				s.Values["csrf_token"] = aiSessionsRenderCSRF
				if err := s.Save(c.Request(), c.Writer()); err != nil {
					t.Fatal(err)
				}
			}
		}

		c.Set("user_id", int64(101))
		c.Next()
	})
	handle := NewHandle(nil, AIPagePorts{SessionPort: svc, Providers: providers})

	aiRoutes := router.Scene(aiErrScene)
	aiRoutes.GET("/admin/ai/sessions", handle.SessionsPage)
	aiRoutes.GET("/admin/ai/providers", handle.ProvidersPage)
	if err := router.Group("/admin/ai").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router, httptest.NewRecorder()
}

func requestAISessionsPage(t *testing.T, svc sessionServicePort) *httptest.ResponseRecorder {
	t.Helper()
	return requestAISessionsPageLang(t, svc, "")
}

func requestAISessionsPageLang(t *testing.T, svc sessionServicePort, lang string) *httptest.ResponseRecorder {
	t.Helper()
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	target := "/admin/ai/sessions"
	if lang != "" {
		target += "?lang=" + lang
	}
	router := newAISessionsPageTestRouter(t, svc)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func requestAISessionsPageWithProviders(t *testing.T, svc sessionServicePort, providers providerLister) *httptest.ResponseRecorder {
	t.Helper()
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	router, rec := newAISessionsPageTestRouterWithAccess(t, svc, providers, aiSessionsRenderAccess)
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/ai/providers", nil))
	return rec
}

func TestAISessionsPageMainListFailureReturnsJSON(t *testing.T) {
	const rawErrText = `pq: relation "ai_sessions" does not exist (SQLSTATE 42P01)`

	stub := &aiSessionsRenderStub{listErr: errors.New(rawErrText)}
	rec := requestAISessionsPage(t, stub)
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主数据读不到应为 500，实际 %d：%s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("页面失败出口应为 HTML，得到 %q", ct)
	}

	for _, banned := range []string{`id="adminRail"`, `class="tabs ai-tabs"`} {
		if strings.Contains(body, banned) {
			t.Errorf("失败出口不该渲染页壳（出现 %q）：%s", banned, body)
		}
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Errorf("失败响应应带错误区标记 data-ui-error：%s", body)
	}
	if !strings.Contains(body, "系统内部错误，请稍后重试") {
		t.Errorf("失败响应应带归口文案：%s", body)
	}

	for _, forbidden := range []string{rawErrText, html.EscapeString(rawErrText), "ErrAIInternal"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("失败响应不应出现 %q", forbidden)
		}
	}

	if stub.usageCalls != 0 || stub.trendCalls != 0 || stub.optionsCalls != 0 {
		t.Errorf("失败时不该再取看板/趋势/筛选候选，实际 usage=%d trend=%d options=%d",
			stub.usageCalls, stub.trendCalls, stub.optionsCalls)
	}
}

func TestAISessionsPageMainListFailureRendersEnglishWhenTermPresent(t *testing.T) {

	i18n.InjectForTest(map[string]map[string]string{
		"uiInternalErr": {"en-US": "Internal server error, please try again later"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	const rawErrText = `pq: relation "ai_sessions" does not exist (SQLSTATE 42P01)`
	router := newAISessionsPageTestRouter(t, &aiSessionsRenderStub{listErr: errors.New(rawErrText)})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/ai/sessions?lang=en-US", nil))
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主数据读不到应为 500，实际 %d：%s", rec.Code, body)
	}
	if !strings.Contains(body, "Internal server error, please try again later") {
		t.Errorf("英文请求应出现词条译文：%s", body)
	}

	for _, forbidden := range []string{"系统内部错误，请稍后重试", rawErrText} {
		if strings.Contains(body, forbidden) {
			t.Errorf("英文请求不应出现 %q", forbidden)
		}
	}
}

func TestAISessionsPageMainListFailureFallsBackWhenTermMissing(t *testing.T) {
	const rawErrText = `pq: relation "ai_sessions" does not exist (SQLSTATE 42P01)`
	rec := requestAISessionsPageLang(t, &aiSessionsRenderStub{listErr: errors.New(rawErrText)}, "en-US")
	body := rec.Body.String()

	if !strings.Contains(body, "系统内部错误，请稍后重试") {
		t.Errorf("缺词条时应落中文兜底：%s", body)
	}
	for _, forbidden := range []string{"ErrAIInternal", rawErrText, html.EscapeString(rawErrText)} {
		if strings.Contains(body, forbidden) {
			t.Errorf("缺词条时不应出现 %q", forbidden)
		}
	}
}

func TestAISessionsPageWithoutReadAccessOmitsRows(t *testing.T) {
	stub := &aiSessionsRenderStub{rows: []aidto.Session{{ID: 7, Title: "受限会话"}}, total: 1}
	router, rec := newAISessionsPageTestRouterWithAccess(t, stub, aiSessionsRenderProviders{}, map[string]bool{})
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/ai/sessions", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "受限会话") {
		t.Fatalf("没有列表权限时不得渲染会话行，状态 %d", rec.Code)
	}
}

func TestAISessionsPageSuccessEmptyRendersList(t *testing.T) {
	rec := requestAISessionsPage(t, &aiSessionsRenderStub{})
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("空列表应是 200，实际 %d：%s", rec.Code, body)
	}
	if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "no-store") {
		t.Errorf("成功页不该带 no-store，得到 %q", cc)
	}
	for _, want := range []string{"还没有任何会话。"} {
		if !strings.Contains(body, want) {
			t.Errorf("空态页应含 %q", want)
		}
	}
	for _, forbidden := range []string{"badge-danger", "这一页的数据没能读出来", "系统内部错误，请稍后重试"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("成功空态页不该出现失败痕迹 %q", forbidden)
		}
	}
}

func TestAISessionsPageSuccessWithRowRendersRow(t *testing.T) {
	stub := &aiSessionsRenderStub{
		rows: []aidto.Session{{
			ID: 7, SessionKey: "sess-7", Title: "会话渲染样例", ProviderKey: "openai",
			ModelID: "gpt-x", Status: 1, EventCount: 3, ContextTokens: 1200,
			UpdateTime: utils.NewJSONTime(time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)),
		}},
		total: 1,
	}

	rec := requestAISessionsPage(t, stub)
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("有数据应是 200，实际 %d：%s", rec.Code, body)
	}
	for _, want := range []string{"会话渲染样例"} {
		if !strings.Contains(body, want) {
			t.Errorf("列表页应含 %q", want)
		}
	}
}

func TestAISessionsPageLoadFailureKeepsRawErrorInLog(t *testing.T) {
	rawErr := errors.New(`pq: relation "ai_sessions" does not exist (SQLSTATE 42P01)`)
	rec := requestAISessionsPage(t, &aiSessionsRenderStub{listErr: rawErr})

	body := rec.Body.String()
	for _, leaked := range []string{rawErr.Error(), html.EscapeString(rawErr.Error())} {
		if strings.Contains(body, leaked) {
			t.Fatalf("归口失败：原文进了页面：%s", body)
		}
	}

	if !aiSessionsTestLogHasRawError(t, rawErr) {
		t.Errorf("日志里没有 error=%q 的结构化记录 —— 归口变成了丢弃", rawErr.Error())
	}

	if aiSessionsTestLogHasRawError(t, errors.New(`pq: relation "never_happened_ai" does not exist`)) {
		t.Errorf("自检失败：本次没发生过的原文也被判定为命中")
	}
}

// 卡片操作逐项按权限渲染，授权的写控件可见，未授权的模型保存按钮不可见。
func TestAISessionsPageProviderCardExposesWriteControls(t *testing.T) {
	providers := aiSessionsRenderProvidersWithCard{p: aidto.Provider{
		ID: 11, ProviderKey: "openai", DisplayName: "样例供应商", Protocol: "openai", Status: 1, Version: 3,
	}}
	rec := requestAISessionsPageWithProviders(t, &aiSessionsRenderStub{}, providers)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("有供应商应是 200，实际 %d：%s", rec.Code, body)
	}

	for _, want := range []string{
		`method="post" action="/api/ai/provider/save"`,
		`method="post" action="/api/ai/provider/status"`,
		`method="post" action="/api/ai/provider/delete"`, `data-write-swap="delete"`,
		`id="ai-del-11"`, `form="ai-del-11"`, `data-write-target="#ai-provider-11"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("卡片缺少已授权写控件 %q", want)
		}
	}

	// 反证：这份按钮集里没有 POST /api/ai/provider/models/save，模型区的保存**按钮**必须不出现。
	// （表单元素本身是无条件渲染的骨架，靠按钮驱动提交；判据落在按钮上。）
	// 少了这条，「恒渲染」的实现也能让上面的断言通过。
	if strings.Contains(body, `class="btn btn-primary">保存模型目录`) {
		t.Error("按钮集里没有 POST /api/ai/provider/models/save，模型区的保存按钮不该渲染")
	}
}

// TestAISessionsPageProviderModelsButtonsGateTheirControls 是上一条的反向验证：
// 把模型区权限加进按钮集之后，保存表单与候选按钮必须出现。
func TestAISessionsPageProviderModelsButtonsGateTheirControls(t *testing.T) {
	providers := aiSessionsRenderProvidersWithCard{p: aidto.Provider{
		ID: 12, ProviderKey: "openai", DisplayName: "样例供应商", Protocol: "openai", Status: 1, Version: 4,
	}}
	buttons := map[string]bool{
		"GET /admin/ai/sessions": true, "GET /admin/ai/providers": true,
		"POST /api/ai/provider/save": true, "POST /api/ai/provider/status": true, "POST /api/ai/provider/delete": true,
		"POST /api/ai/provider/models/save": true, "POST /api/ai/provider/models/candidates": true,
	}
	router, rec := newAISessionsPageTestRouterWithAccess(t, &aiSessionsRenderStub{}, providers, buttons)
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/ai/providers", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("应是 200，实际 %d：%s", rec.Code, body)
	}

	for _, want := range []string{
		`method="post" action="/api/ai/provider/models/save"`,
		`method="post" action="/api/ai/provider/models/candidates"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("按钮集里有对应权限，页面应渲染 %q", want)
		}
	}
}

func TestAISessionsPageProviderCardBorrowsBaseKeys(t *testing.T) {
	providers := aiSessionsRenderProvidersWithCard{p: aidto.Provider{
		ID: 11, ProviderKey: "openai", DisplayName: "样例供应商", Protocol: "openai", Status: 1, Version: 3,
	}}
	rec := requestAISessionsPageWithProviders(t, &aiSessionsRenderStub{}, providers)
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("有供应商应是 200，实际 %d：%s", rec.Code, body)
	}

	// 保存表单是标准 原生 POST 写表单：页面侧 /admin 写路由已随双轨一起清退。
	const cardForm = `method="post" action="/api/ai/provider/save"`
	if !strings.Contains(body, "样例供应商") || !strings.Contains(body, cardForm) {
		t.Fatalf("供应商卡片没渲染出来（缺 %q 或卡片的保存表单）：%s", "样例供应商", body)
	}
	base := aiSessionsRenderBaseCSRF(t, body)
	if base == "" {
		t.Fatal("页面基座的 csrf_token 是空的 —— 会话里没有 token，本用例的断言无从成立")
	}
	values := aiSessionsRenderCSRFValues(body)
	if len(values) == 0 {
		t.Fatalf("页面里一个 csrf_token 隐藏域都没有：%s", body)
	}
	for _, v := range values {
		if v == "" {
			t.Errorf("存在空值的 csrf_token 隐藏域 —— 卡片借到的 csrf_token 是 nil")
		}
		if v != base {
			t.Errorf("隐藏域 csrf_token=%q 与页面基座值 %q 不一致", v, base)
		}
	}

	if got := aiSessionsRenderFirstCSRFValueAfter(body, cardForm); got != base {
		t.Errorf("卡片保存表单里的 csrf_token=%q，期望等于基座值 %q", got, base)
	}
}

func TestAISessionsPageFailureDoesNotRenderShell(t *testing.T) {
	rec := requestAISessionsPage(t, &aiSessionsRenderStub{listErr: errors.New("boom")})
	body := rec.Body.String()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("主数据失败应为 500，实际 %d：%s", rec.Code, body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("页面失败出口应为 HTML，得到 %q", ct)
	}
	for _, banned := range []string{"csrf_token", "<form", `id="adminRail"`, `class="tabs ai-tabs"`} {
		if strings.Contains(body, banned) {
			t.Errorf("失败出口不该渲染页壳（出现 %q）：%s", banned, body)
		}
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Errorf("失败响应应带错误区标记 data-ui-error：%s", body)
	}
}

func aiSessionsRenderBaseCSRF(t *testing.T, body string) string {
	t.Helper()
	const marker = `<meta name="csrf-token" content="`
	i := strings.Index(body, marker)
	if i < 0 {
		t.Fatalf("页面里没有 csrf-token 元标签 —— 基座没注入 csrf_token：%s", body)
	}
	rest := body[i+len(marker):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		t.Fatalf("csrf-token 元标签 值没有结束引号")
	}
	return rest[:j]
}

func aiSessionsRenderCSRFValues(body string) []string {
	const marker = `name="csrf_token" value="`
	var out []string
	rest := body
	for {
		i := strings.Index(rest, marker)
		if i < 0 {
			return out
		}
		rest = rest[i+len(marker):]
		j := strings.Index(rest, `"`)
		if j < 0 {
			return out
		}
		out = append(out, rest[:j])
		rest = rest[j:]
	}
}

func aiSessionsRenderFirstCSRFValueAfter(s, from string) string {
	const marker = `name="csrf_token" value="`
	start := 0
	if from != "" {
		i := strings.Index(s, from)
		if i < 0 {
			return ""
		}
		start = i
	}
	i := strings.Index(s[start:], marker)
	if i < 0 {
		return ""
	}
	rest := s[start+i+len(marker):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func aiSessionsTestLogDir(t *testing.T) string {
	t.Helper()
	value, ok := aiSessionsPageTestLogDirs.Load(t.Name())
	if !ok {
		t.Fatalf("用例 %s 尚未装配测试路由，日志目录未知", t.Name())
	}
	return value.(string)
}

func aiSessionsTestLogHasRawError(t *testing.T, rawErr error) bool {
	t.Helper()
	want := rawErr.Error()
	root := aiSessionsTestLogDir(t)
	found := false
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		if !strings.Contains(filepath.ToSlash(path), "/ai/") {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var record map[string]any
			if json.Unmarshal([]byte(line), &record) != nil {
				continue
			}
			if got, ok := record["error"].(string); ok && got == want {
				found = true
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("遍历日志目录 %s 失败：%v", root, err)
	}
	return found
}

type forbiddenProviderQuery struct{ t *testing.T }

func (f forbiddenProviderQuery) ListProviders(context.Context) ([]aidto.Provider, error) {
	f.t.Fatal("会话列表不应读取供应商配置")
	return nil, nil
}

func TestAISessionListScopeAndQueries(t *testing.T) {
	for _, detail := range []bool{false, true} {
		stub := &aiSessionsRenderStub{rows: []aidto.Session{{ID: 11, Title: "受限会话"}}, total: 1}
		allowed := map[string]bool{"GET /admin/ai/sessions": true, "GET /api/ai/session/get": true, "GET /api/ai/session/events": detail}
		router, rec := newAISessionsPageTestRouterWithAccess(t, stub, forbiddenProviderQuery{t}, allowed)
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/ai/sessions?provider=a%2Bb&provider=c%26d&model=m1&model=m2", nil))
		body := html.UnescapeString(rec.Body.String())
		if rec.Code != http.StatusOK || !strings.Contains(body, "受限会话") || strings.Contains(body, "/admin/ai/sessions/detail?") != detail {
			t.Fatalf("详情权限 %v，状态 %d，正文 %s", detail, rec.Code, body)
		}
		if detail && !strings.Contains(body, "provider=a%2Bb&provider=c%26d&model=m1&model=m2") {
			t.Fatal("详情链接丢失多选筛选")
		}
		if stub.usageCalls != 0 || stub.trendCalls != 0 || stub.optionsCalls != 1 {
			t.Fatal("列表只应读取本页行与筛选项")
		}
	}
}

func TestAISessionRowFailureDoesNotShowZero(t *testing.T) {
	for _, stub := range []*aiSessionsRenderStub{{usageErr: errors.New("usage unavailable")}, {callsErr: errors.New("calls unavailable")}} {
		stub.rows = []aidto.Session{{ID: 7, Title: "失败行"}}
		stub.total = 1
		rec := requestAISessionsPage(t, stub)
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "失败行") {
			t.Fatalf("行统计错误不得伪装成零，状态 %d", rec.Code)
		}
	}
}
