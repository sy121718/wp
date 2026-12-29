package orderhttp

import (
	"context"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/pagination"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type orderSourceSiteStubService struct {
	*orderservice.Service
	gotReq *orderdto.ListOrderReq
	total  int64
}

func (s *orderSourceSiteStubService) ListOrders(_ context.Context, req *orderdto.ListOrderReq) (*orderdto.OrderListResp, error) {
	cp := *req
	s.gotReq = &cp
	return &orderdto.OrderListResp{
		Pagination: pagination.NewPage(s.total, req.Page, req.Limit), Total: s.total,
		Page:  req.Page,
		Limit: req.Limit,
	}, nil
}

type orderSourceSiteStubReader struct {
	sites []projectcontract.SiteResp
	err   error
}

func (r orderSourceSiteStubReader) GetSite(context.Context, string, string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (r orderSourceSiteStubReader) GetDefaultSite(context.Context, string) (*projectcontract.SiteResp, error) {
	return nil, nil
}
func (r orderSourceSiteStubReader) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return r.sites, r.err
}
func (r orderSourceSiteStubReader) ListSiteDomains(context.Context, string, string) ([]projectcontract.SiteDomainResp, error) {
	return nil, nil
}

func TestOrdersPageSourceSiteFilter(t *testing.T) {
	siteA := "11111111-1111-1111-1111-111111111111"
	siteB := "22222222-2222-2222-2222-222222222222"
	reader := orderSourceSiteStubReader{
		sites: []projectcontract.SiteResp{
			{ID: siteA, ProjectID: "p-1", Code: "us", Name: "美国站"},
			{ID: siteB, ProjectID: "p-1", Code: "eu", Name: "欧洲站"},
		},
	}

	render := func(t *testing.T, query string, sites projectcontract.SiteReader) (string, *orderSourceSiteStubService) {
		t.Helper()
		svc := &orderSourceSiteStubService{total: 45}
		rec := httptest.NewRecorder()
		r := web.New(nil)
		pageview.InstallOnRouter(r)
		r.SetRenderer(templates.NewJetHTMLRender(adminTemplatesDir(t), true))
		r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		r.GET("/admin/orders", newOrderTestHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}, Sites: sites}).OrdersPage).Page("admin/order/orders.html")
		r.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
		if err := r.Group("/admin/orders").BindViews(); err != nil {
			t.Fatal(err)
		}
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String(), svc
	}

	// 1. 指定站点筛选：透传到 service，模板渲染站点选项并标记 selected，翻页/状态标签保留 sourceSiteId。
	body, svc := render(t, "?project=p-1&sourceSiteId="+siteA+"&page=1&limit=20", reader)
	if svc.gotReq == nil || svc.gotReq.SourceSiteID != siteA {
		t.Fatalf("service SourceSiteID = %+v, want %q", svc.gotReq, siteA)
	}
	for _, want := range []string{
		`<label for="orders-filter-source-site">来源站点</label>`,
		`<label class="sr-only" for="orders-from">开始日期</label>`,
		`<label class="sr-only" for="orders-to">结束日期</label>`,
		`id="orders-filter-source-site"`,
		`name="sourceSiteId"`,
		`value=""`,
		`全部站点`,
		`value="none"`,
		`后台手工（无来源）`,
		`value="` + siteA + `" selected`,
		`美国站 (us)`,
		`欧洲站 (eu)`,
		`sourceSiteId=` + siteA,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}
	if strings.Contains(body, `style="`) {
		t.Errorf("页面不应包含内联 style 属性")
	}
	// 检查无嵌套 form。
	formDepth := 0
	tokenRe := regexp.MustCompile(`(?i)<(/?)form\b`)
	for _, m := range tokenRe.FindAllStringSubmatch(body, -1) {
		if m[1] == "/" {
			formDepth--
		} else {
			formDepth++
			if formDepth > 1 {
				t.Fatalf("检测到嵌套 <form> 标签")
			}
		}
	}
	next := regexp.MustCompile(`href="([^"]*page=2[^"]*)"`).FindStringSubmatch(body)
	if next == nil || !strings.Contains(next[1], "sourceSiteId="+siteA) {
		t.Fatalf("第二页链接未保留 sourceSiteId：%v", next)
	}

	// 2. 无来源筛选（大小写归一为 none），且在 Sites 未注入时仍可工作。
	bodyNone, svcNone := render(t, "?project=p-1&sourceSiteId=NONE", nil)
	if svcNone.gotReq == nil || svcNone.gotReq.SourceSiteID != orderdto.OrderSourceSiteNone {
		t.Fatalf("service SourceSiteID = %+v, want %q", svcNone.gotReq, orderdto.OrderSourceSiteNone)
	}
	if !strings.Contains(bodyNone, `value="none" selected`) {
		t.Errorf("无来源选项未标记 selected")
	}
	if !strings.Contains(bodyNone, `sourceSiteId=none`) {
		t.Errorf("链接未保留 sourceSiteId=none")
	}

	// 3. 全部站点筛选。
	bodyAll, svcAll := render(t, "?project=p-1", reader)
	if svcAll.gotReq == nil || svcAll.gotReq.SourceSiteID != "" {
		t.Fatalf("service SourceSiteID = %+v, want empty", svcAll.gotReq)
	}
	if !strings.Contains(bodyAll, `value="" selected`) {
		t.Errorf("全部站点选项未标记 selected")
	}
}
