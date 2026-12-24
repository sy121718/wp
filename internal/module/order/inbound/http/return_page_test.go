package orderhttp

import (
	"context"
	inventorycontract "go_wp/internal/module/inventory/contract"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

type returnLabelsService struct {
	ordercontract.OrderService
	list      *orderdto.ReturnListResp
	detail    *orderdto.ReturnDetailResp
	listErr   error
	detailErr error
}

type returnWarehouseFixture struct {
	inventorycontract.InventoryService
	rows []*inventorycontract.WarehouseResp
}

func (w returnWarehouseFixture) ListWarehouses(context.Context, *inventorycontract.ListWarehouseReq) ([]*inventorycontract.WarehouseResp, error) {
	return w.rows, nil
}

func TestReturnApprovalRendersWarehouseCodeAndDefault(t *testing.T) {
	rec := httptest.NewRecorder()
	cap := &returnPageCapture{delegate: templates.NewJetHTMLRender(adminTemplatesDir(t), true)}
	view.SetAdminPort(view.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && path == "/api/order/return/approve"
		},
	})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
	svc := &returnLabelsService{detail: returnStatusSampleDetail("requested", "paid")}
	svc.detail.Return.ProjectID = "p1"
	warehouses := returnWarehouseFixture{rows: []*inventorycontract.WarehouseResp{{ID: "wh-1", Name: "主仓", Code: "HQ", IsDefault: true}}}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(cap)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/returns/action", NewHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}, Inventory: warehouses, Dict: nil}).ReturnActionPage).Page("admin/order/return_action.html")
	if err := r.Group("/admin/returns/action").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/returns/action?action=approve&returnId=1&project=p1", nil))
	if cap.err != nil || rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<option value="wh-1">主仓（HQ） · 默认仓</option>`) {
		t.Fatalf("非空仓库必须渲染真实编码与默认仓标记：status=%d，error=%v", rec.Code, cap.err)
	}
}

func (s *returnLabelsService) ListReturns(_ context.Context, _ *orderdto.ReturnListReq) (*orderdto.ReturnListResp, error) {

	if s.list == nil && s.listErr == nil {
		return &orderdto.ReturnListResp{}, nil
	}
	return s.list, s.listErr
}

func (s *returnLabelsService) GetReturn(_ context.Context, _ uint64) (*orderdto.ReturnDetailResp, error) {
	return s.detail, s.detailErr
}

type returnPageCapture struct {
	delegate web.Renderer
	name     string
	status   int
	data     map[string]any
	err      error
}

func (r *returnPageCapture) ViewDeclarations() (map[string]web.ViewBinding, error) {
	if c, ok := r.delegate.(web.ViewCatalog); ok {
		return c.ViewDeclarations()
	}
	return nil, nil
}

func (r *returnPageCapture) CheckView(v web.ViewBinding) error {
	if c, ok := r.delegate.(web.ViewCatalog); ok {
		return c.CheckView(v)
	}
	return nil
}

func (r *returnPageCapture) View(w http.ResponseWriter, req *http.Request, status int, name string, data any) error {
	r.name = name
	r.status = status
	r.data, _ = data.(map[string]any)
	r.err = r.delegate.View(w, req, status, name, data)
	return r.err
}

func adminTemplatesDir(t *testing.T) string {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 拿不到本文件路径")
	}
	dir := filepath.Join(filepath.Dir(self), "..", "..", "..", "..", "templates")
	if _, err := os.Stat(filepath.Join(dir, "admin", "order", "returns.html")); err != nil {
		t.Fatalf("模板目录定位失败: %v", err)
	}
	return dir
}

func renderReturnsPage(t *testing.T, query string, svc *returnLabelsService) string {
	t.Helper()
	rec := httptest.NewRecorder()
	cap := &returnPageCapture{delegate: templates.NewJetHTMLRender(adminTemplatesDir(t), true)}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(cap)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/test/returns", NewHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}, Inventory: nil, Dict: nil}).ReturnsPage).Page(ReturnListPageTemplate)
	if err := r.Group("/test/returns").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/test/returns"+query, nil))
	if cap.err != nil {
		t.Fatalf("模板渲染失败: %v", cap.err)
	}
	if cap.name != "admin/order/returns.html" {
		t.Fatalf("模板名 = %q", cap.name)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	if strings.Contains(body, "{{") {
		t.Fatalf("输出残留模板语法字面量（渲染中途截断）")
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
		t.Fatalf("页面没有渲染完整（末尾不是 </html>），末尾 = %q", tailOf(body, 120))
	}
	return body
}

func renderReturnDetailPage(t *testing.T, query string, svc *returnLabelsService) string {
	t.Helper()
	rec := httptest.NewRecorder()
	cap := &returnPageCapture{delegate: templates.NewJetHTMLRender(adminTemplatesDir(t), true)}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.SetRenderer(cap)
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	r.GET("/admin/returns/detail", NewHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}, Inventory: nil, Dict: nil}).ReturnDetailPage).Page("admin/order/return_detail.html")
	if err := r.Group("/admin/returns/detail").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/returns/detail"+query, nil))
	if cap.err != nil {
		t.Fatalf("模板渲染失败: %v", cap.err)
	}
	if cap.name != "admin/order/return_detail.html" {
		t.Fatalf("模板名 = %q", cap.name)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "{{") {
		t.Fatalf("输出残留模板语法字面量（渲染中途截断）")
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
		t.Fatalf("页面没有渲染完整（末尾不是 </html>），末尾 = %q", tailOf(body, 120))
	}
	return body
}

func tailOf(s string, n int) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) <= n {
		return trimmed
	}
	return trimmed[len(trimmed)-n:]
}

func returnStatusSampleDetail(returnStatus, orderStatus string) *orderdto.ReturnDetailResp {
	return &orderdto.ReturnDetailResp{
		Return: &orderdto.ReturnResp{
			ID: 7, ProjectID: "p-1", ReturnNo: "R-7", OrderID: 3, OrderNo: "O-3",
			Status: returnStatus,
		},
		Order: &orderdto.OrderResp{
			ID: 3, OrderNo: "O-3", Status: orderStatus,
			Currency: "CNY", Total: 12345,
		},
	}
}

func TestReturnStatusFactsMirrorEnumsTruth(t *testing.T) {
	cases := []struct {
		name   string
		status string
	}{
		{"已知：待审核", "requested"},
		{"已知：待收货", "approved"},
		{"已知：已入库待退款", "received"},
		{"已知：已完成", "completed"},
		{"已知：已拒绝", "rejected"},
		{"已知：已撤销", "cancelled"},
		{"空串显示破折号", ""},
		{"纯空白等同空串", " \t\n "},
		{"带空白的已知值仍命中词条", "  received  "},
		{"未知值原样保留（含首尾空白，不 trim）", " unknown "},
		{"未知值里的 HTML 原样交给模板转义", "<b>x</b>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := returnStatusPageFacts([]string{tc.status}, "", nil, nil)
			got, ok := facts[tc.status]
			if !ok {
				t.Fatalf("map 键必须是**原始**状态值 %q，实际键表 = %v", tc.status, keysOf(facts))
			}
			key, fallback := orderenums.ReturnStatusLabel(tc.status)
			if got.Key != key || got.Fallback != fallback {
				t.Fatalf("事实 (%q, %q) 与枚举真源 (%q, %q) 不一致", got.Key, got.Fallback, key, fallback)
			}
		})
	}
}

func TestOrderStatusFactsMirrorEnumsTruth(t *testing.T) {
	for _, status := range []string{"pending", "paid", "shipped", "completed", "cancelled", "refunded", "", " \t ", "  shipped  ", " nope "} {
		t.Run(status, func(t *testing.T) {
			detail := &orderdto.ReturnDetailResp{Order: &orderdto.OrderResp{Status: status}}
			got, ok := orderStatusPageFacts(nil, detail)[status]
			if !ok {
				t.Fatalf("订单状态 %q 没进事实表", status)
			}
			key, fallback := orderenums.OrderStatusLabel(status)
			if got.Key != key || got.Fallback != fallback {
				t.Fatalf("事实 (%q, %q) 与枚举真源 (%q, %q) 不一致", got.Key, got.Fallback, key, fallback)
			}
		})
	}
}

func TestStatusPageFactsCollectEveryRenderedStatus(t *testing.T) {
	returns := []*orderdto.ReturnResp{
		nil,
		{Status: "approved"},
		{Status: "approved"},
		{Status: "rejected"},
	}
	detail := returnStatusSampleDetail("requested", "paid")

	returnFacts := returnStatusPageFacts(returnStatusValues, "rejected", returns, detail)
	for _, want := range append(append([]string{}, returnStatusValues...), "approved", "rejected", "requested") {
		if _, ok := returnFacts[want]; !ok {
			t.Fatalf("退货事实表缺少 %q，键表 = %v", want, keysOf(returnFacts))
		}
	}

	if got := returnFacts[""]; got.Key != "" || got.Fallback != "—" {
		t.Fatalf("空状态事实 = %+v", got)
	}

	orderFacts := orderStatusPageFacts(orderStatusValues, detail)
	for _, want := range append(append([]string{}, orderStatusValues...), "paid") {
		if _, ok := orderFacts[want]; !ok {
			t.Fatalf("订单事实表缺少 %q，键表 = %v", want, keysOf(orderFacts))
		}
	}

	for _, tc := range []struct {
		name   string
		detail *orderdto.ReturnDetailResp
	}{
		{"无详情", nil},
		{"详情里没有退货单", &orderdto.ReturnDetailResp{Order: &orderdto.OrderResp{Status: "paid"}}},
		{"详情里没有订单", &orderdto.ReturnDetailResp{Return: &orderdto.ReturnResp{Status: "approved"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := returnStatusPageFacts(returnStatusValues, "", nil, tc.detail)
			if len(facts) != len(returnStatusValues) {
				t.Fatalf("只应含白名单取值（无筛选、无列表、无详情），实际 %v", keysOf(facts))
			}
			_ = orderStatusPageFacts(orderStatusValues, tc.detail)
		})
	}
}

func TestStatusLabelFactHasNoFunctionField(t *testing.T) {
	typ := reflect.TypeOf(orderdto.StatusLabelFact{})
	if typ.NumField() != 2 {
		t.Fatalf("事实字段数 = %d，want 2", typ.NumField())
	}
	for i := 0; i < typ.NumField(); i++ {
		if kind := typ.Field(i).Type.Kind(); kind == reflect.Func {
			t.Fatalf("字段 %s 是函数类型", typ.Field(i).Name)
		}
	}
}

func TestReturnsPageRendersStatusLabelsFromFacts(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		orderenums.ReturnStatusKeyRequested: {"en-US": "Awaiting review", "zh-CN": "待审核"},
		"ordProcessing":                     {"en-US": "Processing", "zh-CN": "待处理"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	svc := func() *returnLabelsService {
		return &returnLabelsService{
			list: &orderdto.ReturnListResp{
				Total: 1,
				List:  []*orderdto.ReturnResp{{ID: 9, ReturnNo: "R-9", Status: "approved"}},
			},
			detail: returnStatusSampleDetail("requested", "paid"),
		}
	}

	for _, tc := range []struct {
		lang          string
		wantRequested string
		wantOrderPaid string
	}{
		{"zh-CN", "待审核", "待处理"},
		{"en-US", "Awaiting review", "Processing"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			detailBody := renderReturnDetailPage(t, "?project=p-1&returnId=7&lang="+tc.lang, svc())
			if !strings.Contains(detailBody, `badge-warn">`+tc.wantRequested+`</span>`) {
				t.Fatalf("详情退货状态未按 %s 取词", tc.lang)
			}
			if !strings.Contains(detailBody, `badge-info">`+tc.wantOrderPaid+`</span>`) {
				t.Fatalf("摘要订单状态未按 %s 取词", tc.lang)
			}

			listBody := renderReturnsPage(t, "?project=p-1&lang="+tc.lang, svc())
			if !strings.Contains(listBody, `badge-warn">待收货</span>`) {
				t.Fatalf("列表行状态未取自退货事实表（缺词条应回落兜底文本）")
			}
		})
	}
}

func TestReturnsPageStatusLabelsHandleUnknownAndEmpty(t *testing.T) {
	i18n.InjectForTest(nil, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	t.Run("未知状态原样且被转义", func(t *testing.T) {
		body := renderReturnDetailPage(t, "?project=p-1&returnId=7", &returnLabelsService{
			detail: returnStatusSampleDetail("<script>alert(1)</script>", "paid"),
		})
		if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
			t.Fatalf("未知状态没有按原值转义输出")
		}
		if strings.Contains(body, "<script>alert(1)</script>") {
			t.Fatalf("未知状态被当成 HTML 直接输出（转义失效）")
		}
	})

	t.Run("跨工程退货详情与动作页被拦截", func(t *testing.T) {
		svc := &returnLabelsService{detail: returnStatusSampleDetail("requested", "paid")}
		rec := httptest.NewRecorder()
		cap := &returnPageCapture{delegate: templates.NewJetHTMLRender(adminTemplatesDir(t), true)}
		r := web.New(nil)
		view.InstallOnRouter(r)
		r.SetRenderer(cap)
		r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		r.GET("/admin/returns/detail", NewHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}}).ReturnDetailPage).Page("admin/order/return_detail.html")
		if err := r.Group("/admin/returns/detail").BindViews(); err != nil {
			t.Fatal(err)
		}
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/returns/detail?project=p-other&returnId=7", nil))
		if rec.Code == http.StatusOK || cap.name == "admin/order/return_detail.html" {
			t.Fatalf("跨工程退货详情不得渲染目标页: status=%d template=%s", rec.Code, cap.name)
		}

		rec2 := httptest.NewRecorder()
		cap2 := &returnPageCapture{delegate: templates.NewJetHTMLRender(adminTemplatesDir(t), true)}
		r2 := web.New(nil)
		view.InstallOnRouter(r2)
		r2.SetRenderer(cap2)
		r2.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
		r2.GET("/admin/returns/action", NewHandle(svc, OrderPagePorts{Projects: orderPaginationProjects{}}).ReturnActionPage).Page("admin/order/return_action.html")
		if err := r2.Group("/admin/returns/action").BindViews(); err != nil {
			t.Fatal(err)
		}
		r2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/admin/returns/action?action=approve&project=p-other&returnId=7", nil))
		if rec2.Code == http.StatusOK || cap2.name == "admin/order/return_action.html" {
			t.Fatalf("跨工程退货动作页不得渲染目标页: status=%d template=%s", rec2.Code, cap2.name)
		}
	})

	t.Run("纯空白状态显示破折号", func(t *testing.T) {
		body := renderReturnsPage(t, "?project=p-1", &returnLabelsService{
			list: &orderdto.ReturnListResp{
				Total: 1,
				List:  []*orderdto.ReturnResp{{ID: 5, ReturnNo: "R-5", Status: "   "}},
			},
		})
		if !strings.Contains(body, `badge-mute">—</span>`) {
			t.Fatalf("空白状态应显示破折号")
		}
	})

	t.Run("空列表下的未知筛选值原样显示", func(t *testing.T) {
		body := renderReturnsPage(t, "?project=p-1&status=unknown-status", &returnLabelsService{
			list: &orderdto.ReturnListResp{Total: 0},
		})
		if !strings.Contains(body, "unknown-status") {
			t.Fatalf("空态筛选提示没有显示原始筛选值")
		}
	})
}

func keysOf(facts map[string]orderdto.StatusLabelFact) []string {
	out := make([]string, 0, len(facts))
	for k := range facts {
		out = append(out, k)
	}
	return out
}
