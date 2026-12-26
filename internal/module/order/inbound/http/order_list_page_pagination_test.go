package orderhttp

import (
	"context"
	"errors"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	pageviewui "go_wp/pkg/view/ui"
	"go_wp/pkg/web"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

type orderPaginationService struct {
	ordercontract.OrderService
	total                             int64
	err                               error
	project, status, keyword, payment string
	from, to                          string
	orderID                           uint64
	page, limit, calls                int
	list                              []*orderdto.OrderResp
	counts                            map[string]int64
	countsAll                         int64
}

func (s *orderPaginationService) ListOrders(_ context.Context, req *orderdto.ListOrderReq) (*orderdto.OrderListResp, error) {
	s.project, s.status, s.keyword, s.payment = req.ProjectID, req.Status, req.Keyword, req.PaymentMethod
	s.from, s.to = req.From, req.To
	s.page, s.limit = req.Page, req.Limit
	s.calls++
	// 真实服务会回执收敛后的区间；桩原样回带，验证页面链接使用回执值。
	return &orderdto.OrderListResp{Pagination: pagination.NewPage(s.total, req.Page, req.Limit),
		List: s.list, Total: s.total, Counts: s.counts, CountsAll: s.countsAll,
		From: req.From, To: req.To, Page: req.Page, Limit: req.Limit,
	}, s.err
}

func (s *orderPaginationService) ListCoupons(_ context.Context, req *orderdto.CouponListReq) (*orderdto.CouponListResp, error) {
	s.project, s.status, s.keyword = req.ProjectID, req.Status, req.Keyword
	s.page, s.limit = req.Page, req.Limit
	s.calls++
	return &orderdto.CouponListResp{Pagination: pagination.NewPage(s.total, req.Page, req.Limit), Total: s.total, Page: req.Page, Limit: req.Limit}, s.err
}

func (s *orderPaginationService) ListReturns(_ context.Context, req *orderdto.ReturnListReq) (*orderdto.ReturnListResp, error) {
	s.project, s.status, s.keyword, s.orderID = req.ProjectID, req.Status, req.Keyword, req.OrderID
	s.page, s.limit = req.Page, req.Limit
	s.calls++
	return &orderdto.ReturnListResp{Pagination: pagination.NewPage(s.total, req.Page, req.Limit), Total: s.total, Page: req.Page, Limit: req.Limit}, s.err
}

type orderPaginationProjects struct {
	projectcontract.ProjectService
	err error
}

func (s orderPaginationProjects) List(context.Context) ([]projectcontract.ProjectResp, error) {
	return []projectcontract.ProjectResp{{ID: "p-1", Name: "Demo"}}, s.err
}

type orderPaginationRender struct {
	delegate web.Renderer

	data any
	name string
}

func (r *orderPaginationRender) ViewDeclarations() (map[string]web.ViewBinding, error) {
	if c, ok := r.delegate.(web.ViewCatalog); ok {
		return c.ViewDeclarations()
	}
	return nil, nil
}

func (r *orderPaginationRender) CheckView(v web.ViewBinding) error {
	if c, ok := r.delegate.(web.ViewCatalog); ok {
		return c.CheckView(v)
	}
	return nil
}

func (r *orderPaginationRender) View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error {
	r.name, r.data = template, data
	// 分页片段的入参是 pkg/view/ui.PaginationProps（T9 契约）：把捕获到的页面事实
	// 经构造器转成片段入参，再渲染真实片段。断言仍落在片段产出的链接字节上。
	if strings.Contains(template, "pagination") {
		if m, ok := data.(map[string]any); ok {
			if raw, ok := m["Pagination"]; ok && raw != nil {
				reqPath, _ := m["req_path"].(string)
				data = pageviewui.NewPagination(raw, reqPath)
			}
		}
	}
	return r.delegate.View(w, req, status, template, data)
}

func orderPaginationPage(t *testing.T, kind, query string, svc *orderPaginationService, projects orderPaginationProjects) (*orderPaginationRender, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	renderer := &orderPaginationRender{delegate: templates.NewJetHTMLRender("../../../../templates", true)}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(renderer)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	prefix := "/admin/" + kind
	switch kind {
	case "orders":
		r.GET("/admin/orders", NewHandle(svc, OrderPagePorts{Projects: projects, Dict: nil}).OrdersPage).Page("admin/order/orders.html")
		r.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
	case "coupons":
		r.GET("/admin/coupons", NewHandle(svc, OrderPagePorts{CouponProjects: projects}).CouponsPage).Page("admin/order/coupons.html")
	default:
		t.Fatalf("unknown page %q", kind)
	}
	if err := r.Group(prefix).BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if renderer.name != "admin/order/"+kind+".html" {
		t.Fatalf("template = %q", renderer.name)
	}
	return renderer, rec.Body.String()
}

func TestOrderListPagesPaginationBaseline(t *testing.T) {
	for _, kind := range []string{"orders", "coupons"} {
		t.Run(kind, func(t *testing.T) {
			svc := &orderPaginationService{total: 45}
			query := "?project=%20p-1%20&status=%20pending%20&keyword=%20A%2B%26%20&page=2&limit=20&paymentMethod=%20paypal%20&orderId=42"
			if kind == "orders" {
				query = strings.ReplaceAll(query, "&orderId=42", "")
			}
			renderer, body := orderPaginationPage(t, kind, query, svc, orderPaginationProjects{})

			fields, _ := renderer.data.(map[string]any)
			if fields == nil {
				t.Fatalf("渲染数据不是 map：%T", renderer.data)
			}
			if svc.project != "p-1" || svc.status != "pending" || svc.keyword != "A+&" || svc.page != 2 || svc.limit != 20 || svc.calls != 1 {
				t.Fatalf("request changed: %+v", svc)
			}
			if kind == "orders" && svc.payment != "paypal" {
				t.Fatalf("payment = %q", svc.payment)
			}
			if kind == "returns" && svc.orderID != 42 {
				t.Fatalf("orderID = %d", svc.orderID)
			}
			q := url.Values{"keyword": {"A+&"}, "project": {"p-1"}, "status": {"pending"}}
			if kind == "orders" {
				q.Set("paymentMethod", "paypal")
			}
			if kind == "returns" {
				q.Set("orderId", "42")
			}
			base := "/admin/" + kind + "?" + q.Encode()
			pg, ok := fields["Pagination"].(pagination.Page)
			if !ok {
				t.Fatalf("Pagination = %T, want pagination.Page", fields["Pagination"])
			}
			if pg.Total != 45 || pg.Page != 2 || pg.Limit != 20 || pg.PrevPage != 1 || pg.NextPage != 3 {
				t.Fatalf("pagination facts = %+v", pg)
			}
			for _, key := range []string{"PaginationInfo", "PaginationLinks"} {
				if _, exists := fields[key]; exists {
					t.Errorf("legacy key %s remains", key)
				}
			}
			for _, want := range []string{
				`<div class="pagination-info">共 45 条，第 21-40 条</div>`,
				`<span class="pagination-btn is-active">2</span>`,
				`<a class="pagination-btn" href="` + html.EscapeString(base+"&page=1&limit=20") + `">上一页</a>`,
				`<a class="pagination-btn" href="` + html.EscapeString(base+"&page=3&limit=20") + `">下一页</a>`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s in %s", want, body)
				}
			}
			pager := paginationSection(body)
			if pager == "" {
				t.Fatalf("分页条缺失：%s", tailOf(body, 200))
			}
			if (kind != "returns" && strings.Contains(pager, "orderId=")) || strings.Contains(pager, "returnId=") || strings.Contains(pager, "couponId=") {
				t.Errorf("expanded IDs leaked into pagination: %s", pager)
			}
			if fields["LoadErr"] != "" {
				t.Fatalf("LoadErr = %v", fields["LoadErr"])
			}
		})
	}
}

// paginationSection 取出页面里的分页条本体（`<nav class="pagination">…</nav>`）。
//
// 断言必须落在分页条上而不是整页：整页壳自己也有 `<nav class="rail">`，表单的
// redirect 隐藏字段与行内抽屉链接也会合法回填原始 query，扫全页会把它们当成泄漏。
func paginationSection(body string) string {
	const open = `<nav class="pagination"`
	start := strings.Index(body, open)
	if start < 0 {
		return ""
	}
	if end := strings.Index(body[start:], "</nav>"); end >= 0 {
		return body[start : start+end]
	}
	return body[start:]
}

// orderListPageRaw 渲染真实整页（不替换成分页片段），用于断言页面结构本身。
func orderListPageRaw(t *testing.T, query string, svc *orderPaginationService, projects orderPaginationProjects) string {
	t.Helper()
	rec := httptest.NewRecorder()
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(adminTemplatesDir(t), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/orders", NewHandle(svc, OrderPagePorts{Projects: projects, Dict: nil}).OrdersPage).Page("admin/order/orders.html")
	r.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
	if err := r.Group("/admin/orders").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestOrderListPageCarriesDateAndUnifiedStatusScope(t *testing.T) {
	svc := &orderPaginationService{total: 45}
	body := orderListPageRaw(t, "?project=p-1&from=2026-10-01&to=2026-10-05&status=returned&page=1&limit=20",
		svc, orderPaginationProjects{})

	if svc.from != "2026-10-01" || svc.to != "2026-10-05" || svc.status != "returned" {
		t.Fatalf("筛选没有传到服务：from=%q to=%q status=%q", svc.from, svc.to, svc.status)
	}
	for _, want := range []string{
		`name="from"`, `value="2026-10-01"`,
		`name="to"`, `value="2026-10-05"`,
		`name="status" value="returned"`,
		"待处理", "完结", "退货", "退款", "失败",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}
	for _, retired := range []string{"sales=1", "fulfillment=", "已成交", "履约"} {
		if strings.Contains(body, retired) {
			t.Errorf("页面仍残留已退役字段 %q", retired)
		}
	}
	// 翻页必须沿用同一时间窗与状态口径，否则第二页会回到全量订单。
	next := regexp.MustCompile(`href="([^"]*page=2[^"]*)"`).FindStringSubmatch(body)
	if next == nil {
		t.Fatalf("找不到第二页链接：%s", body)
	}
	for _, want := range []string{"from=2026-10-01", "to=2026-10-05", "status=returned"} {
		if !strings.Contains(next[1], want) {
			t.Errorf("第二页链接缺少 %q：%s", want, next[1])
		}
	}
}

func TestOrderListPageRendersUnifiedStatusDetails(t *testing.T) {
	svc := &orderPaginationService{
		total:     1,
		countsAll: 1,
		counts:    map[string]int64{"shipped": 1, "returned": 1, "refunded": 1},
		list: []*orderdto.OrderResp{
			{
				ID:                  101,
				OrderNo:             "ORD-DETAIL-1",
				Status:              "partial_shipped",
				Currency:            "CNY",
				Total:               10000,
				PackageCount:        2,
				ShippedPackageCount: 1,
				ItemQty:             4,
				ShippedQty:          2,
				ReturnedQty:         1,
				RefundedAmount:      5000,
				PartialRefund:       true, PartialReturn: true,
			},
		},
	}
	body := orderListPageRaw(t, "?project=p-1", svc, orderPaginationProjects{})
	for _, want := range []string{
		"全部 1",
		"部分发货", "1/2包", "2/4件",
		"部分退货", "1/4件",
		"部分退款", "50.00",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("列表页缺少状态明细 %q", want)
		}
	}
	if strings.Contains(body, "履约") {
		t.Errorf("列表页不应再包含履约字样")
	}
}

func TestOrderListPagesPaginationWindowAndEmpty(t *testing.T) {
	for _, kind := range []string{"orders", "coupons"} {
		for _, tc := range []struct {
			name, query         string
			total               int64
			page, limit         int
			listErr, projectErr error
		}{
			{name: "empty", query: "", page: 1, limit: 20},
			{name: "single", query: "", total: 5, page: 1, limit: 20},
			{name: "offset", query: "?offset=40&limit=20", total: 5, page: 3, limit: 20},
			{name: "page wins", query: "?page=2&offset=40&limit=20", total: 5, page: 2, limit: 20},
			{name: "limit cap", query: "?page=2&limit=999", total: 5, page: 2, limit: 100},
			{name: "invalid window", query: "?page=-2&limit=-1", total: 5, page: 1, limit: 20},
			{name: "list failure", query: "", page: 1, limit: 20, listErr: errors.New("private list detail")},
			{name: "project failure", query: "?project=p-1", page: 1, limit: 20, projectErr: errors.New("private project detail")},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				svc := &orderPaginationService{total: tc.total, err: tc.listErr}
				renderer, body := orderPaginationPage(t, kind, tc.query, svc, orderPaginationProjects{err: tc.projectErr})
				// 判据落在分页条上：整页壳的 `<nav class="rail">` 不是分页。
				if strings.Contains(body, `<nav class="pagination"`) {
					t.Fatalf("unexpected pagination: %s", tailOf(body, 400))
				}

				fields, _ := renderer.data.(map[string]any)
				if fields == nil {
					t.Fatalf("渲染数据不是 map：%T", renderer.data)
				}
				pg, ok := fields["Pagination"].(pagination.Page)
				wantPage, wantLimit := 1, tc.limit
				if tc.listErr != nil || tc.projectErr != nil {
					wantPage, wantLimit = 0, 0
				}
				if !ok || pg.Total != tc.total || pg.Page != wantPage || pg.Limit != wantLimit || pg.HasPagination {
					t.Fatalf("单页/空列表事实不一致：%+v", pg)
				}
				if tc.listErr == nil && tc.projectErr == nil && (fields["Page"] != wantPage || fields["Limit"] != wantLimit) {
					t.Fatalf("当前页未采用服务结果：%v/%v", fields["Page"], fields["Limit"])
				}
				if tc.projectErr != nil {
					if svc.calls != 0 || fields["SelectedProject"] != "" {
						t.Fatalf("queried after project failure: %+v", svc)
					}
				} else if svc.calls != 1 || svc.page != tc.page || svc.limit != tc.limit {
					t.Fatalf("request window = %+v", svc)
				}
				if tc.listErr != nil || tc.projectErr != nil {
					msg, _ := fields["LoadErr"].(string)
					if msg == "" || strings.Contains(msg, "private") {
						t.Fatalf("error outlet = %q", msg)
					}
				}
			})
		}
	}
}

func TestOrderListDetailQueryPreservesFilters(t *testing.T) {
	svc := &orderPaginationService{total: 45, counts: map[string]int64{"paid": 1},
		list: []*orderdto.OrderResp{{ID: 71, Status: "paid", OrderNo: "O-71", Currency: "USD"}}}
	body := orderListPageRaw(t, "?project=p-1&status=paid&keyword=A%26B&sourceSiteId=NONE&from=2026-10-01&to=2026-10-05&page=2&limit=20&other=ignore", svc, orderPaginationProjects{})
	link := regexp.MustCompile(`href="(/admin/orders/detail\?[^"]+)"`).FindStringSubmatch(body)
	if len(link) != 2 {
		t.Fatal("未找到订单详情入口")
	}
	detail, err := url.Parse(html.UnescapeString(link[1]))
	if err != nil {
		t.Fatal(err)
	}
	q := detail.Query()
	for k, v := range map[string]string{"project": "p-1", "status": "paid", "keyword": "A&B", "sourceSiteId": "none", "dateFrom": "2026-10-01", "to": "2026-10-05", "page": "2", "limit": "20", "orderId": "71"} {
		if len(q[k]) != 1 || q.Get(k) != v {
			t.Errorf("详情参数 %s 应为 %q，实际为 %v", k, v, q[k])
		}
	}
	if q.Has("from") || q.Has("other") {
		t.Errorf("起始日期与来源冲突或夹带未知参数：%v", q)
	}
}
func TestOrderEmptyResetIncludesDateAndProduct(t *testing.T) {
	for _, query := range []string{"from=2026-10-01", "to=2026-10-05", "productId=11"} {
		body := orderListPageRaw(t, "?project=p-1&"+query, &orderPaginationService{}, orderPaginationProjects{})
		if !strings.Contains(body, `class="btn" href="/admin/orders?project=p-1">重置</a>`) {
			t.Errorf("空态缺少重置入口：%s", query)
		}
	}
}
