package userhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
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
	rfm := &fakeRfmReader{res: sample}
	h := NewCustomerHandle(&fakeCustomerAdmin{list: customerListSample()}, CustomerPageWiring{
		Projects: fakeProjects{items: detailProjects()},
		Ports:    CustomerPagePorts{Growth: fakeGrowthOverviewStub{}, Rfm: rfm},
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

	// 1. 首屏 GET 绝不预取 CustomerRfmByRange。
	recPage := httptest.NewRecorder()
	engine.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/customers/overview?range=month", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("客户概览页应 200，实际 %d: %s", recPage.Code, recPage.Body.String())
	}
	if rfm.call != 0 {
		t.Fatalf("首屏不应预取 RFM：rfm.call=%d", rfm.call)
	}
	if !strings.Contains(recPage.Body.String(), `data-widget-trigger="tab"`) ||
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
