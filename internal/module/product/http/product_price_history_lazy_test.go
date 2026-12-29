package producthttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/internal/templates"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type priceHistorySpyStub struct {
	productPageReaderStub
	priceCalls int
	rows       []*productdto.ProductPriceAdjustmentRowResp
	priceErr   error
}

func (s *priceHistorySpyStub) ProductPriceAdjustments(_ context.Context, _, _ string, _ int) ([]*productdto.ProductPriceAdjustmentRowResp, error) {
	s.priceCalls++
	if s.priceErr != nil {
		return nil, s.priceErr
	}
	return s.rows, nil
}

func TestProductDetailLazyPriceHistoryDoesNotPrefetch(t *testing.T) {
	stub := &priceHistorySpyStub{
		productPageReaderStub: productPageReaderStub{
			product: productRowForRender(),
		},
		rows: []*productdto.ProductPriceAdjustmentRowResp{
			{
				SKUCode: "SKU-HIST-1", RuleType: "fixed_price",
				OldPrice: 100, NewPrice: 80, Diff: -20, Note: "促销",
				CreatedAt: utils.NewJSONTime(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)),
			},
		},
	}

	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodGet && path == "/admin/products/detail/price-history"
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	h := newProductTestHandle(stub)
	engine.Group("").Scene("product").GET("/admin/products/detail", h.ProductDetailPage)
	engine.Group("").Scene("product").GET("/admin/products/detail/price-history", h.ProductPriceHistoryFragment).Fragment()
	if err := engine.Group("/admin/products/detail").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 1. 首屏 GET 绝不预取调价历史，但保留可定位的折叠面板和按需占位。
	recPage := httptest.NewRecorder()
	engine.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/products/detail?project=p1&product=p1", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("商品详情页应 200，实际 %d: %s", recPage.Code, headOf(recPage.Body.String()))
	}
	if stub.priceCalls != 0 {
		t.Fatalf("首屏不应预取调价历史：priceCalls=%d", stub.priceCalls)
	}
	if !strings.Contains(recPage.Body.String(), `href="#pd-pricehist"`) ||
		!strings.Contains(recPage.Body.String(), `<details class="card card-body" id="pd-pricehist" data-work-refresh>`) ||
		!strings.Contains(recPage.Body.String(), `data-read-trigger="load"`) ||
		!strings.Contains(recPage.Body.String(), `/admin/products/detail/price-history`) {
		t.Fatalf("商品详情页缺少调价历史折叠面板或按需占位")
	}

	// 2. 展开面板请求片段时才查 1 次并渲染真实行。
	recFrag := httptest.NewRecorder()
	engine.ServeHTTP(recFrag, httptest.NewRequest(http.MethodGet, "/admin/products/detail/price-history?project=p1&product=p1", nil))
	if recFrag.Code != http.StatusOK || stub.priceCalls != 1 {
		t.Fatalf("片段请求应 200 且查 1 次：code=%d calls=%d body=%s", recFrag.Code, stub.priceCalls, recFrag.Body.String())
	}
	if !strings.Contains(recFrag.Body.String(), `class="work-history"`) || !strings.Contains(recFrag.Body.String(), "SKU-HIST-1") ||
		!strings.Contains(recFrag.Body.String(), "统一售价") || !strings.Contains(recFrag.Body.String(), "促销") {
		t.Fatalf("调价历史片段缺少真实数据: %s", recFrag.Body.String())
	}

	// 3. 空历史正常返回 200 空态文案；查询失败返回真实 500 错误（不静默变空）。
	stub.rows = nil
	recEmpty := httptest.NewRecorder()
	engine.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/admin/products/detail/price-history?project=p1&product=p1", nil))
	if recEmpty.Code != http.StatusOK || !strings.Contains(recEmpty.Body.String(), "这个商品还没有调价记录。") {
		t.Fatalf("空历史应返回 200 空态: code=%d body=%s", recEmpty.Code, recEmpty.Body.String())
	}

	stub.priceErr = errors.New("boom db")
	recErr := httptest.NewRecorder()
	engine.ServeHTTP(recErr, httptest.NewRequest(http.MethodGet, "/admin/products/detail/price-history?project=p1&product=p1", nil))
	if recErr.Code < 500 {
		t.Fatalf("查询失败必须返回 5xx 供局部重试，实际 %d: %s", recErr.Code, recErr.Body.String())
	}
}
