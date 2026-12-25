package orderservice

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

func (s *Service) CustomerOrderSummaryOf(ctx context.Context, req *orderdto.CustomerOrderSummaryReq) (res *orderdto.CustomerOrderSummaryResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}

	row, err := s.orders.SummaryByUser(ctx, req.ProjectID, req.UserID)
	if err != nil {
		return nil, err
	}
	res = &orderdto.CustomerOrderSummaryResp{
		UserID:           req.UserID,
		ProjectID:        req.ProjectID,
		OrderCount:       row.OrderCount,
		PaidOrderCount:   row.PaidOrderCount,
		TotalAmount:      row.TotalAmount,
		TotalAmountLabel: centsToYuanLabel(row.TotalAmount),
	}

	if row.LastOrderID != nil && row.LastOrderTime != nil {
		res.HasOrders = true
		res.LastOrderID = *row.LastOrderID
		res.LastOrderTime = utils.NewJSONTimePtr(row.LastOrderTime)
		res.LastOrderTimeText = row.LastOrderTime.Local().Format("2006-01-02 15:04")
		if row.LastOrderNo != nil {
			res.LastOrderNo = *row.LastOrderNo
		}
		if row.LastOrderStatus != nil {
			res.LastOrderStatus = *row.LastOrderStatus
		}
	}
	return res, nil
}

func (s *Service) CustomerGrowthByRange(ctx context.Context, req *orderdto.CustomerGrowthReq) (res *orderdto.CustomerGrowthResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	row, err := s.orders.CustomerGrowthByRange(ctx, req.ProjectID, from, to, req.Statuses)
	if err != nil {
		return nil, err
	}
	rate := repurchaseRatePct(row.NewRepurchasers, row.ReturningCustomers, row.OrderingCustomers)
	return &orderdto.CustomerGrowthResp{
		ProjectID: req.ProjectID,
		From:      from.Format(utils.LayoutDay),

		To:                  to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		OrderingCustomers:   row.OrderingCustomers,
		NewCustomers:        row.NewCustomers,
		ReturningCustomers:  row.ReturningCustomers,
		Repurchasers:        row.Repurchasers,
		NewRepurchasers:     row.NewRepurchasers,
		RepurchaseRatePct:   rate,
		RepurchaseRateLabel: fmt.Sprintf("%.1f%%", rate),
	}, nil
}

func repurchaseRatePct(newRepurchasers, returning, ordering int64) float64 {
	if ordering <= 0 {
		return 0
	}
	return math.Round(float64(newRepurchasers+returning)*1000/float64(ordering)) / 10
}

const (
	customerSegmentDefaultLimit = 50
	customerSegmentMaxLimit     = 500
)

var customerSegmentMinOrdersAllowed = map[int]bool{2: true, 3: true, 5: true, 10: true}

var knownCustomerSegments = map[string]ordermodel.CustomerSegment{
	"new":          ordermodel.CustomerSegmentNew,
	"returning":    ordermodel.CustomerSegmentReturning,
	"repurchasing": ordermodel.CustomerSegmentRepurchasing,
}

func (s *Service) CustomerSegmentIDsByRange(ctx context.Context, req *orderdto.CustomerSegmentIDsReq) (res *orderdto.CustomerSegmentIDsResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}

	name := strings.TrimSpace(req.Segment)
	minOrders := req.MinOrders
	if minOrders != 0 && !customerSegmentMinOrdersAllowed[minOrders] {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if name == "" && minOrders > 0 {
		name = string(ordermodel.CustomerSegmentRepurchasing)
	}
	segment, ok := knownCustomerSegments[name]
	if !ok {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	limit, offset := pagination.NormalizeLimitOffset(req.Limit, req.Offset, customerSegmentDefaultLimit, customerSegmentMaxLimit)

	ids, total, err := s.orders.CustomerSegmentIDsByRange(ctx, req.ProjectID, from, to, segment, minOrders, limit, offset)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return &orderdto.CustomerSegmentIDsResp{
		ProjectID: req.ProjectID,
		From:      from.Format(utils.LayoutDay),

		To:        to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		Segment:   string(segment),
		MinOrders: minOrders,
		UserIDs:   ids,
		Total:     total,
	}, nil
}

const (
	customerRfmDefaultLimit = 20
	customerRfmMaxLimit     = 200
)

var knownRfmSegments = map[string]bool{
	ordermodel.RfmSegmentVip:       true,
	ordermodel.RfmSegmentPotential: true,
	ordermodel.RfmSegmentLowValue:  true,
}

func (s *Service) CustomerRfmByRange(ctx context.Context, req *orderdto.CustomerRfmReq) (res *orderdto.CustomerRfmResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	segment := strings.TrimSpace(req.Segment)

	if segment != "" {
		if _, ok := knownRfmSegments[segment]; !ok {
			return nil, orderenums.Err(orderenums.ErrInvalidParam)
		}
	}
	limit, offset := pagination.NormalizeLimitOffset(req.Limit, req.Offset, customerRfmDefaultLimit, customerRfmMaxLimit)
	if req.Page > 0 {
		offset = pagination.PageOffset(req.Page, limit)
	}

	summary, err := s.orders.CustomerRfmSummary(ctx, req.ProjectID, from, to)
	if err != nil {
		return nil, err
	}
	rows, total, err := s.orders.CustomerRfmList(ctx, req.ProjectID, from, to, segment, limit, offset)
	if err != nil {
		return nil, err
	}
	page := req.Page
	if page > 0 {
		if clamped := pagination.ClampPage(page, limit, total); clamped != page {
			page = clamped
			if total > 0 {
				if rows, total, err = s.orders.CustomerRfmList(ctx, req.ProjectID, from, to, segment, limit, pagination.PageOffset(page, limit)); err != nil {
					return nil, err
				}
			}
		}
	}

	end := to.AddDate(0, 0, -1)
	res = &orderdto.CustomerRfmResp{
		Pagination:        pagination.NewPage(total, page, limit),
		ProjectID:         req.ProjectID,
		From:              from.Format(utils.LayoutDay),
		To:                end.Format(utils.LayoutDay),
		Customers:         summary.Customers,
		Vip:               summary.Vip,
		VipSharePct:       utils.ClampPct(float64(summary.Vip), float64(summary.Customers)),
		Potential:         summary.Potential,
		PotentialSharePct: utils.ClampPct(float64(summary.Potential), float64(summary.Customers)),
		LowValue:          summary.LowValue,
		LowValueSharePct:  utils.ClampPct(float64(summary.LowValue), float64(summary.Customers)),
		Total:             total,
		Items:             make([]orderdto.CustomerRfmItem, 0, len(rows)),
	}
	if req.Page > 0 {
		res.Page, res.Limit = page, limit
	}
	if rec, freq, mon, berr := s.orders.CustomerRfmScoreBuckets(ctx, req.ProjectID, from, to); berr == nil {
		toBuckets := func(list []ordermodel.OrderCustomerRfmScoreRow, withMoney bool) []*orderdto.CustomerRfmBucket {
			out := make([]*orderdto.CustomerRfmBucket, 0, len(list))
			for _, b := range list {
				item := &orderdto.CustomerRfmBucket{Score: b.Score, Customers: b.Customers}
				if withMoney {
					item.MinMonetary = b.MinMonetary
				}
				out = append(out, item)
			}
			return out
		}
		res.Dimensions = []*orderdto.CustomerRfmDimension{
			{Key: "recency", Buckets: toBuckets(rec, false)},
			{Key: "frequency", Buckets: toBuckets(freq, false)},
			{Key: "monetary", Buckets: toBuckets(mon, true)},
		}
		res.ScoreRows = CustomerRfmScoreRows(res)
	}
	for _, r := range rows {
		res.Items = append(res.Items, orderdto.CustomerRfmItem{
			UserID:        r.UserID,
			LastOrderAt:   r.LastAt.Format(utils.LayoutDay),
			RecencyDays:   recencyDaysOf(r.LastAt, end),
			Frequency:     r.Freq,
			MonetaryCents: r.Monetary,
			RScore:        r.RScore,
			FScore:        r.FScore,
			MScore:        r.MScore,
			TotalScore:    r.TotalScore,
			ScorePct:      utils.ClampPct(float64(r.TotalScore), 15),
			Segment:       r.Segment,
		})
	}
	if s.customerLabels != nil && len(res.Items) > 0 {
		ids := make([]uint64, 0, len(res.Items))
		for _, it := range res.Items {
			if it.UserID > 0 {
				ids = append(ids, uint64(it.UserID))
			}
		}
		if len(ids) > 0 {
			people, perr := s.customerLabels(ctx, ids)
			if perr != nil {
				return nil, perr
			}
			for i := range res.Items {
				if info, ok := people[uint64(res.Items[i].UserID)]; ok && res.Items[i].UserID > 0 {
					res.Items[i].Name = info[0]
					res.Items[i].Email = info[1]
				}
			}
		}
	}
	return res, nil
}

// CustomerRfmScoreRows 把 R / F / M 三个维度的分值分布并成一行（5 → 1）。
func CustomerRfmScoreRows(res *orderdto.CustomerRfmResp) []*orderdto.CustomerRfmScoreRow {
	if res == nil || len(res.Dimensions) == 0 {
		return nil
	}
	byScore := map[int]*orderdto.CustomerRfmScoreRow{}
	get := func(score int) *orderdto.CustomerRfmScoreRow {
		if row, ok := byScore[score]; ok {
			return row
		}
		row := &orderdto.CustomerRfmScoreRow{Score: score}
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
				row.MonetaryMin = b.MinMonetary
			}
		}
	}
	out := make([]*orderdto.CustomerRfmScoreRow, 0, len(byScore))
	for score := 5; score >= 1; score-- {
		if row, ok := byScore[score]; ok {
			out = append(out, row)
		}
	}
	return out
}

func recencyDaysOf(lastAt, end time.Time) int {
	days := int(end.Sub(lastAt).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

func (s *Service) CustomerRfmSegmentIDsByRange(ctx context.Context, req *orderdto.CustomerRfmSegmentIDsReq) (res *orderdto.CustomerRfmSegmentIDsResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	segment := strings.TrimSpace(req.Segment)

	if _, ok := knownRfmSegments[segment]; !ok {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	limit, offset := pagination.NormalizeLimitOffset(req.Limit, req.Offset, customerRfmDefaultLimit, customerRfmMaxLimit)

	ids, total, err := s.orders.CustomerRfmSegmentIDs(ctx, req.ProjectID, from, to, segment, limit, offset)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return &orderdto.CustomerRfmSegmentIDsResp{
		ProjectID: req.ProjectID,
		From:      from.Format(utils.LayoutDay),

		To:      to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		Segment: segment,
		UserIDs: ids,
		Total:   total,
	}, nil
}

const (
	customerCohortDefaultMonths = 6
	customerCohortMaxMonths     = 12
)

func (s *Service) CustomerCohortByRange(ctx context.Context, req *orderdto.CustomerCohortReq) (res *orderdto.CustomerCohortResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	months := req.Months
	if months <= 0 {
		months = customerCohortDefaultMonths
	}
	if months > customerCohortMaxMonths {
		months = customerCohortMaxMonths
	}

	rows, err := s.orders.CohortRetention(ctx, req.ProjectID, from, to)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	out := &orderdto.CustomerCohortResp{
		ProjectID: req.ProjectID,
		From:      from.Format(utils.LayoutDay),
		To:        to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		Rows:      make([]orderdto.CustomerCohortRow, 0, 8),
	}

	var cur *orderdto.CustomerCohortRow
	for _, r := range rows {
		cm := monthStartUTC(r.CohortMonth)
		if cur == nil || cur.CohortMonth != cm.Format(layoutMonth) {
			out.Rows = append(out.Rows, orderdto.CustomerCohortRow{
				CohortMonth: cm.Format(layoutMonth),
				CohortSize:  r.CohortSize,
				Cells:       make([]orderdto.CustomerCohortCell, 0, months),
			})
			cur = &out.Rows[len(out.Rows)-1]
			out.Cohorts++
			out.Customers += r.CohortSize
		}
		actMonth := monthStartUTC(r.ActivityMonth)
		idx := monthsBetween(cm, actMonth)

		if idx < 0 || idx >= months {
			continue
		}
		pct := retentionPct(r.ActiveCustomers, r.CohortSize)
		cur.Cells = append(cur.Cells, orderdto.CustomerCohortCell{
			MonthIndex:       idx,
			Month:            actMonth.Format(layoutMonth),
			ActiveCustomers:  r.ActiveCustomers,
			RetentionRatePct: pct,
		})
	}

	if len(out.Rows) > 0 {
		first, perr := time.Parse(layoutMonth, out.Rows[0].CohortMonth)
		if perr == nil {
			out.Months = monthsBetween(monthStartUTC(first), thisMonth) + 1
		}
	}
	if out.Months < 1 {
		out.Months = 1
	}
	if out.Months > months {
		out.Months = months
	}

	for i := range out.Rows {
		row := &out.Rows[i]
		byIdx := make(map[int]orderdto.CustomerCohortCell, len(row.Cells))
		for _, c := range row.Cells {
			byIdx[c.MonthIndex] = c
		}
		full := make([]orderdto.CustomerCohortCell, 0, out.Months)
		for k := 0; k < out.Months; k++ {
			if c, ok := byIdx[k]; ok {
				c.Reached = true
				full = append(full, c)
				continue
			}

			start, perr := time.Parse(layoutMonth, row.CohortMonth)
			monthStr := ""
			reached := false
			if perr == nil {
				cm := monthStartUTC(start).AddDate(0, k, 0)
				monthStr = cm.Format(layoutMonth)
				reached = !cm.After(thisMonth)
			}
			full = append(full, orderdto.CustomerCohortCell{
				MonthIndex:      k,
				Month:           monthStr,
				Reached:         reached,
				ActiveCustomers: 0,
			})
		}
		row.Cells = full
	}
	return out, nil
}

func monthStartUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

const layoutMonth = "2006-01"

func monthsBetween(from, to time.Time) int {
	return (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
}

func retentionPct(active, size int64) float64 {
	if size <= 0 {
		return 0
	}
	return math.Round(float64(active)/float64(size)*1000) / 10
}

// CustomerGrowthTrendByRange 按时间桶给出客户增长（下单客户 / 新客 / 回头客），
// 并补齐上一周期同位置的值（等长紧邻区间、同一粒度）。
func (s *Service) CustomerGrowthTrendByRange(ctx context.Context, req *orderdto.CustomerGrowthTrendReq) (*orderdto.CustomerGrowthTrendResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	from, to, err := normalizeRangeWindow(req.From, req.To, time.Now())
	if err != nil {
		return nil, err
	}
	grain := strings.TrimSpace(req.Grain)
	if grain != "day" && grain != "week" && grain != "month" {
		grain = overviewTrendGrain(from, to)
	}
	out := &orderdto.CustomerGrowthTrendResp{
		ProjectID: req.ProjectID,
		From:      from.Format(utils.LayoutDay),
		To:        to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		Grain:     grain,
	}
	points, err := s.customerGrowthPoints(ctx, req.ProjectID, grain, from, to)
	if err != nil {
		return nil, err
	}
	prevFrom, prevTo := from.Add(-to.Sub(from)), from
	prev, err := s.customerGrowthPoints(ctx, req.ProjectID, grain, prevFrom, prevTo)
	if err != nil {
		return nil, err
	}
	offset := len(points) - len(prev)
	for i, p := range points {
		j := i - offset
		if j >= 0 && j < len(prev) && prev[j] != nil {
			p.PrevOrderingCustomers = prev[j].OrderingCustomers
			p.PrevNewCustomers = prev[j].NewCustomers
			p.PrevReturningCustomers = prev[j].ReturningCustomers
		}
	}
	out.Points = points
	return out, nil
}

// customerGrowthPoints 组装客户增长趋势点：按粒度补零，点按时间升序。
func (s *Service) customerGrowthPoints(ctx context.Context, projectID, grain string,
	from, to time.Time) ([]*orderdto.CustomerGrowthTrendPoint, error) {
	rows, err := s.orders.CustomerGrowthTrendByRange(ctx, projectID, grain, from, to, nil)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]*ordermodel.CustomerGrowthTrendRow, len(rows))
	for _, r := range rows {
		if r != nil {
			byKey[r.Bucket.UTC().Format("2006-01-02")] = r
		}
	}
	out := make([]*orderdto.CustomerGrowthTrendPoint, 0, 32)
	for b := trendBucketStart(from, grain); b.Before(to); b = trendNextBucket(b, grain) {
		pt := &orderdto.CustomerGrowthTrendPoint{Label: trendBucketLabel(b, grain)}
		if r, ok := byKey[b.Format("2006-01-02")]; ok {
			pt.OrderingCustomers, pt.NewCustomers, pt.ReturningCustomers = r.OrderingCustomers, r.NewCustomers, r.ReturningCustomers
		}
		out = append(out, pt)
	}
	return out, nil
}
