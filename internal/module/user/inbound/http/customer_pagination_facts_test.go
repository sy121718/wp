package userhttp

import (
	"go_wp/pkg/pagination"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	projectcontract "go_wp/internal/module/project/contract"
	userdto "go_wp/internal/module/user/dto"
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
	list := &userdto.CustomerListResp{
		List:  []*userdto.CustomerResp{customerSample()},
		Total: 45, Pagination: pagination.NewPage(45, 2, 20),
		Counters: userdto.CustomerCounters{Total: 45, Active: 45, Verified: 45},
	}
	h := NewCustomerHandle(&fakeCustomerAdmin{list: list}, CustomerPageWiring{Orders: fakeOrderSummaryReader{}, Projects: fakeProjects{items: []projectcontract.ProjectResp{{ID: "p1", Name: "官网"}}}, Ports: CustomerPagePorts{}})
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
	h := NewCustomerHandle(&fakeCustomerAdmin{list: customerListSample()}, CustomerPageWiring{Orders: nil, Projects: fakeProjects{items: detailProjects()}, Ports: CustomerPagePorts{Rfm: &fakeRfmReader{res: res}}})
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
