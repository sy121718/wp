package userhttp

import (
	userservice "go_wp/internal/module/user/service"
	"net/http"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const customerActivityPath = "/admin/customers/activity"

var customerActivityTitleLabel = userLabel{userenums.KeyCustomerActivityTitle, "活跃流失"}

// CustomerActivityPage 渲染客户活跃流失分析页：活跃 / 非活跃 + 生命周期 + 流失分层。
func (h *CustomerHandle) CustomerActivityPage(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomerRangePageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	pageview.RenderPage(c, CustomerActivityPageTemplate, h.customerActivityData(c, query))
}

// customerActivityData 取区间、工程与订单侧的活跃事实，组装成页面结构。
func (h *CustomerHandle) customerActivityData(c *web.Ctx, query *userdto.CustomerRangePageQuery) *userdto.CustomerActivityPageResp {
	ctx := c.Request().Context()
	rng := userservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())

	var projects []projectcontract.ProjectResp
	if h.projects != nil {
		if list, perr := h.projects.List(ctx); perr == nil {
			projects = list
		}
	}
	selected := projectcontract.PickSelected(query.Project, projects)

	view := &userdto.CustomerActivityPageResp{
		Title: customerLabelText(c, customerActivityTitleLabel),
		Path:  customerActivityPath,
		Range: rng,
	}
	if h.activity == nil {
		msg := customerUnavailableLabel.msg()
		view.ErrKey, view.ErrFallback, view.HasErr = msg.Key, msg.Fallback, true
		return view
	}
	if selected == "" {
		return view
	}
	res, err := h.activity.CustomerActivityByRange(ctx, &orderdto.CustomerActivityReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		msg := customerErrMsg(c, err)
		view.ErrKey, view.ErrFallback, view.HasErr = msg.Key, msg.Fallback, true
		return view
	}
	if res != nil {
		fillCustomerActivityPage(view, res)
	}
	return view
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
