package userhttp

import (
	"time"

	ordercontract "go_wp/internal/module/order/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

func (h *CustomerHandle) CustomerCohortPage(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	query, err := binding.Query[userdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	if h.cohort == nil {
		return nil, userenums.Err(userenums.KeyCustomerCohortUnavailable)
	}
	var res *ordercontract.CustomerCohortResp
	if selected != "" {
		res, err = h.cohort.CustomerCohortByRange(ctx, &ordercontract.CustomerCohortReq{ProjectID: selected, From: rng.From, To: rng.To})
		if err != nil {
			return nil, err
		}
	}
	view := &userdto.CustomerCohort{Range: rng, CohortReady: res != nil}
	if res != nil {
		view.Cohorts, view.Customers = res.Cohorts, res.Customers
		view.Rows = res.Rows
		view.MonthIndices = res.MonthIndices
	}
	return view, nil
}

func (h *CustomerHandle) CustomerOverviewPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerRangePageQuery](c)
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
	view := &userdto.CustomerGrowth{Range: rng, SelectedProject: selected, Growth: growth}
	if growth != nil && prev != nil {
		view.OrderingChg = userservice.CustomerChangeOf(growth.OrderingCustomers, prev.OrderingCustomers)
		view.NewChg = userservice.CustomerChangeOf(growth.NewCustomers, prev.NewCustomers)
		view.ReturningChg = userservice.CustomerChangeOf(growth.ReturningCustomers, prev.ReturningCustomers)
	}
	if trend != nil {
		view.TrendGrain, view.TrendPoints = trend.Grain, trend.Points
	}
	return view, nil
}

// CustomerRfmPanelFragment 渲染客户概览「RFM 分层」按需片段（非默认页签首次激活时请求）。
// 明确区分无数据与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *CustomerHandle) CustomerRfmPanelFragment(c *web.Ctx) (any, error) {
	query, err := binding.Query[userdto.CustomerRangePageQuery](c)
	if err != nil {
		return nil, err
	}
	rng, selected, err := h.customerOverviewScope(c, query)
	if err != nil {
		return nil, err
	}
	view := &userdto.CustomerRfmAnalysis{
		Range:           rng,
		SelectedProject: selected,
	}
	if h.rfm == nil || selected == "" {
		return view, nil
	}
	res, rerr := h.rfm.CustomerRfmByRange(c.Request().Context(), &ordercontract.CustomerRfmReq{
		ProjectID: selected, From: rng.From, To: rng.To, Limit: 1,
	})
	if rerr != nil {
		return nil, rerr
	}
	view.Report = res
	return view, nil
}

// customerOverviewScope 取区间与经授权校验的选中工程。
func (h *CustomerHandle) customerOverviewScope(c *web.Ctx, query *userdto.CustomerRangePageQuery) (
	userdto.CustomerOverviewRangeResp, string, error) {
	rng := userservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	selected, err := h.search.AuthorizedProject(c.Request().Context(), query.Project)
	return rng, selected, err
}

// customerOverviewFacts 取当期的客户增长、上期对比与趋势事实（RFM 已迁入按需页签）。
func (h *CustomerHandle) customerOverviewFacts(c *web.Ctx, selected string,
	rng userdto.CustomerOverviewRangeResp) (
	growth, prev *ordercontract.CustomerGrowthResp, trend *ordercontract.CustomerGrowthTrendResp, err error) {
	ctx := c.Request().Context()
	if h.growth == nil {
		return nil, nil, nil, userenums.Err(userenums.KeyCustomerCapabilityMissing)
	}
	if selected == "" {
		return nil, nil, nil, nil
	}
	res, err := h.growth.CustomerGrowthByRange(ctx, &ordercontract.CustomerGrowthReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	growth = res
	// 环比：等长且紧邻的上一周期。
	if pFrom, pTo, ok := userservice.CustomerPreviousRange(rng); ok {
		if p, perr := h.growth.CustomerGrowthByRange(ctx, &ordercontract.CustomerGrowthReq{
			ProjectID: selected, From: pFrom, To: pTo,
		}); perr == nil {
			prev = p
		}
	}
	if t, terr := h.growth.CustomerGrowthTrendByRange(ctx, &ordercontract.CustomerGrowthTrendReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	}); terr == nil {
		trend = t
	}
	return growth, prev, trend, nil
}
