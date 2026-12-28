package orderservice

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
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
		TotalAmountLabel: money.FormatCentsFixed(row.TotalAmount),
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

		To:                 to.AddDate(0, 0, -1).Format(utils.LayoutDay),
		OrderingCustomers:  row.OrderingCustomers,
		NewCustomers:       row.NewCustomers,
		ReturningCustomers: row.ReturningCustomers,
		Repurchasers:       row.Repurchasers,
		NewRepurchasers:    row.NewRepurchasers,
		RepurchaseRatePct:  rate,
		NewSharePct:        utils.ClampPct(float64(row.NewCustomers), float64(row.OrderingCustomers)),
		ReturningSharePct:  utils.ClampPct(float64(row.ReturningCustomers), float64(row.OrderingCustomers)),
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
	summary, err := s.orders.CustomerRfmSummary(ctx, req.ProjectID, from, to)
	if err != nil {
		return nil, err
	}
	segments := []orderdto.CustomerRfmSegment{
		{Key: ordermodel.RfmSegmentVip, Count: summary.Vip},
		{Key: ordermodel.RfmSegmentPotential, Count: summary.Potential},
		{Key: ordermodel.RfmSegmentLowValue, Count: summary.LowValue},
	}
	total := summary.Customers
	var prior int64
	for i, seg := range segments {
		// 先累计人数，再求比例，避免逐段相加已舍入的百分比。
		segments[i].PriorSharePct = utils.ClampPct(float64(prior), float64(summary.Customers))
		segments[i].SharePct = utils.ClampPct(float64(seg.Count), float64(summary.Customers))
		prior += seg.Count
		if segment == seg.Key {
			total = seg.Count
		}
	}
	page := req.Page
	if page > 0 {
		page = pagination.ClampPage(page, limit, total)
		offset = pagination.PageOffset(page, limit)
	}
	rows, err := s.orders.CustomerRfmList(ctx, req.ProjectID, from, to, segment, limit, offset)
	if err != nil {
		return nil, err
	}

	end := to.AddDate(0, 0, -1)
	res = &orderdto.CustomerRfmResp{
		Segments:   segments,
		Pagination: pagination.NewPage(total, page, limit),
		ProjectID:  req.ProjectID,
		From:       from.Format(utils.LayoutDay),
		To:         end.Format(utils.LayoutDay),
		Customers:  summary.Customers,
		Vip:        summary.Vip,
		Potential:  summary.Potential,
		LowValue:   summary.LowValue,
		Total:      total,
		Items:      make([]orderdto.CustomerRfmItem, 0, len(rows)),
	}
	if req.Page > 0 {
		res.Page, res.Limit = page, limit
	}
	rec, freq, mon, err := s.orders.CustomerRfmScoreBuckets(ctx, req.ProjectID, from, to)
	if err != nil {
		return nil, err
	}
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
	res.ScoreSeries = slices.Clone(res.ScoreRows)
	slices.Reverse(res.ScoreSeries)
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
	if s.customers != nil && len(res.Items) > 0 {
		ids := make([]uint64, 0, len(res.Items))
		for _, it := range res.Items {
			if it.UserID > 0 {
				ids = append(ids, uint64(it.UserID))
			}
		}
		if len(ids) > 0 {
			people, perr := s.customers.ByIDs(ctx, ids)
			if perr != nil {
				return nil, perr
			}
			for i := range res.Items {
				if info := people[uint64(res.Items[i].UserID)]; info != nil && res.Items[i].UserID > 0 {
					res.Items[i].Name = info.DisplayName
					res.Items[i].Email = info.Email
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

	// 查询按首单月份和活动月份升序返回。先用最早的首单月确定所有群组共用的列数。
	out.Months = 1
	if len(rows) > 0 {
		out.Months = min(months, max(1, monthsBetween(monthStartUTC(rows[0].CohortMonth), thisMonth)+1))
	}
	out.MonthIndices = make([]int, out.Months)
	for k := range out.MonthIndices {
		out.MonthIndices[k] = k
	}
	var cohort time.Time
	var cur *orderdto.CustomerCohortRow
	for _, r := range rows {
		cm := monthStartUTC(r.CohortMonth)
		if cur == nil || !cohort.Equal(cm) {
			cohort = cm
			cells := make([]orderdto.CustomerCohortCell, out.Months)
			for k := range cells {
				month := cohort.AddDate(0, k, 0)
				cells[k] = orderdto.CustomerCohortCell{MonthIndex: k, Month: month.Format(layoutMonth), Reached: !month.After(thisMonth)}
			}
			out.Rows = append(out.Rows, orderdto.CustomerCohortRow{CohortMonth: cells[0].Month, CohortSize: r.CohortSize, Cells: cells})
			cur = &out.Rows[len(out.Rows)-1]
			out.Cohorts++
			out.Customers += r.CohortSize
		}
		idx := monthsBetween(cohort, monthStartUTC(r.ActivityMonth))
		if idx < 0 || idx >= out.Months {
			continue
		}
		cell := &cur.Cells[idx]
		cell.ActiveCustomers = r.ActiveCustomers
		cell.RetentionRatePct = retentionPct(r.ActiveCustomers, r.CohortSize)
		cell.Reached = true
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
