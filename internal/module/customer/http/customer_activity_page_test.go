package customerhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
)

type activityReport struct {
	ordercontract.CustomerActivityReader
	called bool
}

func (a *activityReport) CustomerActivityByRange(_ context.Context, req *ordercontract.CustomerActivityReq) (*orderdto.CustomerActivityResp, error) {
	a.called = true
	return &orderdto.CustomerActivityResp{ProjectID: req.ProjectID, ObservationDate: req.To, TotalBuyers: 3, ActivePct: 66.7,
		LifeRows: []*orderdto.CustomerActivityLifeRow{{Key: "gold", Active: 2, Monthly: 1, NonMonthly: 1}},
		Churn:    []*orderdto.CustomerActivitySlice{{Key: "red", Customers: 1, SharePct: 100}}}, nil
}

func TestCustomerActivityReportRendersFactsAndEmptyScope(t *testing.T) {
	for _, hasProject := range []bool{false, true} {
		projects := fakeProjects{}
		if hasProject {
			projects.items = detailProjects()
		}
		reader := &activityReport{}
		h := NewCustomerHandle(CustomerDeps{
			Users:    &fakeCustomerAdmin{},
			Projects: projects,
			Orders:   customerTestOrders{CustomerActivityReader: reader},
		})
		engine := newCustomerTestEngine(h)
		engine.Group("").Page().GET("/admin/customers/activity", h.CustomerActivityPage)
		if err := engine.Group("/admin/customers").BindViews(); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/customers/activity?from=2026-01-02&to=2026-01-05", nil))
		if rec.Code != http.StatusOK || reader.called != hasProject {
			t.Fatalf("工程状态 %v，读取 %v，HTTP %d", hasProject, reader.called, rec.Code)
		}
		body := rec.Body.String()
		for _, date := range []string{"2026-01-02", "2026-01-05"} {
			if !strings.Contains(body, `value="`+date+`"`) {
				t.Fatalf("工程状态 %v，区间未回显 %s", hasProject, date)
			}
		}
		for _, fact := range []string{"黄金", "6 ~ 9 个月", "66.7%"} {
			if strings.Contains(body, fact) != hasProject {
				t.Fatalf("工程状态 %v，分层结果 %q 有误", hasProject, fact)
			}
		}
		if strings.Contains(body, "这段时间里没有可统计的客户") == hasProject {
			t.Fatal("无工程空态有误")
		}
	}
}
