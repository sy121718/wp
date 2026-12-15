package userhttp

import (
	"context"
	membershipdto "go_wp/internal/module/membership/dto"
	orderdto "go_wp/internal/module/order/dto"
	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"strconv"
	"time"
)

func (h *CustomerHandle) rfmSegmentIDs(ctx context.Context, f userdto.CustomerFilter) ([]int64, facing.Msg) {
	if f.RfmSegment == "" {
		return nil, facing.Msg{}
	}

	if h.rfm == nil || h.projects == nil {
		return nil, customerRfmSegmentUnavailableLabel.msg()
	}
	list, perr := h.projects.List(ctx)
	if perr != nil {
		return nil, customerRfmSegmentUnavailableLabel.msg()
	}
	if len(list) == 0 {

		return []int64{}, facing.Msg{}
	}
	from, to := customerSegmentWindow(f, time.Now())
	res, err := h.rfm.CustomerRfmSegmentIDsByRange(ctx, &orderdto.CustomerRfmSegmentIDsReq{
		ProjectID: list[0].ID,
		From:      from,
		To:        to,
		Segment:   f.RfmSegment,

		Limit: customerSegmentFilterLimit,
	})
	if err != nil {
		return nil, customerRfmSegmentUnavailableLabel.msg()
	}
	ids := res.UserIDs
	if ids == nil {
		ids = []int64{}
	}
	return ids, facing.Msg{}
}

func intersectCustomerIDs(a, b []int64) []int64 {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return b
	case b == nil:
		return a
	}
	inA := make(map[int64]bool, len(a))
	for _, id := range a {
		inA[id] = true
	}
	out := make([]int64, 0, len(b))
	for _, id := range b {
		if inA[id] {
			out = append(out, id)
		}
	}
	return out
}

const (
	membershipFilterPageSize = 200

	membershipFilterMaxPages = 5
)

var membershipFilterTruncatedLabel = userLabel{
	userenums.KeyCustomerFilterTierTruncated,
	"该会员等级的人数超过筛选上限，无法作为筛选项使用。请配合其它条件一起筛。",
}

func (h *CustomerHandle) tierCustomerIDs(ctx context.Context, f userdto.CustomerFilter) ([]int64, facing.Msg) {
	tierIDs := mergeCustomerTierIDs(f.TierID, f.TierIDs)
	if len(tierIDs) == 0 {
		return nil, facing.Msg{}
	}
	if h.membershipAdmin == nil || h.projects == nil {
		return nil, membershipFilterUnavailableLabel.msg()
	}
	list, perr := h.projects.List(ctx)
	if perr != nil {
		return nil, membershipFilterUnavailableLabel.msg()
	}
	if len(list) == 0 {

		return []int64{}, facing.Msg{}
	}
	ids := make([]int64, 0, membershipFilterPageSize)
	for page := 1; page <= membershipFilterMaxPages; page++ {
		req := &membershipdto.ListAssignmentsReq{
			ProjectID: list[0].ID,
			TierIDs:   tierIDs,
			Page:      page,
			Size:      membershipFilterPageSize,
		}
		if len(tierIDs) == 1 {
			req.TierID = tierIDs[0]
		}
		rows, err := h.membershipAdmin.ListAssignments(ctx, req)
		if err != nil {
			return nil, membershipFilterUnavailableLabel.msg()
		}
		for _, row := range rows {
			ids = append(ids, int64(row.UserID))
		}
		if len(rows) < membershipFilterPageSize {
			return ids, facing.Msg{}
		}
	}

	return nil, membershipFilterTruncatedLabel.msg()
}

func mergeCustomerTierIDs(single int64, many []int64) []int64 {
	seen := make(map[int64]struct{}, len(many)+1)
	out := make([]int64, 0, len(many)+1)
	appendID := func(id int64) {
		if id <= 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	appendID(single)
	for _, id := range many {
		appendID(id)
	}
	return out
}

var membershipFilterUnavailableLabel = userLabel{
	userenums.KeyCustomerFilterTierUnavailable,
	"按会员等级筛选暂时不可用（会员模块没接上），请先用其它条件。",
}

func (h *CustomerHandle) membershipTierOptions(ctx context.Context) []userdto.MembershipTierOptionResp {
	out := []userdto.MembershipTierOptionResp{}
	if h.membershipTiers == nil || h.projects == nil {
		return out
	}
	list, perr := h.projects.List(ctx)
	if perr != nil || len(list) == 0 {
		return out
	}
	tiers, err := h.membershipTiers.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: list[0].ID})
	if err != nil {
		return out
	}
	for _, t := range tiers {

		out = append(out, userdto.MembershipTierOptionResp{ID: strconv.FormatInt(t.ID, 10), Name: t.Name})
	}
	return out
}

const customerRfmPath = "/admin/customers/rfm"

var customerRfmTitleLabel = userLabel{userenums.KeyCustomerRfmTitle, "RFM 分析"}

func customerRfmPageData(title string, rng userdto.CustomerOverviewRangeResp,
	res *orderdto.CustomerRfmResp, rows []userdto.CustomerRfmRowResp,
	segment string, page, limit int, total int64, errMsg facing.Msg) *userdto.CustomerRfmPageResp {
	view := &userdto.CustomerRfmPageResp{
		Title:       title,
		Path:        customerRfmPath,
		Range:       rng,
		Segment:     segment,
		ErrKey:      errMsg.Key,
		ErrFallback: errMsg.Fallback,
		HasErr:      !errMsg.Empty(),
		Rows:        utils.AnySlice(rows),
		Page:        page,
		Limit:       limit,
		Total:       total,

		RfmReady: res != nil,

		SegmentTabs: []userdto.RfmSegmentTabResp{},
	}
	if res == nil {
		return view
	}
	view.Customers = res.Customers
	view.Vip = res.Vip
	view.Potential = res.Potential
	view.LowValue = res.LowValue
	rw, rx := utils.StackedSegmentLayout([]float64{float64(res.Vip), float64(res.Potential), float64(res.LowValue)})
	view.VipWidth, view.PotentialWidth, view.LowValueWidth = rw[0], rw[1], rw[2]
	view.PotentialX, view.LowValueX = rx[1], rx[2]
	view.SegmentTabs = customerRfmSegmentTabs(res, segment, rng)
	view.ScoreRows = customerRfmScoreRows(res)
	return view
}

// customerRfmScoreRows 把 R / F / M 三个维度的分值分布并成一行（5 → 1）。
func customerRfmScoreRows(res *orderdto.CustomerRfmResp) []*userdto.RfmScoreRowResp {
	if res == nil || len(res.Dimensions) == 0 {
		return nil
	}
	byScore := map[int]*userdto.RfmScoreRowResp{}
	get := func(score int) *userdto.RfmScoreRowResp {
		if row, ok := byScore[score]; ok {
			return row
		}
		row := &userdto.RfmScoreRowResp{Score: score}
		byScore[score] = row
		return row
	}
	for _, dim := range res.Dimensions {
		if dim == nil {
			continue
		}
		for _, b := range dim.Buckets {
			if b == nil || b.Score <= 0 {
				continue
			}
			row := get(b.Score)
			switch dim.Key {
			case "recency":
				row.Recency = b.Customers
			case "frequency":
				row.Frequency = b.Customers
			case "monetary":
				row.Monetary = b.Customers
				row.MonetaryMinLab = b.MinMonetaryLabel
			}
		}
	}
	out := make([]*userdto.RfmScoreRowResp, 0, len(byScore))
	for score := 5; score >= 1; score-- {
		if row, ok := byScore[score]; ok {
			out = append(out, row)
		}
	}
	return out
}

func customerRfmSegmentTabs(res *orderdto.CustomerRfmResp, active string, rng userdto.CustomerOverviewRangeResp) []userdto.RfmSegmentTabResp {
	if res == nil {
		return nil
	}
	mk := func(key, labelKey, label string, count int64) userdto.RfmSegmentTabResp {
		url := customerRfmPath + "?" + customerRangeQuery(rng)
		if key != "" {
			url += "&segment=" + key
		}

		return userdto.RfmSegmentTabResp{
			Key: key, LabelKey: labelKey, Label: label,
			Count: count, Active: key == active, URL: url,
		}
	}
	return []userdto.RfmSegmentTabResp{
		mk("", userenums.KeyCustomerRfmTabAll, "全部", res.Customers),
		mk("vip", userenums.KeyCustomerRfmSegmentVip, "高价值", res.Vip),
		mk("potential", userenums.KeyCustomerRfmSegmentPotential, "潜力", res.Potential),
		mk("low_value", userenums.KeyCustomerRfmSegmentLowValue, "一般", res.LowValue),
	}
}

func customerRfmPageSegment(v string) string {
	switch v {
	case "vip", "potential", "low_value":
		return v
	}
	return ""
}

func (h *CustomerHandle) CustomerRfmPage(c *web.Ctx) {
	ctx := c.Request().Context()
	query, err := binding.ParseQuery[userdto.CustomerRfmPageQuery](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, userErrScene, err)
		return
	}
	rng := customerOverviewRangeOf(query.Range, query.From, query.To, time.Now())
	segment := customerRfmPageSegment(query.Segment)
	page, limit := pagination.ParsePageParams(query.Page, query.Limit)
	if limit > 0 && limit > rfmMaxPageSize {
		limit = rfmMaxPageSize
	}

	var res *orderdto.CustomerRfmResp
	var errMsg facing.Msg
	switch {
	case h.rfm == nil:
		errMsg = customerRfmUnavailableLabel.msg()
	case h.projects == nil:
		errMsg = customerRfmUnavailableLabel.msg()
	default:
		list, perr := h.projects.List(ctx)
		if perr != nil {
			errMsg = customerRfmUnavailableLabel.msg()
			break
		}
		if len(list) == 0 {

			errMsg = facing.Msg{}
			break
		}
		out, rerr := h.rfm.CustomerRfmByRange(ctx, &orderdto.CustomerRfmReq{
			ProjectID: list[0].ID,
			From:      rng.From,
			To:        rng.To,
			Segment:   segment,
			Page:      page,
			Limit:     limit,
		})
		if rerr != nil {
			errMsg = customerRfmUnavailableLabel.msg()
		} else {
			res = out
			if out != nil {
				if out.Page > 0 {
					page = out.Page
				}
				if out.Limit > 0 {
					limit = out.Limit
				}
			}
		}
	}

	rows := h.customerRfmRows(ctx, res)
	var total int64
	if res != nil {
		total = res.Total
	}
	view := customerRfmPageData(customerLabelText(c, customerRfmTitleLabel), rng, res,
		rows, segment, page, limit, total, errMsg)

	rfnBase := customerRfmPath + "?" + customerRangeQuery(rng)
	if segment != "" {
		rfnBase += "&segment=" + segment
	}
	view.Pagination = pagination.Page{Total: total, Page: page, Limit: limit, Base: rfnBase}
	pageview.RenderPage(c, CustomerRfmPageTemplate, view)
}

func (h *CustomerHandle) customerRfmRows(ctx context.Context, res *orderdto.CustomerRfmResp) []userdto.CustomerRfmRowResp {
	if res == nil || len(res.Items) == 0 {
		return nil
	}
	names := map[int64]userdto.CustomerRfmRowResp{}
	if h.svc != nil {
		ids := make([]int64, 0, len(res.Items))
		for _, it := range res.Items {
			ids = append(ids, it.UserID)
		}
		if list, err := h.svc.ListCustomers(ctx, &userdto.CustomerListReq{
			UserIDs: ids, Limit: len(ids),
		}); err == nil && list != nil {
			for _, c := range list.List {
				names[int64(c.ID)] = userdto.CustomerRfmRowResp{Name: c.DisplayName, Email: c.Email}
			}
		}
	}
	rows := make([]userdto.CustomerRfmRowResp, 0, len(res.Items))
	for _, it := range res.Items {
		row := userdto.CustomerRfmRowResp{
			UserID:        it.UserID,
			LastOrderAt:   it.LastOrderAt,
			RecencyDays:   it.RecencyDays,
			Frequency:     it.Frequency,
			MonetaryLabel: it.MonetaryLabel,
			RScore:        it.RScore,
			FScore:        it.FScore,
			MScore:        it.MScore,
			TotalScore:    it.TotalScore,
			ScorePct:      utils.ShareBarWidth(float64(it.TotalScore), 15),
			Segment:       it.Segment,
		}
		if info, ok := names[it.UserID]; ok {
			row.Name = info.Name
			row.Email = info.Email
		}
		rows = append(rows, row)
	}
	return rows
}

const rfmMaxPageSize = 200

var customerRfmUnavailableLabel = userLabel{
	userenums.KeyCustomerRfmUnavailable,
	"RFM 分析暂时不可用（数据没接上），请稍后再试。",
}
