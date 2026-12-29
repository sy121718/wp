package orderhttp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	pageviewui "go_wp/pkg/view/ui"
	"go_wp/pkg/web"
)

type orderPaginationService struct {
	*orderservice.Service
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

func (s *orderPaginationService) CouponList(_ context.Context, projects []projectcontract.ProjectResp, q *orderdto.CouponPageQuery, mineOnly bool, ids []uint64) (*orderdto.CouponListResult, error) {
	s.calls++
	s.project = projectcontract.PickSelected(q.Project, projects)
	s.status, s.keyword = strings.TrimSpace(q.Status), strings.TrimSpace(q.Keyword)
	s.page, s.limit = orderservice.ListPageParams(q.Page, q.Limit, q.Offset)
	return &orderdto.CouponListResult{Projects: projects, SelectedProject: s.project, FilterStatus: s.status, FilterKeyword: s.keyword, HasFilter: s.status != "" || s.keyword != "", MineOnly: mineOnly, Pagination: pagination.NewPage(s.total, s.page, s.limit)}, s.err
}

func (s *orderPaginationService) ListReturns(_ context.Context, req *orderdto.ReturnListReq) (*orderdto.ReturnListResp, error) {
	s.project, s.status, s.keyword, s.orderID = req.ProjectID, req.Status, req.Keyword, req.OrderID
	s.page, s.limit = req.Page, req.Limit
	s.calls++
	return &orderdto.ReturnListResp{Pagination: pagination.NewPage(s.total, req.Page, req.Limit), Total: s.total, Page: req.Page, Limit: req.Limit}, s.err
}

type orderPaginationProjects struct {
	projectcontract.ProjectReader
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
	renderer := &orderPaginationRender{delegate: templates.NewJetHTMLRender("../../../templates", true)}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(renderer)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	prefix := "/admin/" + kind
	switch kind {
	case "orders":
		r.GET("/admin/orders", newOrderTestHandle(svc, OrderPagePorts{Projects: projects, Dict: nil}).OrdersPage).Page("admin/order/orders.html")
		r.POST("/admin/orders/bulk-finish", func(*web.Ctx) (any, error) { return nil, nil }).Fragment()
	case "coupons":
		r.GET("/admin/coupons", newOrderTestHandle(svc, OrderPagePorts{CouponProjects: projects}).CouponsPage).Page("admin/order/coupons.html")
	default:
		t.Fatalf("unknown page %q", kind)
	}
	if err := r.Group(prefix).BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, prefix+query, nil))
	if svc.err != nil || projects.err != nil {
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "</html>") || strings.Contains(rec.Body.String(), "private") || renderer.name == "admin/order/"+kind+".html" {
			t.Fatalf("失败应由共享错误页承接，状态 %d 模板 %s", rec.Code, renderer.name)
		}
		return renderer, rec.Body.String()
	}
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
			status := "pending"
			if kind == "orders" {
				query = strings.ReplaceAll(query, "&orderId=42", "")
			} else {
				status = "not_started"
				query = strings.Replace(query, "pending", status, 1)
			}
			renderer, body := orderPaginationPage(t, kind, query, svc, orderPaginationProjects{})

			fields, _ := renderer.data.(map[string]any)
			if fields == nil {
				t.Fatalf("渲染数据不是 map：%T", renderer.data)
			}
			if svc.project != "p-1" || svc.status != status || svc.keyword != "A+&" || svc.page != 2 || svc.limit != 20 || svc.calls != 1 {
				t.Fatalf("request changed: %+v", svc)
			}
			if kind == "orders" && svc.payment != "paypal" {
				t.Fatalf("payment = %q", svc.payment)
			}
			if kind == "returns" && svc.orderID != 42 {
				t.Fatalf("orderID = %d", svc.orderID)
			}
			q := url.Values{"keyword": {"A+&"}, "project": {"p-1"}, "status": {status}}
			if kind == "orders" {
				q.Set("paymentMethod", "paypal")
				defFrom, defTo := orderservice.DefaultOrderListDateRange(time.Now())
				if svc.from != defFrom || svc.to != defTo {
					t.Fatalf("默认近 30 天窗口未透传到服务: got (%q, %q), want (%q, %q)", svc.from, svc.to, defFrom, defTo)
				}
				q.Set("from", defFrom)
				q.Set("to", defTo)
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
	r.GET("/admin/orders", newOrderTestHandle(svc, OrderPagePorts{Projects: projects, Dict: nil}).OrdersPage).Page("admin/order/orders.html")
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

				if tc.projectErr != nil {
					if svc.calls != 0 {
						t.Fatalf("工程加载失败后仍查询业务列表，%+v", svc)
					}
					return
				}
				if svc.calls != 1 || svc.page != tc.page || svc.limit != tc.limit {
					t.Fatalf("request window = %+v", svc)
				}
				if tc.listErr != nil {
					return
				}
				fields, _ := renderer.data.(map[string]any)
				if fields == nil {
					t.Fatalf("渲染数据不是 map：%T", renderer.data)
				}
				pg, ok := fields["Pagination"].(pagination.Page)
				wantPage, wantLimit := 1, tc.limit
				if !ok || pg.Total != tc.total || pg.Page != wantPage || pg.Limit != wantLimit || pg.HasPagination {
					t.Fatalf("单页/空列表事实不一致：%+v", pg)
				}
				if kind == "coupons" {
					for _, k := range []string{"Page", "Limit", "ListQuery"} {
						if _, ok := fields[k]; ok {
							t.Errorf("优惠码列表仍重复提供 %s", k)
						}
					}
				}

			})
		}
	}
}

func TestOrderListDetailQueryPreservesFilters(t *testing.T) {
	svc := &orderPaginationService{total: 45, counts: map[string]int64{"paid": 1},
		list: []*orderdto.OrderResp{{ID: 71, Status: "paid", OrderNo: "O-71", Currency: "USD"}}}
	body := orderListPageRaw(t, "?project=p-1&status=paid&keyword=%20A%26B%20&sourceSiteId=NONE&paymentMethod=%20paypal%20&productId=42&createdVia=admin&from=2026-10-01&to=2026-10-05&page=2&limit=20&other=ignore", svc, orderPaginationProjects{})
	link := regexp.MustCompile(`href="(/admin/orders/detail\?[^"]+)"`).FindStringSubmatch(body)
	if len(link) != 2 {
		t.Fatal("未找到订单详情入口")
	}
	detail, err := url.Parse(html.UnescapeString(link[1]))
	if err != nil {
		t.Fatal(err)
	}
	q := detail.Query()
	for k, v := range map[string]string{"project": "p-1", "status": "paid", "keyword": "A&B", "paymentMethod": "paypal", "productId": "42", "createdVia": "admin", "sourceSiteId": "none", "dateFrom": "2026-10-01", "to": "2026-10-05", "page": "2", "limit": "20", "orderId": "71"} {
		if len(q[k]) != 1 || q.Get(k) != v {
			t.Errorf("详情参数 %s 应为 %q，实际为 %v", k, v, q[k])
		}
	}
	if q.Has("from") || q.Has("other") {
		t.Errorf("起始日期与来源冲突或夹带未知参数：%v", q)
	}
}
func TestOrderListWritePermissionsAndExport(t *testing.T) {
	allow := map[string]bool{}
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == "POST" && path == "/api/order/status" {
				return &pageview.Resource{Title: "变更订单状态"}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool { return allow[method+" "+path] },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	svc := &orderPaginationService{total: 1, list: []*orderdto.OrderResp{{ID: 71, OrderNo: "O-71", Status: "pending", Currency: "USD"}}}
	render := func() string { return orderListPageRaw(t, "?project=p-1", svc, orderPaginationProjects{}) }
	assert := func(body string, present bool, fragments ...string) {
		t.Helper()
		for _, fragment := range fragments {
			if strings.Contains(body, fragment) != present {
				t.Errorf("渲染 %q 应为 %v", fragment, present)
			}
		}
	}
	body := render()
	assert(body, false, `name="toStatus"`, `name="remark"`, `data-export-url=`, `name="ids"`)
	allow["POST /api/order/status"] = true
	allow["GET /admin/orders/export"] = true
	body = render()
	assert(body, true, `name="toStatus"`, `name="remark"`, `name="ids"`, `data-export-url="/admin/orders/export"`, `action="/api/order/status"`, `id="ord-bulk-remark-form"`)
	assert(body, false, `action="/api/order/cancel"`, `action="/admin/orders/bulk-finish"`, `>查看详情</a>`)
	remark := regexp.MustCompile(`(?s)<form[^>]+id="ord-bulk-remark-form".*?</form>`).FindString(body)
	assert(remark, true, `<button type="submit" class="btn" disabled hidden>`)
	assert(remark, false, "data-write", "csrf_token", "action=")
	if strings.Count(body, `name="exportField"`) != 18 || strings.Count(body, `href="/admin/orders/detail?`) != 1 {
		t.Fatal("导出字段数或详情入口数有误")
	}
	options := regexp.MustCompile(`(?s)<select[^>]*name="toStatus".*?</select>`).FindString(body)
	assert(options, true, `value="paid"`, `value="shipped"`)
	if strings.Count(options, "<option") != 2 {
		t.Errorf("通用批量流转选项有误：%s", options)
	}
	delete(allow, "POST /api/order/status")
	allow["POST /api/order/cancel"] = true
	allow["POST /admin/orders/bulk-finish"] = true
	body = render()
	assert(body, true, `action="/admin/orders/bulk-finish"`, `action="/api/order/cancel"`, `name="remark"`)
	assert(body, false, `name="toStatus"`, `action="/api/order/status"`)
}

func TestOrderListAllDatesDetailRoundTrip(t *testing.T) {
	svc := &orderPaginationService{total: 45, list: []*orderdto.OrderResp{{ID: 71, Status: "paid", OrderNo: "O-71", Currency: "USD"}}}
	body := orderListPageRaw(t, "?project=p-1&allDates=1&page=2&status=paid", svc, orderPaginationProjects{})
	links := regexp.MustCompile(`href="(/admin/orders/detail\?[^"]+)"`).FindAllStringSubmatch(body, -1)
	if len(links) != 1 {
		t.Fatalf("每单应只有一个详情入口，实际 %d", len(links))
	}
	r := web.New(nil)
	r.GET("/admin/orders/detail", func(c *web.Ctx) {
		detail, err := binding.Query[orderdto.OrderDetailPageQuery](c)
		if err != nil {
			t.Fatal(err)
		}
		orderListPageRaw(t, "?"+detail.ListQuery, svc, orderPaginationProjects{})
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, html.UnescapeString(links[0][1]), nil))
	if svc.calls != 2 || svc.from != "" || svc.to != "" || svc.page != 2 || svc.status != "paid" {
		t.Fatalf("从详情返回丢失全部历史或筛选：%+v", svc)
	}
}

func TestOrderEmptyResetIncludesDateAndProduct(t *testing.T) {
	for _, query := range []string{"from=2026-10-01", "to=2026-10-05", "productId=11"} {
		body := orderListPageRaw(t, "?project=p-1&"+query, &orderPaginationService{}, orderPaginationProjects{})
		if !strings.Contains(body, `href="/admin/orders?project=p-1&amp;reset=1" data-order-filter-reset>重置</a>`) {
			t.Errorf("空态缺少重置入口：%s", query)
		}
	}
}

func TestOrderListPageDefault30DaysAndAllDates(t *testing.T) {
	defFrom, defTo := orderservice.DefaultOrderListDateRange(time.Now())
	svc := &orderPaginationService{total: 45}
	body := orderListPageRaw(t, "?project=p-1", svc, orderPaginationProjects{})
	if svc.from != defFrom || svc.to != defTo {
		t.Fatalf("直接访问 /admin/orders 应默认筛选近 30 天(UTC): got (%q, %q), want (%q, %q)", svc.from, svc.to, defFrom, defTo)
	}
	for _, want := range []string{
		`data-order-list-prefs`,
		`查看全部历史`,
		`allDates=1`,
		`value="` + defFrom + `"`,
		`value="` + defTo + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("默认近 30 天页面缺少 %q", want)
		}
	}

	svcAll := &orderPaginationService{total: 45}
	bodyAll := orderListPageRaw(t, "?project=p-1&allDates=1", svcAll, orderPaginationProjects{})
	if svcAll.from != "" || svcAll.to != "" {
		t.Fatalf("allDates=1 不应限制日期: got (%q, %q)", svcAll.from, svcAll.to)
	}
	for _, want := range []string{`当前正在查看全部历史订单`, `回到近 30 天`, `name="allDates" value="1"`} {
		if !strings.Contains(bodyAll, want) {
			t.Errorf("全部历史页面缺少 %q", want)
		}
	}
	next := regexp.MustCompile(`href="([^"]*page=2[^"]*)"`).FindStringSubmatch(bodyAll)
	if next == nil || !strings.Contains(next[1], "allDates=1") {
		t.Fatalf("全部历史翻页链接未保留 allDates=1：%v", next)
	}
}

func TestOrderListPageRendersAllTrackingNumbers(t *testing.T) {
	svc := &orderPaginationService{
		total: 1,
		list: []*orderdto.OrderResp{{
			ID:          201,
			OrderNo:     "ORD-MULTI-TRACK",
			Status:      "shipped",
			Currency:    "USD",
			Total:       9900,
			TrackingNos: []string{"SF-PKG-001", "UPS-PKG-002", "DHL-PKG-003"},
		}},
	}
	body := orderListPageRaw(t, "?project=p-1&allDates=1", svc, orderPaginationProjects{})
	for _, tn := range []string{"SF-PKG-001", "UPS-PKG-002", "DHL-PKG-003"} {
		if !strings.Contains(body, "<code>"+tn+"</code>") {
			t.Errorf("订单列表未渲染全部包裹运单号 %q", tn)
		}
	}
}

type stubImportCatalog struct {
	productcontract.ProductService
	opts  []*productcontract.VariantOptionResp
	snaps []*productcontract.VariantSnapshot
}

func (c stubImportCatalog) ListVariantOptions(context.Context, *productcontract.ListVariantOptionReq) ([]*productcontract.VariantOptionResp, error) {
	return c.opts, nil
}

func (c stubImportCatalog) VariantSnapshots(context.Context, []string, string) ([]*productcontract.VariantSnapshot, error) {
	return c.snaps, nil
}

type stubImportSvc struct {
	commitCalled     bool
	lastCommit       *orderdto.OrderImportCommitReq
	lastAttachmentID int64
	attachmentName   string
	attachmentBody   []byte
	real             *orderservice.Service
}

func (s *stubImportSvc) PreviewOrderImportAttachment(ctx context.Context, projectID, orderMode string,
	attachmentID int64, variants []orderdto.OrderImportVariantOption) (*orderdto.OrderImportPreviewResp, error) {
	s.lastAttachmentID = attachmentID
	return s.real.PreviewOrderImport(ctx, projectID, orderMode, s.attachmentName, s.attachmentBody, variants)
}

func (s *stubImportSvc) CommitOrderImport(_ context.Context, req *orderdto.OrderImportCommitReq) (*orderdto.OrderImportPreviewResp, error) {
	s.commitCalled = true
	s.lastCommit = req
	return &orderdto.OrderImportPreviewResp{
		ProjectID:    req.ProjectID,
		OrderMode:    req.OrderMode,
		Committed:    true,
		CreatedCount: len(req.Orders),
		CreatedOrders: []orderdto.OrderImportCreatedItem{{
			ID: 501, OrderNo: "GWP20261226IMP1", SheetName: "订单1", CustomerName: "张三", Total: 5980, Currency: "USD", ItemCount: 2,
		}},
	}, nil
}

func TestOrderImportDrawerPreviewAndCommitFlow(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodGet && (path == "/admin/orders" || path == "/admin/orders/pending")
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	catalog := stubImportCatalog{
		opts: []*productcontract.VariantOptionResp{
			{VariantID: "v-1", SKUCode: "SKU-DEMO-001", ProductName: "示例经典T恤", Enabled: true},
		},
		snaps: []*productcontract.VariantSnapshot{
			{VariantID: "v-1", ProductID: "prod-1", ProjectID: "p-1", SKU: "SKU-DEMO-001", ProductName: "示例经典T恤", VariantLabel: "红色 / L", Price: 3500, Enabled: true},
		},
	}
	impSvc := &stubImportSvc{real: &orderservice.Service{}}
	h := &orderImportHandle{
		preview:  impSvc.PreviewOrderImportAttachment,
		commit:   impSvc.CommitOrderImport,
		projects: orderPaginationProjects{}, catalog: catalog,
	}

	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(adminTemplatesDir(t), true))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/orders/import/new", h.OrderImportForm).Fragment()
	r.Stream().GET("/admin/orders/import/template", h.OrderImportTemplate)
	r.GET("/admin/orders/import/preview", h.OrderImportPreview).Fragment()
	r.POST("/admin/orders/import/commit", h.OrderImportCommit).Fragment()
	if err := r.Group("/admin/orders/import").BindViews(); err != nil {
		t.Fatal(err)
	}

	// 1. 打开媒体库选表第一步抽屉（不带文件输入）
	recForm := httptest.NewRecorder()
	r.ServeHTTP(recForm, httptest.NewRequest(http.MethodGet, "/admin/orders/import/new?project=p-1", nil))
	formHTML := recForm.Body.String()
	if recForm.Code != http.StatusOK || !strings.Contains(formHTML, `data-attach-pick`) || !strings.Contains(formHTML, `data-drawer-step`) || strings.Contains(formHTML, `type="file"`) {
		t.Fatalf("选表表单渲染异常: code=%d body=%s", recForm.Code, formHTML)
	}

	// 2. 下载模板
	recTpl := httptest.NewRecorder()
	r.ServeHTTP(recTpl, httptest.NewRequest(http.MethodGet, "/admin/orders/import/template", nil))
	if recTpl.Code != http.StatusOK || recTpl.Body.Len() == 0 {
		t.Fatalf("下载模板失败: code=%d len=%d", recTpl.Code, recTpl.Body.Len())
	}

	// 3. 按媒体库附件 ID 解析预览（GET + Query）
	impSvc.attachmentName = "order-import-template.xlsx"
	impSvc.attachmentBody = recTpl.Body.Bytes()
	reqPrev := httptest.NewRequest(http.MethodGet, "/admin/orders/import/preview?projectId=p-1&orderMode=dropship&attachmentId=9", nil)
	recPrev := httptest.NewRecorder()
	r.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK || impSvc.lastAttachmentID != 9 {
		t.Fatalf("解析预览失败: code=%d att=%d body=%s", recPrev.Code, impSvc.lastAttachmentID, recPrev.Body.String())
	}
	prevHTML := recPrev.Body.String()
	for _, want := range []string{`data-write-builder="order-import"`, `id="ord-imp-name-0"`, `SKU-DEMO-001`, `精确匹配 100%`, `待人工确认`} {
		if !strings.Contains(prevHTML, want) {
			t.Errorf("预览片段缺少 %q", want)
		}
	}

	// 4. JSON 整批提交并返回结果片段
	commitJSON := `{"projectId":"p-1","orderMode":"dropship","orders":[{"sheetName":"订单1","customerName":"张三","customerEmail":"buyer1@example.com","items":[{"variantId":"v-1","quantity":2,"unitPrice":"29.90"}]}]}`
	reqCommit := httptest.NewRequest(http.MethodPost, "/admin/orders/import/commit", strings.NewReader(commitJSON))
	reqCommit.Header.Set("Content-Type", "application/json")
	recCommit := httptest.NewRecorder()
	r.ServeHTTP(recCommit, reqCommit)
	if recCommit.Code != http.StatusOK || !impSvc.commitCalled {
		t.Fatalf("整批提交失败: code=%d called=%v body=%s", recCommit.Code, impSvc.commitCalled, recCommit.Body.String())
	}
	commitHTML := recCommit.Body.String()
	for _, want := range []string{`GWP20261226IMP1`, `/admin/orders/detail?project=p-1&amp;orderId=501`, `/admin/orders/pending?project=p-1`} {
		if !strings.Contains(commitHTML, want) {
			t.Errorf("结果片段缺少 %q: %s", want, commitHTML)
		}
	}
}

type testOrderService interface {
	SetRate(ctx context.Context, req *orderdto.SetRateReq) (res *orderdto.RateResp, err error)
	DeleteDiscountRule(ctx context.Context, projectID, id string) error
	orderActions
	couponActions
	shippingActions
	returnActions
}

func newOrderTestHandle(svc testOrderService, pages ...OrderPagePorts) *Handle {
	h := NewHandle(nil, pages...)
	h.orders = svc
	h.coupons = svc
	h.shipping = svc
	h.returns = svc
	h.setRate = svc.SetRate
	h.deleteDiscountRule = svc.DeleteDiscountRule
	return h
}
