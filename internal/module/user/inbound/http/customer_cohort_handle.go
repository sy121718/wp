package userhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"strconv"
	"time"
)

const customerCohortPath = "/admin/customers/cohort"

var customerCohortTitleLabel = userLabel{userenums.KeyCustomerCohortTitle, "群组留存"}

var customerCohortUnavailableLabel = userLabel{
	userenums.KeyCustomerCohortUnavailable,
	"群组留存暂时不可用（数据没接上）。",
}

func (h *CustomerHandle) CustomerCohortPage(c *web.Ctx) {
	ctx := c.Request().Context()
	query, err := binding.ParseQuery[userdto.CustomerRangePageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	rng := userservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())

	var projects []projectcontract.ProjectResp
	if h.projects != nil {
		if list, perr := h.projects.List(ctx); perr == nil {
			projects = list
		}
	}
	selected := projectcontract.PickSelected(query.Project, projects)

	var res *orderdto.CustomerCohortResp
	var errMsg facing.Msg
	switch {
	case h.cohort == nil:
		errMsg = customerCohortUnavailableLabel.msg()
	case selected == "":

		errMsg = facing.Msg{}
	default:
		got, err := h.cohort.CustomerCohortByRange(ctx, &orderdto.CustomerCohortReq{
			ProjectID: selected,
			From:      rng.From,
			To:        rng.To,
		})
		if err != nil {
			errMsg = customerErrMsg(c, err)
		} else {
			res = got
		}
	}

	view := customerOverviewPageData(customerLabelText(c, customerCohortTitleLabel), rng, nil, nil, nil, nil, errMsg)
	view.Path = customerCohortPath
	view.CohortReady = res != nil

	cols := []userdto.CohortColumnResp{}
	rows := res
	if rows != nil {
		for k := 0; k < rows.Months; k++ {
			cols = append(cols, userdto.CohortColumnResp{Index: k, Text: strconv.Itoa(k)})
		}
	}
	view.Columns = cols
	view.Colspan = len(cols) + 2
	if res != nil {
		view.Cohorts = res.Cohorts
		view.Customers = res.Customers
		view.Months = res.Months
		view.Rows = utils.AnySlice(res.Rows)
	} else {
		view.Rows = []any{}
	}
	pageview.RenderPage(c, CustomerCohortPageTemplate, view)
}

const (
	customerOverviewPath        = "/admin/customers/overview"
	CustomerRfmFragmentTemplate = "admin/user/components/customer_rfm_panel.html"
)

var customerOverviewTitleLabel = userLabel{userenums.KeyCustomerOverviewTitle, "客户概览"}

// customerChangeOf 比较本期与上一周期：上一周期基数为 0 时不给环比。
func customerChangeOf(cur, prev int64) userdto.CustomerChange {
	if prev == 0 {
		return userdto.CustomerChange{}
	}
	return userdto.CustomerChange{HasPrev: true, Pct: float64(cur-prev) * 100 / float64(prev)}
}

func customerOverviewPageData(title string, rng userdto.CustomerOverviewRangeResp, growth *orderdto.CustomerGrowthResp,
	prev *orderdto.CustomerGrowthResp, trend *orderdto.CustomerGrowthTrendResp, rfm *orderdto.CustomerRfmResp,
	errMsg facing.Msg) *userdto.CustomerCohortPageResp {

	view := &userdto.CustomerCohortPageResp{
		Title:       title,
		Path:        customerOverviewPath,
		Range:       rng,
		ErrKey:      errMsg.Key,
		ErrFallback: errMsg.Fallback,
		HasErr:      !errMsg.Empty(),
		GrowthReady: growth != nil,

		Rows: []any{},
	}
	customerOverviewFillRfm(view, rfm)
	if growth != nil {
		customerOverviewFillGrowth(view, growth, prev, trend)
	}
	return view
}

// customerOverviewFillRfm 填 RFM 三段占比条与分值折线序列。
func customerOverviewFillRfm(view *userdto.CustomerCohortPageResp, rfm *orderdto.CustomerRfmResp) {
	if rfm == nil {
		return
	}
	view.RfmReady = true
	view.RfmCustomers = rfm.Customers
	view.RfmRows = []*userdto.CustomerRfmSegRow{
		{Key: "vip", Label: "custRfmSegVip", Count: rfm.Vip},
		{Key: "potential", Label: "custRfmPossible", Count: rfm.Potential},
		{Key: "low_value", Label: "custRfmLowValue", Count: rfm.LowValue},
	}
	for _, row := range view.RfmRows {
		row.SharePct = utils.ClampPct(float64(row.Count), float64(rfm.Customers))
	}
	if w, x := utils.StackedSegmentLayout([]float64{float64(rfm.Vip), float64(rfm.Potential), float64(rfm.LowValue)}); len(w) == 3 {
		view.RfmVipW, view.RfmPotW, view.RfmLowW = w[0], w[1], w[2]
		view.RfmPotX, view.RfmLowX = x[1], x[2]
	}
	view.RfmScoreSeries = customerRfmScoreSeries(rfm)
}

// customerOverviewFillGrowth 填客户增长四卡、环比与趋势点。
func customerOverviewFillGrowth(view *userdto.CustomerCohortPageResp, growth *orderdto.CustomerGrowthResp,
	prev *orderdto.CustomerGrowthResp, trend *orderdto.CustomerGrowthTrendResp) {
	view.OrderingCustomers = growth.OrderingCustomers
	view.NewCustomers = growth.NewCustomers
	view.ReturningCustomers = growth.ReturningCustomers
	view.Repurchasers = growth.Repurchasers
	view.NewRepurchasers = growth.NewRepurchasers
	view.RepurchaseRateLabel = growth.RepurchaseRateLabel
	sw, sx := utils.StackedSegmentLayout([]float64{float64(growth.NewCustomers), float64(growth.ReturningCustomers)})
	view.NewPct, view.ReturningPct = sw[0], sw[1]
	view.ReturningX = sx[1]
	view.RepurchasePct = utils.ClampPct(float64(growth.Repurchasers), float64(growth.OrderingCustomers))
	view.NewRepurchasePct = utils.ClampPct(float64(growth.NewRepurchasers), float64(growth.Repurchasers))
	view.NewSharePct = utils.ClampPct(float64(growth.NewCustomers), float64(growth.OrderingCustomers))
	view.ReturningSharePct = utils.ClampPct(float64(growth.ReturningCustomers), float64(growth.OrderingCustomers))
	if prev != nil {
		view.OrderingChg = customerChangeOf(growth.OrderingCustomers, prev.OrderingCustomers)
		view.NewChg = customerChangeOf(growth.NewCustomers, prev.NewCustomers)
		view.ReturningChg = customerChangeOf(growth.ReturningCustomers, prev.ReturningCustomers)
	}
	if trend == nil {
		return
	}
	view.TrendGrain = trend.Grain
	for _, p := range trend.Points {
		if p == nil {
			continue
		}
		view.TrendPoints = append(view.TrendPoints, &userdto.CustomerTrendPoint{
			Label:                  p.Label,
			OrderingCustomers:      p.OrderingCustomers,
			NewCustomers:           p.NewCustomers,
			ReturningCustomers:     p.ReturningCustomers,
			PrevOrderingCustomers:  p.PrevOrderingCustomers,
			PrevNewCustomers:       p.PrevNewCustomers,
			PrevReturningCustomers: p.PrevReturningCustomers,
		})
	}
}

func (h *CustomerHandle) CustomerOverviewPage(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomerRangePageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	pageview.RenderPage(c, CustomerOverviewPageTemplate, h.customerOverviewView(c, query))
}

func (h *CustomerHandle) customerOverviewView(c *web.Ctx, query *userdto.CustomerRangePageQuery) *userdto.CustomerCohortPageResp {
	rng, selected, scopeErr := h.customerOverviewScope(c, query)
	var growth, prev *orderdto.CustomerGrowthResp
	var trend *orderdto.CustomerGrowthTrendResp
	var errMsg facing.Msg
	if !scopeErr.Empty() {
		errMsg = scopeErr
	} else {
		// RFM 分层已迁入 co-rfm 非默认页签按需加载（CustomerRfmPanelFragment），
		// 主概览页不再同步调用 CustomerRfmByRange。
		growth, prev, trend, errMsg = h.customerOverviewFacts(c, selected, rng)
	}
	view := customerOverviewPageData(customerLabelText(c, customerOverviewTitleLabel), rng, growth, prev, trend, nil, errMsg)
	view.SelectedProject = selected
	return view
}

// CustomerRfmPanelFragment 渲染客户概览「RFM 分层」按需片段（非默认页签首次激活时请求）。
// 明确区分无数据与查询失败：失败返回真实状态码供组件内联错误与重试。
func (h *CustomerHandle) CustomerRfmPanelFragment(c *web.Ctx) {
	query, err := binding.ParseQuery[userdto.CustomerRangePageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	view, ferr := h.customerRfmPanelData(c, query)
	if ferr != nil {
		pageview.FailScene(c, userErrScene, ferr)
		return
	}
	pageview.RenderFragment(c, CustomerRfmFragmentTemplate, view)
}

func (h *CustomerHandle) customerRfmPanelData(c *web.Ctx, query *userdto.CustomerRangePageQuery) (*userdto.CustomerCohortPageResp, error) {
	rng, selected, scopeErr := h.customerOverviewScope(c, query)
	if !scopeErr.Empty() {
		status := http.StatusInternalServerError
		if scopeErr.Key == userenums.KeyCustomerProjectInvalid {
			status = http.StatusForbidden
		}
		return nil, facing.WithStatus(facing.NewMessage(scopeErr.Key, scopeErr.Fallback), status)
	}
	view := &userdto.CustomerCohortPageResp{
		Range:           rng,
		SelectedProject: selected,
		ShowSeeAll:      true,
	}
	if h.rfm == nil || selected == "" {
		return view, nil
	}
	res, rerr := h.rfm.CustomerRfmByRange(c.Request().Context(), &orderdto.CustomerRfmReq{
		ProjectID: selected, From: rng.From, To: rng.To, Limit: 1,
	})
	if rerr != nil {
		return nil, rerr
	}
	customerOverviewFillRfm(view, res)
	return view, nil
}

// customerOverviewScope 取区间与经授权校验的选中工程。
func (h *CustomerHandle) customerOverviewScope(c *web.Ctx, query *userdto.CustomerRangePageQuery) (
	userdto.CustomerOverviewRangeResp, string, facing.Msg) {
	rng := userservice.CustomerOverviewRange(query.Range, query.From, query.To, time.Now())
	selected, errMsg := h.search.AuthorizedProject(c.Request().Context(), query.Project)
	return rng, selected, errMsg
}

// customerOverviewFacts 取当期的客户增长、上期对比与趋势事实（RFM 已迁入按需页签）。
func (h *CustomerHandle) customerOverviewFacts(c *web.Ctx, selected string,
	rng userdto.CustomerOverviewRangeResp) (
	growth, prev *orderdto.CustomerGrowthResp, trend *orderdto.CustomerGrowthTrendResp, errMsg facing.Msg) {
	ctx := c.Request().Context()
	if h.growth == nil {
		return nil, nil, nil, customerUnavailableLabel.msg()
	}
	if selected == "" {
		return nil, nil, nil, facing.Msg{}
	}
	res, err := h.growth.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	})
	if err != nil {
		return nil, nil, nil, customerErrMsg(c, err)
	}
	growth = res
	// 环比：等长且紧邻的上一周期。
	if pFrom, pTo, ok := userservice.CustomerPreviousRange(rng); ok {
		if p, perr := h.growth.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{
			ProjectID: selected, From: pFrom, To: pTo,
		}); perr == nil {
			prev = p
		}
	}
	if t, terr := h.growth.CustomerGrowthTrendByRange(ctx, &orderdto.CustomerGrowthTrendReq{
		ProjectID: selected, From: rng.From, To: rng.To,
	}); terr == nil {
		trend = t
	}
	return growth, prev, trend, facing.Msg{}
}

// customerRfmScoreSeries 把 R / F / M 三维度各分值的客户数排成折线序列（分值 1 → 5 升序）。
func customerRfmScoreSeries(res *orderdto.CustomerRfmResp) []*userdto.RfmScoreRowResp {
	rows := userservice.CustomerRfmScoreRows(res)
	out := make([]*userdto.RfmScoreRowResp, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		out = append(out, rows[i])
	}
	return out
}
