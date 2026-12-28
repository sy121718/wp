package customerhttp

import (
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	customerenums "go_wp/internal/module/customer/enums"
	customerservice "go_wp/internal/module/customer/service"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *CustomerHandle) CustomerCohortPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	if h.orders == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCohortUnavailable)
	}
	var res *ordercontract.CustomerCohortResp
	if selected != "" {
		res, err = h.orders.CustomerCohortByRange(c.Context(), &ordercontract.CustomerCohortReq{ProjectID: selected, From: rng.From, To: rng.To})
		if err != nil {
			return nil, err
		}
	}
	view := &customerdto.CustomerCohort{Range: rng, CohortReady: res != nil}
	if res != nil {
		view.Cohorts, view.Customers = res.Cohorts, res.Customers
		view.Rows = res.Rows
		view.MonthIndices = res.MonthIndices
	}
	return view, nil
}

func (h *CustomerHandle) CustomerOverviewPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	growth, prev, trend, err := h.customerOverviewFacts(c, selected, rng)
	if err != nil {
		return nil, err
	}
	view := &customerdto.CustomerGrowth{Range: rng, SelectedProject: selected, Growth: growth}
	if growth != nil && prev != nil {
		view.OrderingChg = customerservice.CustomerChangeOf(growth.OrderingCustomers, prev.OrderingCustomers)
		view.NewChg = customerservice.CustomerChangeOf(growth.NewCustomers, prev.NewCustomers)
		view.ReturningChg = customerservice.CustomerChangeOf(growth.ReturningCustomers, prev.ReturningCustomers)
	}
	if trend != nil {
		view.TrendGrain, view.TrendPoints = trend.Grain, trend.Points
	}
	return view, nil
}

// CustomerRfmPanelFragment 渲染客户概览「RFM 分层」按需片段（非默认页签首次激活时请求）。
// 明确区分无数据与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *CustomerHandle) CustomerRfmPanelFragment(c *web.Ctx) (any, error) {
	query, err := binding.Query[customerdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	view := &customerdto.CustomerRfmAnalysis{
		Range:           rng,
		SelectedProject: selected,
	}
	if h.orders == nil || selected == "" {
		return view, nil
	}
	res, rerr := h.orders.CustomerRfmByRange(c.Context(), &ordercontract.CustomerRfmReq{
		ProjectID: selected, From: rng.From, To: rng.To, Limit: 1,
	})
	if rerr != nil {
		return nil, rerr
	}
	view.Report = res
	return view, nil
}

// customerOverviewScope 取区间与经授权校验的选中工程。
func (h *CustomerHandle) customerOverviewScope(c *web.Ctx, query *customerdto.CustomerRangePageQuery) (
	customerdto.CustomerOverviewRangeResp, string, error) {
	rng := customerservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	selected, err := h.search.AuthorizedProject(c.Context(), query.Project)
	return rng, selected, err
}

// customerOverviewFacts 取当期的客户增长、上期对比与趋势事实（RFM 已迁入按需页签）。
func (h *CustomerHandle) customerOverviewFacts(c *web.Ctx, selected string,
	rng customerdto.CustomerOverviewRangeResp) (
	growth, prev *ordercontract.CustomerGrowthResp, trend *ordercontract.CustomerGrowthTrendResp, err error) {
	ctx := c.Context()
	if h.orders == nil {
		return nil, nil, nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	if selected == "" {
		return nil, nil, nil, nil
	}
	res, err := h.orders.CustomerGrowthByRange(ctx, &ordercontract.CustomerGrowthReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	growth = res
	// 环比：等长且紧邻的上一周期。
	if pFrom, pTo, ok := customerservice.CustomerPreviousRange(rng); ok {
		if p, perr := h.orders.CustomerGrowthByRange(ctx, &ordercontract.CustomerGrowthReq{
			ProjectID: selected, From: pFrom, To: pTo,
		}); perr != nil {
			return nil, nil, nil, perr
		} else {
			prev = p
		}
	}
	if t, terr := h.orders.CustomerGrowthTrendByRange(ctx, &ordercontract.CustomerGrowthTrendReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	}); terr != nil {
		return nil, nil, nil, terr
	} else {
		trend = t
	}
	return growth, prev, trend, nil
}
