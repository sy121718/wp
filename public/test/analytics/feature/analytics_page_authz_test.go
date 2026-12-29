package feature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsenums "go_wp/internal/module/analytics/enums"
	analyticshttp "go_wp/internal/module/analytics/http"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pkgcasbin "go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

// 页面 GET 未获授权时，mw.PageAuthz 将鉴权错误交给共享出口，按页面协议返回 403 HTML。
// 这里用真实生产迁移 + 真实 seed 库 + 真实 casbin 策略跑完整链路。
const analyticsAuthzTestUserID int64 = 4242

// authzProjects 只满足页面入口对工程列表的需求；鉴权用例不关心统计数字。
type authzProjects struct{}

func (authzProjects) List(_ context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}}, nil
}

// authzFailingSummary 让 Summary 直接返回给定错误：本组用例验证出口，不验证数字。
type authzFailingSummary struct {
	err error
}

func (f authzFailingSummary) Summary(_ context.Context, _ *analyticsdto.SummaryReq) (*analyticscontract.SummaryResp, error) {
	return nil, f.err
}

// authzAnalytics 让 Summary 返回空结果：本组用例只验证出口，不验证数字。
type authzAnalytics struct {
}

func (authzAnalytics) Summary(_ context.Context, _ *analyticsdto.SummaryReq) (*analyticscontract.SummaryResp, error) {
	return &analyticscontract.SummaryResp{}, nil
}

// loadProductionGlossary 把系统数据装载后真的落进 sys_i18n 的词条装进 i18n，
// 让错误出口按**生产词库**取词。
//
// 为什么要单独一步：schema.Apply 只是把词条写进库，并不等于词库已加载 —— 进程启动时
// 由 i18n 组件从库读入内存。只装库而不装载，出口会退成归口文案，
// 那样断言「声明 key 的译文上屏」是假绿。
func loadProductionGlossary(t *testing.T, db *gorm.DB) {
	t.Helper()

	var terms []struct {
		Key   string `gorm:"column:item_key"`
		Lang  string
		Value string `gorm:"column:item_value"`
	}
	if err := db.Table("sys_i18n").
		Select("item_key", "lang", "item_value").
		Where("status = ?", 1).
		Find(&terms).Error; err != nil {
		t.Fatalf("读取生产词库失败：%v", err)
	}
	data := make(map[string]map[string]string, len(terms))
	for _, term := range terms {
		if data[term.Key] == nil {
			data[term.Key] = make(map[string]string, 2)
		}
		data[term.Key][term.Lang] = term.Value
	}
	i18n.InjectForTest(data, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
}

func newAnalyticsAuthzEnv(t *testing.T) *gorm.DB {
	t.Helper()

	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Fatal("NewMigratedPGTestDB 返回 nil：没有拿到真实 PostgreSQL 库")
	}
	// 生产链路里结构与系统数据一起载入（cmd/main.go 与 routers 装配两处都会载入）；
	// 只建结构会让权限点/菜单词条缺失，403 的判定就不是生产事实。
	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行业务 seed 失败: %v", err)
	}
	loadProductionGlossary(t, db)
	if err := pkgcasbin.InitCasbin(db); err != nil {
		t.Fatalf("初始化 Casbin 失败: %v", err)
	}
	t.Cleanup(func() { _ = pkgcasbin.Close() })
	return db
}

func newAnalyticsAuthzEngine(t *testing.T) *web.Router {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "internal", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Use(func(c *web.Ctx) {
		c.Next()
		for _, err := range c.Errors() {
			t.Errorf("页面渲染错误: %v", err)
		}
	})
	engine.Use(func(c *web.Ctx) {
		c.Set("user_id", analyticsAuthzTestUserID)
		c.Next()
	})
	pageview.InstallOnRouter(engine)
	engine.Scene("analytics").Page().GET("/admin/seo",
		mw.PageAuthzAs("/api/seo/audit", http.MethodPost),
		analyticshttp.NewHandle(nil, authzProjects{}).SEOPage)
	if err := engine.Group("/admin/seo").BindViews(); err != nil {
		t.Fatalf("绑定 SEO 页面视图失败: %v", err)
	}
	return engine
}

func TestAnalyticsPagesReturnHTML403WithoutPolicy(t *testing.T) {
	newAnalyticsAuthzEnv(t)
	engine := newAnalyticsAuthzEngine(t)

	for _, target := range []string{"/admin/seo"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Accept-Language", "zh-CN")
		engine.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s：无策略时应给 403，实际 %d：%s", target, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Errorf("%s：403 必须是 HTML，实际 Content-Type=%q", target, ct)
		}
		body := rec.Body.String()
		if strings.TrimSpace(body) == "" {
			t.Errorf("%s：403 应输出安全错误页面内容", target)
		}
		if strings.Contains(body, "演示站") {
			t.Errorf("%s：无权时不该渲染业务页面内容：%s", target, body)
		}
		for _, bad := range []string{"sysErrNoPerm", "ErrUserInfoMiss", "admin.err."} {
			if strings.Contains(body, bad) {
				t.Errorf("%s：不该把裸 key 交给前端（%q）：%s", target, bad, body)
			}
		}
	}
}

func TestSEOPageRendersAfterPolicyGranted(t *testing.T) {
	db := newAnalyticsAuthzEnv(t)
	engine := newAnalyticsAuthzEngine(t)

	sub := strconv.FormatInt(analyticsAuthzTestUserID, 10)
	if err := db.Exec(`INSERT INTO sys_casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
		VALUES ('p', ?, '/api/seo/audit', 'POST', 'seo:audit', '', '')
		ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING`, sub).Error; err != nil {
		t.Fatalf("补写策略失败: %v", err)
	}
	if err := pkgcasbin.ReloadPolicy(); err != nil {
		t.Fatalf("重载策略失败: %v", err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/seo?project=p-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("有策略后应 200 渲染，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "</html>") {
		t.Fatal("页面必须渲染完整（缺 </html>）")
	}
}

// 未登录（没有 user_id）是 401，不是 403：身份缺失与权限不足是两件事。
func TestSEOPageWithoutIdentityReturnsHTML401(t *testing.T) {
	newAnalyticsAuthzEnv(t)

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "internal", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene("analytics").Page().GET("/admin/seo",
		mw.PageAuthzAs("/api/seo/audit", http.MethodPost),
		summaryHandle(authzAnalytics{}, authzProjects{}).SEOPage)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/seo", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("没有身份时应给 401，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("401 必须是 HTML，实际 Content-Type=%q", ct)
	}
	if strings.TrimSpace(rec.Body.String()) == "" {
		t.Errorf("401 应输出安全错误内容")
	}
}

// 带 Tail 的业务错误：出口保留**传入的事实** —— 声明状态码不变，Tail 不被吞掉。
// 这里造一条 analytics 域内的带 Tail 错误（ErrDetail），只证明出口透传，不新增生产 404。
func TestAnalyticsSummaryKeepsDeclaredStatusAndTail(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		analyticsenums.ErrInvalidRange: {"zh-CN": "时间范围不合法"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.Scene("analytics").JSON().GET("/api/analytics/summary", summaryHandle(authzFailingSummary{
		err: analyticsenums.ErrDetail(analyticsenums.ErrInvalidRange, "from 晚于 to"),
	}, nil).Summary)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/analytics/summary?projectId=p-1", nil)
	req.Header.Set("Accept-Language", "zh-CN")
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("带 Tail 的业务错误仍应按声明给 400，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "时间范围不合法") {
		t.Errorf("声明 key 的译文要上屏：%s", body)
	}
	// 明细不进主 message：出口只把受控编码的 Tail 提取到 data.details，
	// 明文 tail 一律丢弃（见 pkg/response/errdetail.go）。这里断言的是「没混进 message」。
	if strings.Contains(body, "from 晚于 to") {
		t.Errorf("明细不该拼进主 message：%s", body)
	}
	if strings.Contains(body, analyticsenums.ErrInvalidRange) {
		t.Errorf("不该把裸 key 当 message：%s", body)
	}
}

// 状态码透传：service 用 facing.WithStatus 声明的 403 / 404，必须原样从
// **真实 Summary handler** 出去 —— 出口只认声明里的状态，不自己分类、不改判。
//
// 注意这里**不新增生产业务**：用的都是本模块已有的错误 key，只是给它挂上不同的
// 声明状态，验证「出口保留调用方传入的事实」。
func TestAnalyticsSummaryPassesThroughDeclaredStatus(t *testing.T) {
	newAnalyticsAuthzEnv(t) // 只为装载生产词库与 seed，本组用例不碰 casbin 判定

	cases := []struct {
		name   string
		status int
	}{
		{"声明 403", http.StatusForbidden},
		{"声明 404", http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := web.New(nil)
			pageview.InstallOnRouter(engine)

			declared := facing.WithStatus(
				analyticsenums.Err(analyticsenums.ErrInvalidParam), tc.status)
			engine.Scene("analytics").JSON().GET("/api/analytics/summary",
				summaryHandle(authzFailingSummary{err: declared}, nil).Summary)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/analytics/summary?projectId=p-1", nil)
			req.Header.Set("Accept-Language", "zh-CN")
			engine.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Fatalf("%s：出口应保留声明状态 %d，实际 %d：%s", tc.name, tc.status, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
				t.Errorf("%s：必须是 JSON，实际 Content-Type=%q", tc.name, ct)
			}
			body := rec.Body.String()
			if strings.Contains(body, analyticsenums.ErrInvalidParam) {
				t.Errorf("%s：不该把裸 key 当 message：%s", tc.name, body)
			}
			// 生产词库已装载，声明的 key 必须取到译文而不是归口兜底。
			if !strings.Contains(body, "请求参数无效") {
				t.Errorf("%s：应按生产词库取到 ErrInvalidParam 的译文，实际 %s", tc.name, body)
			}
			if !strings.Contains(body, `"message"`) {
				t.Errorf("%s：必须给 message：%s", tc.name, body)
			}
		})
	}
}

func summaryHandle(reader analyticscontract.TrafficReader, projects projectcontract.ProjectLister) *analyticshttp.Handle {
	h := analyticshttp.NewHandle(nil, projects)
	h.LoadSummary = reader.Summary
	return h
}
