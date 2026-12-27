package orderservice

import (
	"context"
	"sort"
	"strings"
	"time"

	ordercontract "go_wp/internal/module/order/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const (
	churnMonitorDefaultDays        = 365
	failedOrdersDefaultDays        = 30
	churnMonitorDefaultPageSize    = 20
	churnMonitorMaxPageSize        = 100
	customerFailedDefaultLimit     = 10
	customerFailedMaxLimit         = 50
	churnMonitorHistoryBasicCap    = 5000
)

var _ ordercontract.CustomerChurnMonitorReader = (*Service)(nil)

// normalizeChurnWindow 统一按 UTC 日桶归一查询区间，缺省时按 defaultDays 自动补齐，避免默认空日期报错。
func normalizeChurnWindow(rawFrom, rawTo string, defaultDays int, now time.Time) (from, to time.Time, err error) {
	if defaultDays <= 0 || defaultDays > maxRangeDays {
		defaultDays = failedOrdersDefaultDays
	}
	today := dayStart(now.UTC())
	rawFrom = strings.TrimSpace(rawFrom)
	rawTo = strings.TrimSpace(rawTo)

	var dayFrom, dayTo time.Time
	switch {
	case rawFrom == "" && rawTo == "":
		dayTo = today
		dayFrom = today.AddDate(0, 0, -(defaultDays - 1))
	case rawFrom == "":
		parsedTo, ok := parseDay(rawTo)
		if !ok {
			return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
		}
		if parsedTo.After(today) {
			parsedTo = today
		}
		dayTo = parsedTo
		dayFrom = dayTo.AddDate(0, 0, -(defaultDays - 1))
	case rawTo == "":
		parsedFrom, ok := parseDay(rawFrom)
		if !ok {
			return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
		}
		dayFrom = parsedFrom
		dayTo = today
	default:
		parsedFrom, okFrom := parseDay(rawFrom)
		parsedTo, okTo := parseDay(rawTo)
		if !okFrom || !okTo {
			return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
		}
		dayFrom, dayTo = parsedFrom, parsedTo
	}

	to = dayTo.AddDate(0, 0, 1)
	if tomorrow := today.AddDate(0, 0, 1); to.After(tomorrow) {
		to = tomorrow
	}
	from = dayFrom
	if !from.Before(to) {
		return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if to.Sub(from) > time.Duration(maxRangeDays)*24*time.Hour {
		return time.Time{}, time.Time{}, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return from, to, nil
}

func normalizeChurnTier(raw string) (string, error) {
	v := strings.TrimSpace(strings.ToLower(raw))
	switch v {
	case "", "yellow", "orange", "red", "black":
		return v, nil
	default:
		return "", orderenums.Err(orderenums.ErrInvalidParam)
	}
}

func normalizeFailedOrderStatus(raw string) (display string, statuses []string, err error) {
	v := strings.TrimSpace(strings.ToLower(raw))
	switch v {
	case "", "all":
		return "", []string{ordermodel.OrderStatusFailed, ordermodel.OrderStatusCancelled}, nil
	case ordermodel.OrderStatusFailed:
		return ordermodel.OrderStatusFailed, []string{ordermodel.OrderStatusFailed}, nil
	case ordermodel.OrderStatusCancelled:
		return ordermodel.OrderStatusCancelled, []string{ordermodel.OrderStatusCancelled}, nil
	default:
		return "", nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
}

type churnHistoryMeta struct {
	paidCount   int64
	lastOrderID uint64
	lastOrderNo string
	name        string
	email       string
}

func buildChurnHistoryIndex(basicOrders []*ordermodel.OrderEntity) map[uint64]*churnHistoryMeta {
	idx := make(map[uint64]*churnHistoryMeta, len(basicOrders))
	for _, o := range basicOrders {
		if o == nil || o.UserID == nil || *o.UserID == 0 {
			continue
		}
		uid := *o.UserID
		meta, ok := idx[uid]
		if !ok {
			meta = &churnHistoryMeta{
				lastOrderID: o.ID,
				lastOrderNo: o.OrderNo,
				name:        strings.TrimSpace(o.CustomerName),
				email:       strings.TrimSpace(o.CustomerEmail),
			}
			idx[uid] = meta
		}
		meta.paidCount++
	}
	return idx
}

func buildChurnDetailRows(
	activityRows []*ordermodel.OrderCustomerActivityRow,
	obsDay time.Time,
	spent map[uint64]int64,
	history map[uint64]*churnHistoryMeta,
	currency string,
	tierFilter string,
	minInactiveDays int,
) (filtered []*ordercontract.CustomerChurnDetailItem, tierCounts map[string]int64) {
	tierCounts = map[string]int64{"yellow": 0, "orange": 0, "red": 0, "black": 0}
	filtered = make([]*ordercontract.CustomerChurnDetailItem, 0, len(activityRows))
	for _, r := range activityRows {
		if r == nil || r.UserID <= 0 {
			continue
		}
		f := customerActivityFactsOf(r, obsDay)
		if f.Active {
			continue
		}
		tierCounts[f.ChurnKey]++
		if tierFilter != "" && f.ChurnKey != tierFilter {
			continue
		}
		if minInactiveDays > 0 && f.Days < int64(minInactiveDays) {
			continue
		}
		uid := uint64(r.UserID)
		orderCount := r.RangeOrders
		var lastOrderID uint64
		var lastOrderNo, custName, custEmail string
		if meta := history[uid]; meta != nil {
			if meta.paidCount > orderCount {
				orderCount = meta.paidCount
			}
			lastOrderID = meta.lastOrderID
			lastOrderNo = meta.lastOrderNo
			custName = meta.name
			custEmail = meta.email
		}
		filtered = append(filtered, &ordercontract.CustomerChurnDetailItem{
			UserID:            uid,
			LastOrderID:       lastOrderID,
			LastOrderNo:       lastOrderNo,
			LastOrderAt:       utils.NewJSONTime(r.LastAt.UTC()),
			DaysSinceLast:     f.Days,
			ChurnTier:         f.ChurnKey,
			HistoryOrderCount: orderCount,
			HistoryAmount:     spent[uid],
			Currency:          currency,
			CustomerName:      custName,
			CustomerEmail:     custEmail,
		})
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].DaysSinceLast != filtered[j].DaysSinceLast {
			return filtered[i].DaysSinceLast > filtered[j].DaysSinceLast
		}
		if filtered[i].HistoryAmount != filtered[j].HistoryAmount {
			return filtered[i].HistoryAmount > filtered[j].HistoryAmount
		}
		return filtered[i].UserID < filtered[j].UserID
	})
	return filtered, tierCounts
}

func failedOrderItemFromEntity(o *ordermodel.OrderEntity, fallbackCurrency string) *ordercontract.FailedOrCancelledOrderItem {
	if o == nil {
		return nil
	}
	phone := strings.TrimSpace(o.CustomerPhone)
	if phone == "" {
		phone = strings.TrimSpace(o.ShipPhone)
	}
	curr := strings.TrimSpace(o.Currency)
	if curr == "" {
		curr = fallbackCurrency
	}
	return &ordercontract.FailedOrCancelledOrderItem{
		OrderID:       o.ID,
		OrderNo:       o.OrderNo,
		UserID:        o.UserID,
		CustomerName:  strings.TrimSpace(o.CustomerName),
		CustomerEmail: strings.TrimSpace(o.CustomerEmail),
		CustomerPhone: phone,
		Status:        o.Status,
		CancelReason:  strings.TrimSpace(o.CancelReason),
		Total:         o.Total,
		Currency:      curr,
		CreatedAt:     utils.NewJSONTime(o.CreateTime.UTC()),
	}
}

// CustomerChurnDetails 返回流失客户分页明细、各档位计数与历史成交汇总（UTC 时间桶）。
func (s *Service) CustomerChurnDetails(ctx context.Context, req *ordercontract.CustomerChurnDetailsReq) (*ordercontract.CustomerChurnDetailsResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	tier, err := normalizeChurnTier(req.ChurnTier)
	if err != nil {
		return nil, err
	}
	from, to, err := normalizeChurnWindow(req.From, req.To, churnMonitorDefaultDays, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, churnMonitorDefaultPageSize, churnMonitorMaxPageSize)
	obsDay := to.AddDate(0, 0, -1)
	currency := orderCurrency()

	out := &ordercontract.CustomerChurnDetailsResp{
		ProjectID:       projectID,
		From:            from.Format(utils.LayoutDay),
		To:              obsDay.Format(utils.LayoutDay),
		ObservationDate: obsDay.Format(utils.LayoutDay),
		ChurnTier:       tier,
		Currency:        currency,
		Page:            1,
		Limit:           limit,
		Pagination:      pagination.NewPage(0, 1, limit),
		TierCounts:      map[string]int64{"yellow": 0, "orange": 0, "red": 0, "black": 0},
		Rows:            []*ordercontract.CustomerChurnDetailItem{},
	}
	if s == nil || s.orders == nil {
		return out, nil
	}

	activityRows, _, err := s.customerActivityRows(ctx, projectID, from, to)
	if err != nil {
		return nil, err
	}
	spent, err := s.orders.SpentTotalsByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	basicOrders, err := s.orders.ListAllBasic(ctx, projectID, "", ordermodel.DefaultSalesStatuses, nil, nil, churnMonitorHistoryBasicCap)
	if err != nil {
		return nil, err
	}
	historyIdx := buildChurnHistoryIndex(basicOrders)

	allRows, tierCounts := buildChurnDetailRows(activityRows, obsDay, spent, historyIdx, currency, tier, req.MinInactiveDays)
	total := int64(len(allRows))
	pageRows, page := pagination.Slice(allRows, page, limit)

	// 仅对当前页的最近成交单做一次批量回查，补齐客户联系电话（零 N+1）。
	lastOrderIDs := make([]uint64, 0, len(pageRows))
	for _, row := range pageRows {
		if row != nil && row.LastOrderID > 0 {
			lastOrderIDs = append(lastOrderIDs, row.LastOrderID)
		}
	}
	if len(lastOrderIDs) > 0 {
		entities, _, lerr := s.orders.List(ctx, ordermodel.OrderFilter{
			ProjectID: projectID,
			IDs:       lastOrderIDs,
		}, pagination.ByPage(1, len(lastOrderIDs)))
		if lerr == nil {
			byOrderID := make(map[uint64]*ordermodel.OrderEntity, len(entities))
			for _, e := range entities {
				if e != nil {
					byOrderID[e.ID] = e
				}
			}
			for _, row := range pageRows {
				if row == nil || row.LastOrderID == 0 {
					continue
				}
				e := byOrderID[row.LastOrderID]
				if e == nil {
					continue
				}
				phone := strings.TrimSpace(e.CustomerPhone)
				if phone == "" {
					phone = strings.TrimSpace(e.ShipPhone)
				}
				row.CustomerPhone = phone
				if row.CustomerName == "" {
					row.CustomerName = strings.TrimSpace(e.CustomerName)
				}
				if row.CustomerEmail == "" {
					row.CustomerEmail = strings.TrimSpace(e.CustomerEmail)
				}
			}
		}
	}

	out.Total = total
	out.Page = page
	out.Limit = limit
	out.Pagination = pagination.NewPage(total, page, limit)
	out.TierCounts = tierCounts
	out.Rows = pageRows
	return out, nil
}

// ListFailedOrCancelledOrders 分页返回下单失败或取消的订单列表，并给出同条件下的状态汇总计数。
func (s *Service) ListFailedOrCancelledOrders(ctx context.Context, req *ordercontract.FailedOrCancelledOrdersReq) (*ordercontract.FailedOrCancelledOrdersResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	displayStatus, statuses, err := normalizeFailedOrderStatus(req.Status)
	if err != nil {
		return nil, err
	}
	from, to, err := normalizeChurnWindow(req.From, req.To, failedOrdersDefaultDays, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, churnMonitorDefaultPageSize, churnMonitorMaxPageSize)
	toInclusive := to.Add(-time.Nanosecond)
	keyword := strings.TrimSpace(req.Keyword)
	obsDay := to.AddDate(0, 0, -1)

	out := &ordercontract.FailedOrCancelledOrdersResp{
		ProjectID:  projectID,
		From:       from.Format(utils.LayoutDay),
		To:         obsDay.Format(utils.LayoutDay),
		Status:     displayStatus,
		Page:       1,
		Limit:      limit,
		Pagination: pagination.NewPage(0, 1, limit),
		Rows:       []*ordercontract.FailedOrCancelledOrderItem{},
	}
	if s == nil || s.orders == nil {
		return out, nil
	}

	entities, total, err := s.orders.List(ctx, ordermodel.OrderFilter{
		ProjectID:   projectID,
		Statuses:    statuses,
		CreatedFrom: &from,
		CreatedTo:   &toInclusive,
		Keyword:     keyword,
	}, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, limit, total)

	countOnly := func(st string) (int64, error) {
		_, cnt, cerr := s.orders.List(ctx, ordermodel.OrderFilter{
			ProjectID:   projectID,
			Status:      st,
			CreatedFrom: &from,
			CreatedTo:   &toInclusive,
			Keyword:     keyword,
		}, func(int64) (int, int) { return 0, 1 })
		return cnt, cerr
	}
	var failedCnt, cancelledCnt int64
	if displayStatus == ordermodel.OrderStatusFailed {
		failedCnt = total
		cancelledCnt, _ = countOnly(ordermodel.OrderStatusCancelled)
	} else if displayStatus == ordermodel.OrderStatusCancelled {
		cancelledCnt = total
		failedCnt, _ = countOnly(ordermodel.OrderStatusFailed)
	} else {
		failedCnt, _ = countOnly(ordermodel.OrderStatusFailed)
		cancelledCnt, _ = countOnly(ordermodel.OrderStatusCancelled)
	}

	fallbackCurr := orderCurrency()
	rows := make([]*ordercontract.FailedOrCancelledOrderItem, 0, len(entities))
	for _, e := range entities {
		if item := failedOrderItemFromEntity(e, fallbackCurr); item != nil {
			rows = append(rows, item)
		}
	}
	out.FailedCount = failedCnt
	out.CancelledCount = cancelledCnt
	out.AllCount = failedCnt + cancelledCnt
	out.Total = total
	out.Page = page
	out.Limit = limit
	out.Pagination = pagination.NewPage(total, page, limit)
	out.Rows = rows
	return out, nil
}

// ListCustomerFailedOrCancelledOrders 返回单个客户在指定工程内的最近下单失败或已取消订单。
func (s *Service) ListCustomerFailedOrCancelledOrders(ctx context.Context, req *ordercontract.CustomerFailedOrdersReq) (*ordercontract.CustomerFailedOrdersResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if req.UserID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = customerFailedDefaultLimit
	}
	if limit > customerFailedMaxLimit {
		limit = customerFailedMaxLimit
	}
	out := &ordercontract.CustomerFailedOrdersResp{Rows: []*ordercontract.FailedOrCancelledOrderItem{}}
	if s == nil || s.orders == nil {
		return out, nil
	}
	uid := req.UserID
	entities, total, err := s.orders.List(ctx, ordermodel.OrderFilter{
		ProjectID: strings.TrimSpace(req.ProjectID),
		UserID:    &uid,
		Statuses:  []string{ordermodel.OrderStatusFailed, ordermodel.OrderStatusCancelled},
	}, pagination.ByPage(1, limit))
	if err != nil {
		return nil, err
	}
	fallbackCurr := orderCurrency()
	out.Total = total
	out.Rows = make([]*ordercontract.FailedOrCancelledOrderItem, 0, len(entities))
	for _, e := range entities {
		if item := failedOrderItemFromEntity(e, fallbackCurr); item != nil {
			out.Rows = append(out.Rows, item)
		}
	}
	return out, nil
}
