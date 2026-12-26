package customerservice

import (
	"context"
	"testing"
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/pagination"
)

type customerListPages struct {
	usercontract.CustomerAdminPort
	pages []*usercontract.CustomerListResp
	calls int
}

func (f *customerListPages) ListCustomers(_ context.Context, req *usercontract.CustomerListReq) (*usercontract.CustomerListResp, error) {
	f.calls++
	if f.calls > len(f.pages) {
		panic("导出读取了未预期的页")
	}
	return f.pages[f.calls-1], nil
}

func TestExportRejectsIncompleteCustomerPages(t *testing.T) {
	row := []*usercontract.CustomerResp{{ID: 1}}
	first := &usercontract.CustomerListResp{Total: 2, List: row, Pagination: pagination.NewPage(2, 1, 1)}
	for _, pages := range [][]*usercontract.CustomerListResp{
		{nil},
		{{Total: 2, List: row, Pagination: pagination.NewPage(1, 1, 1)}},
		{{Total: 1, Pagination: pagination.NewPage(1, 1, 1)}},
		{first, first},
	} {
		f := &customerListPages{pages: pages}
		s := CustomerSearch{Customers: f}
		if rows, err := s.Export(context.Background(), &customerdto.CustomerExportQuery{}); err == nil || len(rows) > 0 {
			t.Fatalf("不得导出不完整结果 %v %v", rows, err)
		}
	}
	f := &customerListPages{pages: []*usercontract.CustomerListResp{{Total: 1, List: row, Pagination: pagination.NewPage(1, 1, 1)}}}
	s := CustomerSearch{Customers: f}
	if rows, err := s.Export(context.Background(), &customerdto.CustomerExportQuery{}); err != nil || len(rows) != 1 || f.calls != 1 {
		t.Fatalf("末页恰好装满时应一次结束 %v %v", rows, err)
	}
}

func TestCustomerCalendarPresets(t *testing.T) {
	for _, tc := range []struct{ today, key, from, to, prevFrom, prevTo string }{
		{"2024-03-31", "lastMonth", "2024-02-01", "2024-02-29", "2024-01-03", "2024-01-31"},
		{"2025-01-01", "lastMonth", "2024-12-01", "2024-12-31", "2024-10-31", "2024-11-30"},
		{"2024-03-01", "yesterday", "2024-02-29", "2024-02-29", "2024-02-28", "2024-02-28"},
		{"2026-01-01", "yesterday", "2025-12-31", "2025-12-31", "2025-12-30", "2025-12-30"},
	} {
		now, _ := time.Parse(time.DateOnly, tc.today)
		rng := CustomerOverviewRange(tc.key, "", "", now)
		from, to, ok := CustomerPreviousRange(rng)
		if rng.From != tc.from || rng.To != tc.to || !ok || from != tc.prevFrom || to != tc.prevTo {
			t.Fatalf("日期区间 %v 实际 %+v 上期 %s~%s", tc, rng, from, to)
		}
	}
}
