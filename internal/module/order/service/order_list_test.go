package orderservice

import (
	"context"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

func TestOrderDetailAccessByScope(t *testing.T) {
	frozen := new(utils.JSONTime)
	for _, tc := range []struct {
		status             string
		frozen             *utils.JSONTime
		pending, completed bool
	}{
		{"pending", nil, true, false},
		{"partial_shipped", nil, true, false},
		{"shipped", frozen, false, false},
		{"completed", nil, false, false},
		{"completed", frozen, false, true},
		{"cancelled", nil, false, false},
	} {
		head := &orderdto.OrderResp{Status: tc.status, FrozenAt: tc.frozen}
		if (OrderDetailAccess{}).Allows(head) || !(OrderDetailAccess{All: true}).Allows(head) ||
			(OrderDetailAccess{Pending: true}).Allows(head) != tc.pending ||
			(OrderDetailAccess{Completed: true}).Allows(head) != tc.completed {
			t.Errorf("详情权限与订单范围不匹配：%+v", tc)
		}
	}
}

type scopedOrderReader struct{ t *testing.T }

func (r scopedOrderReader) ListOrders(_ context.Context, req *orderdto.ListOrderReq) (*orderdto.OrderListResp, error) {
	if req.IDs == nil || len(req.IDs) > 0 || req.From != "" || req.To != "" {
		r.t.Fatalf("我的订单必须显式按空集合筛选，保留空区间：%+v", req)
	}
	return &orderdto.OrderListResp{List: []*orderdto.OrderResp{{ID: 123, Status: "paid"}}, CountsAll: 7, Counts: map[string]int64{"paid": 2}, Pagination: pagination.NewPage(2, req.Page, req.Limit)}, nil
}

func TestQueryOrderListWithoutProjectNeedsNoReader(t *testing.T) {
	result, err := QueryOrderList(context.Background(), &orderdto.OrderListPageQuery{}, OrderListScope{})
	if err != nil || result.SelectedProject != "" || len(result.Orders) != 0 {
		t.Fatalf("无工程时不能查询订单：%+v %v", result, err)
	}
}

func TestQueryOrderListScopeAndEffectiveFilters(t *testing.T) {
	scope := OrderListScope{Orders: scopedOrderReader{t}, MineOnly: true, Projects: []projectcontract.ProjectResp{{ID: "p1"}}}
	query := &orderdto.OrderListPageQuery{Project: "p1", Status: " paid ", Page: "42", Limit: "999", Preset: "custom"}
	got, err := QueryOrderList(context.Background(), query, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Orders) != 1 || got.Orders[0].ID != 123 || got.Orders[0].DetailAllowed || !got.HasFilter || got.FilterParams["preset"] != "custom" || got.FilterParams["limit"] != "100" || got.Pagination.Page != 1 {
		t.Fatalf("详情或筛选上下文错误：%+v", got)
	}
	for _, tab := range got.StatusTabs {
		want := map[string]int64{"": 7, "paid": 2}[tab.Value]
		if tab.Count != want || tab.Selected != (tab.Value == "paid") {
			t.Errorf("状态筛选错误：%+v", tab)
		}
	}
}
