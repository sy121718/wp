package customerhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/pagination"
)

func paginationNavOf(body string) string {
	start := strings.Index(body, `<nav class="pagination"`)
	if start < 0 {
		return ""
	}
	rest := body[start:]
	end := strings.Index(rest, "</nav>")
	if end < 0 {
		return ""
	}
	return rest[:end+len("</nav>")]
}

func TestCustomersListPaginationFactsWiring(t *testing.T) {
	list := &usercontract.CustomerListResp{
		List:  []*usercontract.CustomerResp{customerSample()},
		Total: 45, Pagination: pagination.NewPage(45, 2, 20),
		Counters: usercontract.CustomerCounters{Total: 45, Active: 45, Verified: 45},
	}
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: list},
		Projects: fakeProjects{items: []projectcontract.ProjectResp{{ID: "p1", Name: "官网"}}},
		Orders:   customerTestOrders{CustomerOrderSummaryReader: fakeOrderSummaryReader{}},
	})
	engine := newCustomerTestEngine(h)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers?keyword=alice&page=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("客户列表页返回 %d：%s", rec.Code, rec.Body.String())
	}

	nav := paginationNavOf(rec.Body.String())
	if nav == "" {
		t.Fatal("三页数据却没渲染分页条 —— handler 很可能没有把 pagination.Page 事实交给模板")
	}
	for _, want := range []string{

		"keyword=alice",

		"limit=20",

		"page=1", "page=3", `is-active">2</span>`,

		"共 45 条，第 21-40 条",
	} {
		if !strings.Contains(nav, want) {
			t.Errorf("分页条缺少 %q：\n%s", want, nav)
		}
	}
	if strings.Contains(nav, "…") {
		t.Errorf("三页不该出现省略号窗口：\n%s", nav)
	}
}

func TestCustomerRfmPaginationFactsKeepWindowAndSegment(t *testing.T) {
	res := rfmSample()
	res.Total = 45
	res.Pagination = pagination.NewPage(45, 2, 20)
	h := NewCustomerHandle(CustomerDeps{
		Users:    &fakeCustomerAdmin{list: customerListSample()},
		Projects: fakeProjects{items: detailProjects()},
		Orders:   customerTestOrders{CustomerRfmReader: &fakeRfmReader{res: res}},
	})
	engine := newCustomerTestEngine(h)
	engine.Group("").Page().GET("/admin/customers/rfm", h.CustomerRfmPage)
	if err := engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/admin/customers/rfm?range=month&segment=vip&page=2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("RFM 页返回 %d：%s", rec.Code, rec.Body.String())
	}

	nav := paginationNavOf(rec.Body.String())
	if nav == "" {
		t.Fatal("三页数据却没渲染分页条 —— handler 很可能没有把 pagination.Page 事实交给模板")
	}
	for _, want := range []string{"from=", "to=", "segment=vip", "limit=20", "page=1", "page=3",
		`is-active">2</span>`, "共 45 条"} {
		if !strings.Contains(nav, want) {
			t.Errorf("分页条缺少 %q：\n%s", want, nav)
		}
	}
}
