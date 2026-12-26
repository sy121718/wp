package userhttp

import (
	"net/http"

	orderdto "go_wp/internal/module/order/dto"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	"go_wp/pkg/web"
)

const customerActivityPath = "/admin/customers/activity"

// CustomerActivityPage 渲染客户活跃流失分析页：活跃 / 非活跃 + 生命周期 + 流失分层。
func (h *CustomerHandle) CustomerActivityPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	view := &userdto.CustomerActivityPageResp{
		Path:  customerActivityPath,
		Range: rng,
	}
	if h.activity == nil {
		return nil, userenums.Err(userenums.KeyCustomerCapabilityMissing)
	}
	if selected == "" {
		return view, nil
	}
	res, err := h.activity.CustomerActivityByRange(ctx, &orderdto.CustomerActivityReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, err
	}
	if res != nil {
		fillCustomerActivityPage(view, res)
	}
	return view, nil
}

// fillCustomerActivityPage 把订单侧的活跃事实换算成页面结构（含各分层占比）。
func fillCustomerActivityPage(view *userdto.CustomerActivityPageResp, res *orderdto.CustomerActivityResp) {
	view.Ready = true
	view.ObservationDate = res.ObservationDate
	view.TotalBuyers = res.TotalBuyers
	view.ActivePct = utils.ClampPct(float64(res.Active.Customers), float64(res.TotalBuyers))
	view.Active = customerActivityGroupOf(res.Active)
	view.Inactive = customerActivityGroupOf(res.Inactive)
	view.LifeRows = customerLifeRowsOf(res.Active)

	inactiveTotal := float64(res.Inactive.Customers)
	view.Churn = make([]*userdto.CustomerActivitySliceResp, 0, len(res.Churn))
	for _, it := range res.Churn {
		if it == nil {
			continue
		}
		view.Churn = append(view.Churn, &userdto.CustomerActivitySliceResp{
			Key: it.Key, LabelKey: it.LabelKey, Customers: it.Customers,
			SharePct: utils.ClampPct(float64(it.Customers), inactiveTotal),
		})
	}
	view.OrderDist = make([]*userdto.CustomerActivityDistResp, 0, len(res.OrderDist))
	for _, it := range res.OrderDist {
		if it == nil {
			continue
		}
		view.OrderDist = append(view.OrderDist, &userdto.CustomerActivityDistResp{
			OrderCount: it.OrderCount, Customers: it.Customers,
			SharePct: utils.ClampPct(float64(it.Customers), inactiveTotal),
		})
	}
}

func customerActivityGroupOf(g orderdto.CustomerActivityGroup) userdto.CustomerActivityGroupResp {
	out := userdto.CustomerActivityGroupResp{
		Customers:  g.Customers,
		Monthly:    g.Monthly,
		NonMonthly: g.NonMonthly,
	}
	out.Lifecycle = customerActivitySlicesOf(g.Lifecycle, float64(g.Customers))
	out.MonthlyLifecycle = customerActivitySlicesOf(g.MonthlyLifecycle, float64(g.Monthly))
	out.NonMonthlyLifecycle = customerActivitySlicesOf(g.NonMonthlyLifecycle, float64(g.NonMonthly))
	return out
}

func customerActivitySlicesOf(list []*orderdto.CustomerActivitySlice, total float64) []*userdto.CustomerActivitySliceResp {
	out := make([]*userdto.CustomerActivitySliceResp, 0, len(list))
	for _, it := range list {
		if it == nil {
			continue
		}
		out = append(out, &userdto.CustomerActivitySliceResp{
			Key: it.Key, LabelKey: it.LabelKey, Customers: it.Customers,
			SharePct: utils.ClampPct(float64(it.Customers), total),
		})
	}
	return out
}

// customerLifeRowsOf 把生命周期三个分层并成一行（活跃 / 月度活跃 / 非月度活跃）。
func customerLifeRowsOf(g orderdto.CustomerActivityGroup) []*userdto.CustomerActivityLifeRow {
	out := make([]*userdto.CustomerActivityLifeRow, 0, len(g.Lifecycle))
	for i, it := range g.Lifecycle {
		if it == nil {
			continue
		}
		row := &userdto.CustomerActivityLifeRow{Key: it.Key, LabelKey: it.LabelKey, Active: it.Customers}
		if i < len(g.MonthlyLifecycle) && g.MonthlyLifecycle[i] != nil {
			row.Monthly = g.MonthlyLifecycle[i].Customers
		}
		if i < len(g.NonMonthlyLifecycle) && g.NonMonthlyLifecycle[i] != nil {
			row.NonMonthly = g.NonMonthlyLifecycle[i].Customers
		}
		out = append(out, row)
	}
	return out
}
