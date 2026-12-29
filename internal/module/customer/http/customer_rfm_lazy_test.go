package customerhttp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type fakeGrowthOverviewStub struct{}

func (fakeGrowthOverviewStub) CustomerGrowthByRange(_ context.Context, _ *orderdto.CustomerGrowthReq) (*orderdto.CustomerGrowthResp, error) {
	return &orderdto.CustomerGrowthResp{OrderingCustomers: 10, NewCustomers: 4, ReturningCustomers: 6}, nil
}

func (fakeGrowthOverviewStub) CustomerGrowthTrendByRange(_ context.Context, _ *orderdto.CustomerGrowthTrendReq) (*orderdto.CustomerGrowthTrendResp, error) {
	return &orderdto.CustomerGrowthTrendResp{Grain: "day"}, nil
}

func TestCustomerOverviewLazyRfmDoesNotPrefetch(t *testing.T) {
	sample := rfmSample()
	sample.Dimensions = []*orderdto.CustomerRfmDimension{
		{Key: "recency", Buckets: []*orderdto.CustomerRfmBucket{{Score: 5, Customers: 2}}},
		{Key: "frequency", Buckets: []*orderdto.CustomerRfmBucket{{Score: 5, Customers: 1}}},
		{Key: "monetary", Buckets: []*orderdto.CustomerRfmBucket{{Score: 5, Customers: 2}}},
	}
	sample.ScoreSeries = []*orderdto.CustomerRfmScoreRow{{Score: 5, Recency: 2, Frequency: 1, Monetary: 2}}
	rfm := &fakeRfmReader{res: sample}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: customerListSample()},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerGrowthReader: fakeGrowthOverviewStub{}, CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)
	engine.Use(templates.FailedRenderMiddleware(func(_ *web.Ctx, err error) { t.Logf("RENDER ERR: %v", err) }))
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodGet && path == "/admin/customers/overview/rfm"
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	engine.Group("").Page().GET("/admin/customers/overview", h.CustomerOverviewPage)
	engine.Group("").Fragment().GET("/admin/customers/overview/rfm", h.CustomerRfmPanelFragment)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 1. 首屏 GET 绝不预取 CustomerRfmByRange。
	recPage := httptest.NewRecorder()
	engine.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/customers/overview?range=month", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("客户概览页应 200，实际 %d: %s", recPage.Code, recPage.Body.String())
	}
	if rfm.call != 0 {
		t.Fatalf("首屏不应预取 RFM：rfm.call=%d", rfm.call)
	}
	if !strings.Contains(recPage.Body.String(), `data-read-trigger="tab"`) ||
		!strings.Contains(recPage.Body.String(), `/admin/customers/overview/rfm`) {
		t.Fatalf("客户概览页缺少 RFM tab 懒加载占位")
	}

	// 2. 激活页签请求片段时才查 1 次并渲染复用 stacked-svg + compare-chart。
	recFrag := httptest.NewRecorder()
	engine.ServeHTTP(recFrag, httptest.NewRequest(http.MethodGet, "/admin/customers/overview/rfm?from=2026-12-01&to=2026-12-10", nil))
	if recFrag.Code != http.StatusOK || rfm.call != 1 {
		t.Fatalf("RFM 片段应 200 且查 1 次：code=%d calls=%d body=%s", recFrag.Code, rfm.call, recFrag.Body.String())
	}
	if rfm.got == nil || rfm.got.From != "2026-12-01" || rfm.got.To != "2026-12-10" {
		t.Fatalf("RFM 查询日期参数未透传: %+v", rfm.got)
	}
	if !strings.Contains(recFrag.Body.String(), `class="stacked-svg"`) ||
		!strings.Contains(recFrag.Body.String(), `data-compare-chart`) {
		t.Fatalf("RFM 片段缺少复用 stacked-svg 或 compare-chart: %s", recFrag.Body.String())
	}

	// 3. 查询失败返回真实 500 状态（不静默返回空）。
	rfm.err = errors.New("rfm db failed")
	recErr := httptest.NewRecorder()
	engine.ServeHTTP(recErr, httptest.NewRequest(http.MethodGet, "/admin/customers/overview/rfm?from=2026-12-01&to=2026-12-10", nil))
	if recErr.Code < 500 {
		t.Fatalf("RFM 查询失败应返回 5xx，实际 %d: %s", recErr.Code, recErr.Body.String())
	}
}

func TestCustomerOverviewRfmFollowsRenderedURLWithSecondProject(t *testing.T) {
	projects := []projectcontract.ProjectResp{
		{ID: "p1", Name: "工程一"},
		{ID: "p2", Name: "工程二"},
	}
	sample := rfmSample()
	sample.ProjectID = "p2"
	sample.Dimensions = []*orderdto.CustomerRfmDimension{
		{Key: "recency", Buckets: []*orderdto.CustomerRfmBucket{{Score: 5, Customers: 2}}},
	}
	rfm := &fakeRfmReader{res: sample}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: customerListSample()},
		Projects: fakeProjects{items: projects},
		Orders:   customerTestOrders{CustomerGrowthReader: fakeGrowthOverviewStub{}, CustomerRfmReader: rfm},
	})
	engine := newCustomerTestEngine(h)
	engine.Use(templates.FailedRenderMiddleware(func(_ *web.Ctx, err error) { t.Logf("RENDER ERR: %v", err) }))
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodGet && path == "/admin/customers/overview/rfm"
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	engine.Group("").Page().GET("/admin/customers/overview", h.CustomerOverviewPage)
	engine.Group("").Fragment().GET("/admin/customers/overview/rfm", h.CustomerRfmPanelFragment)
	engine.Group("").Page().GET("/admin/customers/rfm", h.CustomerRfmPage)
	engine.Group("").Page().GET("/admin/customers", h.CustomersPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 1. 请求明确选择第二个工程 p2 的概览页。
	recPage := httptest.NewRecorder()
	engine.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/customers/overview?project=p2&from=2026-12-01&to=2026-12-10", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("概览页应 200，实际 %d", recPage.Code)
	}
	readURL := regexp.MustCompile(`data-read-src="([^"]*/admin/customers/overview/rfm[^"]*)"`)
	m := readURL.FindStringSubmatch(recPage.Body.String())
	if len(m) < 2 {
		t.Fatalf("未从渲染 HTML 提取到 RFM data-read-src 地址")
	}
	fragURL := html.UnescapeString(m[1])

	// 2. 原样跟随提取的 data-read-src 地址（测试不手工补 project 参数）。
	recFrag := httptest.NewRecorder()
	engine.ServeHTTP(recFrag, httptest.NewRequest(http.MethodGet, fragURL, nil))
	if recFrag.Code != http.StatusOK {
		t.Fatalf("RFM 片段应 200，实际 %d: %s", recFrag.Code, recFrag.Body.String())
	}
	if rfm.got == nil || rfm.got.ProjectID != "p2" || rfm.got.From != "2026-12-01" || rfm.got.To != "2026-12-10" {
		t.Fatalf("RFM 片段应请求 p2 且保留日期（fragURL=%s），实际=%+v", fragURL, rfm.got)
	}
	fragBody := recFrag.Body.String()
	if !strings.Contains(fragBody, "project=p2") {
		t.Fatalf("RFM 片段内「查看全部」与分层下钻链接应保留 project=p2：%s", fragBody)
	}
	if !strings.Contains(fragBody, "segmentFrom=2026-12-01") || !strings.Contains(fragBody, "segmentTo=2026-12-10") {
		t.Fatalf("RFM 片段内分层下钻链接应保留日期窗口：%s", fragBody)
	}

	// 3. 独立 RFM 页明确选择 p2 时不得回落到 p1。
	recRfm := httptest.NewRecorder()
	engine.ServeHTTP(recRfm, httptest.NewRequest(http.MethodGet, "/admin/customers/rfm?project=p2&from=2026-12-01&to=2026-12-10", nil))
	if recRfm.Code != http.StatusOK || rfm.got == nil || rfm.got.ProjectID != "p2" {
		t.Fatalf("RFM 独立页应请求 p2：code=%d got=%+v", recRfm.Code, rfm.got)
	}
	if !strings.Contains(recRfm.Body.String(), "project=p2") {
		t.Fatalf("RFM 独立页分段 tab 链接应保留 project=p2")
	}

	// 4. 客户列表 RFM 下钻明确传 project=p2 时不得回落到 p1。
	recList := httptest.NewRecorder()
	engine.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/admin/customers?project=p2&rfm=vip&segmentFrom=2026-12-01&segmentTo=2026-12-10", nil))
	if recList.Code != http.StatusOK || rfm.segGot == nil || rfm.segGot.ProjectID != "p2" {
		t.Fatalf("客户列表 RFM 下钻应请求 p2：code=%d segGot=%+v", recList.Code, rfm.segGot)
	}

	// 5. 非法或未授权工程必须拒绝，不得回落到 p1。
	rfm.call = 0
	recBadFrag := httptest.NewRecorder()
	engine.ServeHTTP(recBadFrag, httptest.NewRequest(http.MethodGet, "/admin/customers/overview/rfm?project=p-other&from=2026-12-01&to=2026-12-10", nil))
	if recBadFrag.Code != http.StatusForbidden || rfm.call != 0 {
		t.Fatalf("未授权工程 RFM 片段应返回 403 且不查服务：code=%d calls=%d", recBadFrag.Code, rfm.call)
	}
	recBadPage := httptest.NewRecorder()
	engine.ServeHTTP(recBadPage, httptest.NewRequest(http.MethodGet, "/admin/customers/overview?project=p-other&from=2026-12-01&to=2026-12-10", nil))
	if recBadPage.Code == http.StatusOK && strings.Contains(recBadPage.Body.String(), "stat-value") {
		t.Fatalf("未授权工程概览页不应渲染 KPI 数据")
	}
}
