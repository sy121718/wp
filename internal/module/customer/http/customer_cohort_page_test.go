package customerhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
)

func TestCustomerRangePagesKeepSelectedProjectInFilters(t *testing.T) {
	for _, path := range []string{"/admin/customers/cohort", "/admin/customers/activity"} {
		t.Run(path, func(t *testing.T) {
			cohort := &fakeCohortReader{res: cohortSample()}
			h := NewCustomerHandle(CustomerDeps{
				Users: &fakeCustomerAdmin{},
				Projects: fakeProjects{items: []projectcontract.ProjectResp{
					{ID: "p1", Name: "首个工程"}, {ID: "p2", Name: "选中工程"},
				}},
				Orders: customerTestOrders{CustomerCohortReader: cohort, CustomerActivityReader: &activityReport{}},
			})
			engine := newCustomerTestEngine(h)
			handler := h.CustomerCohortPage
			if path == "/admin/customers/activity" {
				handler = h.CustomerActivityPage
			}
			engine.Group("").Page().GET(path, handler)
			if err := engine.Group("/admin/customers").BindViews(); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?project=p2&from=2026-01-02&to=2026-01-05", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("HTTP %d：%s", rec.Code, rec.Body.String())
			}
			for _, want := range []string{`name="project" value="p2"`, `href="` + path + `?project=p2"`} {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("日期筛选和重置必须保留已授权的第二个工程，缺少 %s", want)
				}
			}
			if path == "/admin/customers/cohort" && (cohort.got == nil || cohort.got.ProjectID != "p2") {
				t.Fatalf("群组查询未使用选中工程：%+v", cohort.got)
			}
		})
	}
}

type fakeCohortReader struct {
	res  *orderdto.CustomerCohortResp
	err  error
	got  *orderdto.CustomerCohortReq
	call int
}

func (f *fakeCohortReader) CustomerCohortByRange(_ context.Context, req *orderdto.CustomerCohortReq) (*orderdto.CustomerCohortResp, error) {
	f.call++
	f.got = req
	if f.err != nil {
		return nil, f.err
	}
	return f.res, nil
}

func cohortSample() *orderdto.CustomerCohortResp {
	return &orderdto.CustomerCohortResp{
		ProjectID: "11111111-1111-1111-1111-111111111111",
		From:      "2026-07-01", To: "2026-09-30",
		Months: 3, MonthIndices: []int{0, 1, 2}, Cohorts: 2, Customers: 3,
		Rows: []orderdto.CustomerCohortRow{
			{
				CohortMonth: "2026-07", CohortSize: 2,
				Cells: []orderdto.CustomerCohortCell{
					{MonthIndex: 0, Month: "2026-07", ActiveCustomers: 2, RetentionRatePct: 100, Reached: true},
					{MonthIndex: 1, Month: "2026-08", ActiveCustomers: 1, RetentionRatePct: 50, Reached: true},
					{MonthIndex: 2, Month: "2026-09", ActiveCustomers: 0, RetentionRatePct: 0, Reached: true},
				},
			},
			{
				CohortMonth: "2026-08", CohortSize: 1,
				Cells: []orderdto.CustomerCohortCell{
					{MonthIndex: 0, Month: "2026-08", ActiveCustomers: 1, RetentionRatePct: 100, Reached: true},
					{MonthIndex: 1, Month: "2026-09", ActiveCustomers: 1, RetentionRatePct: 100, Reached: true},
					{MonthIndex: 2, Month: "2026-10", ActiveCustomers: 0, RetentionRatePct: 0, Reached: false},
				},
			},
		},
	}
}

func TestCustomerCohortPageRendersMatrix(t *testing.T) {
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerCohortReader: &fakeCohortReader{res: cohortSample()}},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/cohort", h.CustomerCohortPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/cohort?range=year", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d（标题漏设也是一种 500）", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"群组留存", "2026-07", "2026-08", "100.0%", "50.0%",
		"首月", "+1月", "+2月",

		"3",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("群组留存页缺少 %q", want)
		}
	}

	if n := strings.Count(body, "<th>") + strings.Count(body, "<th "); n != 5 {
		t.Errorf("表头应为 5 列，实得 %d（判据要锚定标签名，<thead 也以 <th 开头）", n)
	}
}

func TestCustomerCohortPageFutureMonthIsBlank(t *testing.T) {
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerCohortReader: &fakeCohortReader{res: cohortSample()}},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/cohort", h.CustomerCohortPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/cohort", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "—") {
		t.Error("未到达的月份应显示为占位符（—），而不是 0.0%")
	}

	if n := strings.Count(body, ">0.0%<"); n != 1 {
		t.Errorf("只有「已到达且无人」的那一格才该显示 0.0%%，实得 %d 处", n)
	}

	if n := strings.Count(body, ">—<"); n != 1 {
		t.Errorf("未到达的月份应恰好占 1 格，实得 %d 格", n)
	}
}

func TestCustomerCohortPageWithoutPortShowsNotice(t *testing.T) {
	useCustomerFailureMessages(t)
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{},
		Projects: fakeProjects{items: detailProjects()},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/cohort", h.CustomerCohortPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/cohort", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("响应 %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "群组留存暂时不可用") {
		t.Error("端口缺席时应显示「暂时不可用」的说明")
	}

	if strings.Contains(body, "<table") {
		t.Error("失败页不应渲染统计表格")
	}
	if strings.Contains(body, "100.0%") {
		t.Error("端口缺席时不该出现任何留存数字")
	}
	if strings.Contains(body, "这段时间里没有新客户") {
		t.Error("端口缺席不等于「这段时间没有新客户」—— 两种空不能共用文案")
	}
}

func TestCustomerCohortPageWithoutProjectsShowsEmpty(t *testing.T) {
	reader := &fakeCohortReader{res: cohortSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{},
		Projects: fakeProjects{},
		Orders:   customerTestOrders{CustomerCohortReader: reader},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/cohort", h.CustomerCohortPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/cohort", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("响应 %d", rec.Code)
	}
	if reader.call != 0 {
		t.Error("没有工程时不该去查订单模块（那边会直接拒）")
	}
	if !strings.Contains(rec.Body.String(), "这段时间里没有新客户") {
		t.Error("没有工程时应显示空态说明")
	}
}

func TestCustomerCohortPagePassesWindow(t *testing.T) {
	reader := &fakeCohortReader{res: cohortSample()}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerCohortReader: reader},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/cohort", h.CustomerCohortPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/cohort?range=month", nil))
	if reader.got == nil {
		t.Fatal("没有向订单模块取群组留存")
	}
	if reader.got.ProjectID == "" {
		t.Error("必须带上工程（订单侧聚合都要显式工程作用域）")
	}
	if len(reader.got.From) != 10 || len(reader.got.To) != 10 {
		t.Errorf("区间应被解析成 YYYY-MM-DD，实得 %q ~ %q", reader.got.From, reader.got.To)
	}
}
