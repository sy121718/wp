package userhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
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
	rng := customerOverviewRangeOf(query.Range, query.From, query.To, time.Now())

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

	view := customerOverviewPageData(customerLabelText(c, customerCohortTitleLabel), rng, nil, errMsg)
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

const customerOverviewPath = "/admin/customers/overview"

const customerOverviewDefaultPreset = "month"

var customerOverviewPresets = []string{"today", "yesterday", "week", "month", "lastMonth", "days7", "days30", "year"}

const customerOverviewRangeMaxDays = 366

var customerOverviewTitleLabel = userLabel{userenums.KeyCustomerOverviewTitle, "客户概览"}

func customerOverviewRangeOf(key, fromQ, toQ string, now time.Time) userdto.CustomerOverviewRangeResp {
	if r, ok := customerOverviewExplicitRange(fromQ, toQ, now); ok {
		return r
	}

	today := customerOverviewDayStart(now)
	switch key {
	case "today":
		key = "today"
	case "yesterday":
		key = "yesterday"
		today = today.AddDate(0, 0, -1)
	case "week":
		today = today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	case "year":
		today = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "lastMonth":
		today = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	case "days7":
		today = today.AddDate(0, 0, -6)
	case "days30":
		today = today.AddDate(0, 0, -29)
	case "month":
		today = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	default:
		key = customerOverviewDefaultPreset
		today = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	}

	end := customerOverviewDayStart(now)
	return userdto.CustomerOverviewRangeResp{
		Key:  key,
		From: today.Format(utils.LayoutDay),
		To:   end.Format(utils.LayoutDay),
	}
}

func customerOverviewExplicitRange(fromQ, toQ string, now time.Time) (userdto.CustomerOverviewRangeResp, bool) {
	if fromQ == "" && toQ == "" {
		return userdto.CustomerOverviewRangeResp{}, false
	}
	today := customerOverviewDayStart(now)

	from, fromOK := customerOverviewParseDay(fromQ)
	to, toOK := customerOverviewParseDay(toQ)
	if !fromOK && !toOK {

		return userdto.CustomerOverviewRangeResp{}, false
	}
	if !fromOK {
		from = today
	}
	if !toOK {
		to = today
	}
	if from.After(to) {
		from, to = to, from
	}
	if to.After(today) {
		to = today
	}
	if from.After(to) {

		from = to
	}
	if maxFrom := to.AddDate(0, 0, -(customerOverviewRangeMaxDays - 1)); from.Before(maxFrom) {
		from = maxFrom
	}
	return userdto.CustomerOverviewRangeResp{
		Key:  "custom",
		From: from.Format(utils.LayoutDay),
		To:   to.Format(utils.LayoutDay),
	}, true
}

func customerOverviewParseDay(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	d, err := time.Parse(utils.LayoutDay, s)
	if err != nil {
		return time.Time{}, false
	}
	return d.UTC(), true
}

func customerOverviewDayStart(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func customerRangeQuery(rng userdto.CustomerOverviewRangeResp) string {
	return "from=" + rng.From + "&to=" + rng.To
}

func customerOverviewPageData(title string, rng userdto.CustomerOverviewRangeResp, growth *orderdto.CustomerGrowthResp, errMsg facing.Msg) *userdto.CustomerCohortPageResp {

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
	if growth == nil {
		return view
	}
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
	return view
}

func (h *CustomerHandle) CustomerOverviewPage(c *web.Ctx) {
	ctx := c.Request().Context()
	query, err := binding.ParseQuery[userdto.CustomerRangePageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	rng := customerOverviewRangeOf(query.Range, query.From, query.To, time.Now())

	var projects []projectcontract.ProjectResp
	if h.projects != nil {
		if list, perr := h.projects.List(ctx); perr == nil {
			projects = list
		}
	}
	selected := projectcontract.PickSelected(query.Project, projects)

	var growth *orderdto.CustomerGrowthResp
	var errMsg facing.Msg
	switch {
	case h.growth == nil:
		errMsg = customerUnavailableLabel.msg()
	case selected == "":

		errMsg = facing.Msg{}
	default:
		res, err := h.growth.CustomerGrowthByRange(ctx, &orderdto.CustomerGrowthReq{
			ProjectID: selected,
			From:      rng.From,
			To:        rng.To,
		})
		if err != nil {
			errMsg = customerErrMsg(c, err)
		} else {
			growth = res
		}
	}

	pageview.RenderPage(c, CustomerOverviewPageTemplate, customerOverviewPageData(customerLabelText(c, customerOverviewTitleLabel), rng, growth, errMsg))
}
