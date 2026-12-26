package feature

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/web"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsenums "go_wp/internal/module/analytics/enums"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/auth"
	pageview "go_wp/pkg/view"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

const (
	collectPath = "/analytics/collect"
	summaryPath = "/api/analytics/summary"
	testPepper  = "analytics-test-pepper"

	testUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36"
)

type analyticsFixture struct {
	engine    *web.Router
	svc       analyticscontract.AnalyticsService
	db        *gorm.DB
	projectID string
	siteID    string
}

func newAnalyticsFixture(t *testing.T) *analyticsFixture {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if err := schema.Apply(db); err != nil {
		t.Fatalf("执行生产数据种子失败: %v", err)
	}
	if db == nil {
		return nil
	}
	loadProductionGlossary(t, db)
	projects := projectservice.NewService(db)
	project, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "访问统计测试工程"})
	if err != nil {
		t.Fatalf("创建测试工程失败: %v", err)
	}
	defaultSite, err := projectservice.NewSiteService(db, nil).GetDefaultSite(context.Background(), project.ID)
	if err != nil {
		t.Fatalf("读取测试工程默认站点失败: %v", err)
	}
	engine := web.New(nil)

	// 打点盐由会话密钥派生：装配期只取会话密钥这一事实，盐的解析在模块内。
	if err := auth.Init(auth.Config{SessionSecret: testPepper}); err != nil {
		t.Fatalf("初始化会话密钥失败: %v", err)
	}
	// 盐与任务归启动层：这里按启动层的顺序显式构造服务，再交成品给路由。
	salt, _ := analyticsservice.ResolveAnonSalt("", auth.SessionSecret())
	svc := analyticsservice.NewService(db, projects, salt)
	pageview.InstallOnRouter(engine)
	engine.Scene("analytics").JSON().GET("/api/analytics/summary", analyticshttp.NewHandle(svc, nil).Summary)
	engine.POST("/analytics/collect", web.NoStore, analyticshttp.NewHandle(svc, nil).Collect)
	return &analyticsFixture{engine: engine, svc: svc, db: db, projectID: project.ID, siteID: defaultSite.ID}
}

func (f *analyticsFixture) postCollectWithScope(t *testing.T, projectID, siteID string, form url.Values, ua string) *httptest.ResponseRecorder {
	t.Helper()
	router := web.New(nil)
	router.POST(collectPath, web.NoStore, func(c *web.Ctx) {
		if projectID != "" {
			c.Set(builtin.SiteProjectIDKey, projectID)
		}
		if siteID != "" {
			c.Set(builtin.SiteIDKey, siteID)
		}
		c.Next()
	}, analyticshttp.NewHandle(f.svc, nil).Collect)
	req := httptest.NewRequest(http.MethodPost, collectPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func (f *analyticsFixture) postCollect(t *testing.T, form url.Values, ua string) *httptest.ResponseRecorder {
	t.Helper()
	return f.postCollectWithScope(t, f.projectID, f.siteID, form, ua)
}

type viewRow struct {
	SiteID       *string
	Path         string
	Lang         string
	SessionID    string
	VisitorHash  string
	ReferrerHost string
	UAClass      string
	IPHash       string
}

func (f *analyticsFixture) rows(t *testing.T) []viewRow {
	t.Helper()
	if flusher, ok := f.svc.(interface{ Flush(context.Context) error }); ok {
		_ = flusher.Flush(context.Background())
	}
	var out []viewRow
	if err := f.db.Table("page_views").Where("project_id = ?", f.projectID).
		Order("id ASC").Find(&out).Error; err != nil {
		t.Fatalf("读取 page_views 失败: %v", err)
	}
	return out
}

func TestAnalyticsCollectStoresAnonymizedView(t *testing.T) {
	f := newAnalyticsFixture(t)
	rec := f.postCollect(t, url.Values{
		"path":     {"/product?id=42&utm_source=ad"},
		"lang":     {"zh-CN"},
		"referrer": {"https://ref.example.com/landing?x=1"},
		"session":  {"s1712345678"},
		"visitor":  {"v1700000000-3"},
	}, testUA)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("打点应回 204，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	rows := f.rows(t)
	if len(rows) != 1 {
		t.Fatalf("应落库 1 行，实际 %d 行", len(rows))
	}
	row := rows[0]
	if row.SiteID == nil || *row.SiteID != f.siteID {
		t.Errorf("站点归属应为可信 SiteID %q，实际 %v", f.siteID, row.SiteID)
	}
	if row.Path != "/product" {
		t.Errorf("路径应截掉查询串，实际 %q", row.Path)
	}
	if row.Lang != "zh-CN" {
		t.Errorf("语言应落库，实际 %q", row.Lang)
	}
	if row.UAClass != "desktop" {
		t.Errorf("UA 分类应为 desktop，实际 %q", row.UAClass)
	}
	if row.ReferrerHost != "ref.example.com" {
		t.Errorf("来源应只留域名，实际 %q", row.ReferrerHost)
	}
	if row.IPHash == "" || row.VisitorHash == "" || row.SessionID == "" {
		t.Fatalf("匿名标识应已哈希落库: %+v", row)
	}
	for _, plain := range []string{"s1712345678", "v1700000000-3", "192.0.2.1"} {
		if row.SessionID == plain || row.VisitorHash == plain || row.IPHash == plain {
			t.Errorf("落库了明文标识 %q: %+v", plain, row)
		}
	}
}

func TestAnalyticsCollectDropsSpoofedBodyWithoutTrustedScope(t *testing.T) {
	f := newAnalyticsFixture(t)
	req := httptest.NewRequest(http.MethodPost, collectPath, strings.NewReader(url.Values{
		"projectId": {f.projectID},
		"path":      {"/spoofed"},
		"visitor":   {"v-spoof"},
		"session":   {"s-spoof"},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", testUA)
	rec := httptest.NewRecorder()
	f.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("缺少可信 SiteScope 时打点应回 204，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("缺少可信 SiteScope 时应回 Cache-Control: no-store，实际 %q", cc)
	}
	if rows := f.rows(t); len(rows) != 0 {
		t.Fatalf("缺少可信 SiteScope 且伪造 projectId 时不应写入 page_views，实际写了 %d 行: %+v", len(rows), rows)
	}
}

func TestAnalyticsCollectSilentlyDropsBadInput(t *testing.T) {
	f := newAnalyticsFixture(t)
	bad := []struct {
		projectID string
		siteID    string
		form      url.Values
	}{
		{"not-a-uuid", f.siteID, url.Values{"path": {"/a"}}},
		{"", f.siteID, url.Values{"path": {"/a"}}},
		{f.projectID, "", url.Values{"path": {"/a"}}},
		{f.projectID, f.siteID, url.Values{"path": {"about"}}},
		{f.projectID, f.siteID, url.Values{"path": {""}}},
	}
	for i, tc := range bad {
		rec := f.postCollectWithScope(t, tc.projectID, tc.siteID, tc.form, testUA)

		if rec.Code != http.StatusNoContent {
			t.Errorf("第 %d 个坏请求应回 204，实际 %d", i, rec.Code)
		}
	}
	if rows := f.rows(t); len(rows) != 0 {
		t.Fatalf("坏请求不该写库，实际写了 %d 行: %+v", len(rows), rows)
	}

	huge := url.Values{"path": {"/" + strings.Repeat("x", 200<<10)}}
	if rec := f.postCollect(t, huge, testUA); rec.Code != http.StatusNoContent {
		t.Errorf("超长报文应回 204，实际 %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, collectPath, strings.NewReader("%zz%%%"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Errorf("乱码报文应回 204，实际 %d", rec.Code)
	}
}

func TestAnalyticsSummaryAggregates(t *testing.T) {
	f := newAnalyticsFixture(t)
	collect := func(path, visitor string) {
		t.Helper()
		rec := f.postCollect(t, url.Values{
			"path": {path}, "visitor": {visitor}, "session": {"s1"},
		}, testUA)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("打点失败: %d", rec.Code)
		}
	}
	collect("/", "v1")
	collect("/", "v2")
	collect("/about", "v1")

	res, err := f.svc.Summary(context.Background(), &analyticscontract.SummaryReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("Summary 失败: %v", err)
	}
	if res.Total != 3 {
		t.Errorf("总浏览数应为 3，实际 %d", res.Total)
	}
	if res.Visitors != 2 {
		t.Errorf("独立访客应为 2（v1 / v2），实际 %d", res.Visitors)
	}
	if len(res.Daily) != 1 || res.Daily[0].Views != 3 {
		t.Errorf("按天聚合应只有今天一行且浏览数为 3，实际 %+v", res.Daily)
	}
	if len(res.Paths) != 2 || res.Paths[0].Path != "/" || res.Paths[0].Views != 2 {
		t.Errorf("按路径聚合应以 / 开头且浏览数为 2，实际 %+v", res.Paths)
	}
	if res.PathTotal != 2 {
		t.Errorf("路径总数应为 2，实际 %d", res.PathTotal)
	}

	rec := httptest.NewRecorder()
	f.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, summaryPath+"?projectId="+f.projectID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("只读接口应回 200，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v（body=%s）", err, rec.Body.String())
	}
	if body.Data.Total != 3 {
		t.Errorf("接口返回的总浏览数应为 3，实际 %d", body.Data.Total)
	}

	rec = httptest.NewRecorder()
	f.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, summaryPath, nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("缺工程 id 应回 400，实际 %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	f.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		summaryPath+"?projectId="+f.projectID+"&from=2026-05-01&to=2026-01-01", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("起止颠倒应回 400，实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), analyticsenums.ErrInvalidRange) {
		t.Errorf("错误响应泄漏裸 key：%s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "时间范围不合法") {
		t.Errorf("起止颠倒应显示生产词库译文，实际 %s", rec.Body.String())
	}

	other, err := f.svc.Summary(context.Background(), &analyticscontract.SummaryReq{
		ProjectID: "2f1a4c0e-0000-4000-8000-0000000000ff",
	})
	if err != nil {
		t.Fatalf("其他工程查询失败: %v", err)
	}
	if other.Total != 0 {
		t.Errorf("其他工程不该看到本工程的浏览数，实际 %d", other.Total)
	}
}

// 合法 UUID 必须照常走完聚合链路 —— 形状校验只挡传错的参数，不挡正常调用。
// 与 TestSummaryRejectsMalformedProjectID 配对：一个证明坏形状在 service 就被
// 拒成参数错误，另一个证明好形状没有被这道守卫误伤。
func TestAnalyticsSummaryAcceptsWellFormedProjectID(t *testing.T) {
	f := newAnalyticsFixture(t)

	rec := f.postCollect(t, url.Values{
		"path": {"/ok"}, "visitor": {"v1"}, "session": {"s1"},
	}, testUA)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("打点失败: %d", rec.Code)
	}

	res, err := f.svc.Summary(context.Background(), &analyticscontract.SummaryReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("合法 UUID 不该被形状校验拦下: %v", err)
	}
	if res.Total != 1 {
		t.Errorf("合法 UUID 应正常聚合，总浏览数应为 1，实际 %d", res.Total)
	}
}

// 页面入口同源：?project=<非法串> 必须在 Summary 这一步被拒成 400，
// 不能下发给 PG 让 uuid 列解析失败、被出口当内部错误（500）。
func TestAnalyticsPageRejectsMalformedProjectInSummary(t *testing.T) {
	f := newAnalyticsFixture(t)

	_, err := f.svc.Summary(context.Background(), &analyticscontract.SummaryReq{ProjectID: "not-a-uuid"})
	if !errors.Is(err, analyticsenums.Err(analyticsenums.ErrInvalidParam)) {
		t.Fatalf("非法 project 形状应报参数错误，实际 %v", err)
	}
	if got := analyticsenums.StatusOf(analyticsenums.ErrInvalidParam); got != http.StatusBadRequest {
		t.Errorf("参数错误应映射 400，实际 %d", got)
	}
}

// TestAnalyticsStorefrontTrails 刷新计浏览量但不能重复轨迹，回访不增加访客，标识不出后台。
func TestAnalyticsStorefrontTrails(t *testing.T) {
	f := newAnalyticsFixture(t)
	for _, step := range [][3]string{{"v1", "a", "/shop?token=hidden"}, {"v1", "a", "/shop"}, {"v2", "a", "/other"}, {"v1", "a", "/product"}, {"v1", "b", "/shop"}} {
		if r := f.postCollect(t, url.Values{"visitor": {step[0]}, "session": {step[1]}, "path": {step[2]}}, testUA); r.Code != 204 {
			t.Fatal(r.Code)
		}
	}
	res, err := f.svc.Summary(t.Context(), &analyticscontract.SummaryReq{ProjectID: f.projectID, IncludeTrails: true})
	if err != nil || res.Total != 5 || res.Visitors != 2 || len(res.Paths) != 3 || res.Paths[0].Path != "/shop" || res.Paths[0].Views != 3 || res.Paths[0].Visitors != 1 || len(res.Trails) != 3 {
		t.Fatalf("汇总异常：%+v %v", res, err)
	}
	for i, want := range []string{"/shop", "/shop,/product", "/other"} {
		if got := strings.Join(res.Trails[i].Paths, ","); got != want {
			t.Fatalf("轨迹 %d: %q，预期 %q", i, got, want)
		}
	}
	raw, err := json.Marshal(res)
	if err != nil || strings.Contains(string(raw), "Trails") || strings.Contains(string(raw), "hidden") {
		t.Fatal("明细不应穿透公开汇总")
	}
}

// TestAnalyticsTrailIsolation 同一标识在不同工程不能关联；无标识请求只计 PV。
func TestAnalyticsTrailIsolation(t *testing.T) {
	f := newAnalyticsFixture(t)
	other, err := projectservice.NewService(f.db).Create(t.Context(), &projectdto.CreateReq{Name: "另一站点"})
	if err != nil {
		t.Fatal(err)
	}
	otherSite, err := projectservice.NewSiteService(f.db, nil).GetDefaultSite(t.Context(), other.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range []struct {
		projectID string
		siteID    string
	}{
		{f.projectID, f.siteID},
		{other.ID, otherSite.ID},
	} {
		if r := f.postCollectWithScope(t, sc.projectID, sc.siteID, url.Values{"visitor": {"same"}, "session": {"same-session"}, "path": {"/shop#secret"}}, testUA); r.Code != 204 {
			t.Fatal(r.Code)
		}
	}
	if r := f.postCollect(t, url.Values{"path": {"/private"}}, testUA); r.Code != 204 {
		t.Fatal(r.Code)
	}
	first := f.rows(t)
	second := *f
	second.projectID = other.ID
	rows := second.rows(t)
	if len(first) != 2 || len(rows) != 1 || first[0].VisitorHash == rows[0].VisitorHash || first[0].SessionID == rows[0].SessionID || first[1].VisitorHash != "" || first[1].SessionID != "" {
		t.Fatal("匿名标识串站或无 Cookie 访问被合并")
	}
	res, err := f.svc.Summary(t.Context(), &analyticscontract.SummaryReq{ProjectID: f.projectID, IncludeTrails: true})
	if err != nil || res.Total != 2 || res.Visitors != 1 || len(res.Trails) != 1 || strings.Join(res.Trails[0].Paths, ",") != "/shop" {
		t.Fatalf("工程轨迹隔离失败：%+v %v", res, err)
	}
}
