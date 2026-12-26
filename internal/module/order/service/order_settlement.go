package orderservice

import (
	"context"
	"sort"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
)

// SettlementSummary 计算共享的冻结结算与独立售后流水报表。
func (s *Service) SettlementSummary(ctx context.Context, projectID, fromRaw, toRaw, grain string) (*orderdto.SettlementSummary, error) {
	return s.settlementSummaryWith(ctx, projectID, fromRaw, toRaw, grain, ordermodel.OrderOverviewFilter{})
}

// settlementSummaryWith 在 SettlementSummary 的基础上带订单下钻条件（支付方式 / UTM 来源）。
func (s *Service) settlementSummaryWith(ctx context.Context, projectID, fromRaw, toRaw, grain string,
	f ordermodel.OrderOverviewFilter) (*orderdto.SettlementSummary, error) {
	if grain == "" {
		grain = "day"
	}
	if grain != "day" && grain != "week" && grain != "month" {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	fromRaw, toRaw = overviewRange(fromRaw, toRaw)
	from, to, err := normalizeRangeWindow(fromRaw, toRaw, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	out := &orderdto.SettlementSummary{From: fromRaw, To: toRaw, Grain: grain, Currency: orderCurrency()}
	if projectID == "" {
		return out, nil
	}
	settled, adjustments, err := s.orders.SettlementBuckets(ctx, projectID, ordermodel.OrderStatusCompleted, grain, from, to, f)
	if err != nil {
		return nil, err
	}
	out.Periods, out.Total = settlementPeriods(settled, adjustments)
	out.PeriodBars = buildSettlementPeriodBars(out.Periods)
	return out, nil
}

func buildSettlementPeriodBars(periods []orderdto.SettlementPeriod) []utils.BarChartPoint {
	bars := make([]utils.BarChartPoint, 0, len(periods))
	for _, p := range periods {
		np := p.NetProfit
		if np < 0 {
			np = 0
		}
		bars = append(bars, utils.BarChartPoint{
			Label:         p.Bucket.Format("2006-01-02"),
			Value:         float64(p.Revenue),
			ValueText:     money.FormatCentsFixed(p.Revenue),
			Secondary:     float64(np),
			SecondaryText: money.FormatCentsFixed(p.NetProfit),
		})
	}
	return utils.LayoutBarChart(bars)
}

func settlementPeriods(settled, adjustments []ordermodel.SettlementBucketRow) ([]orderdto.SettlementPeriod, orderdto.SettlementPeriod) {
	byTime := make(map[time.Time]orderdto.SettlementPeriod, len(settled)+len(adjustments))
	for _, row := range settled {
		bucket := row.Bucket.UTC()
		byTime[bucket] = orderdto.SettlementPeriod{
			Bucket: bucket, Orders: row.Orders, Revenue: row.Revenue, OutboundCost: row.OutboundCost,
			ShippingCost: row.ShippingCost, Fees: row.Fees, Profit: row.Profit,
		}
	}
	for _, row := range adjustments {
		bucket := row.Bucket.UTC()
		p := byTime[bucket]
		p.Bucket, p.Adjustments = bucket, row.Adjustments
		byTime[bucket] = p
	}
	periods := make([]orderdto.SettlementPeriod, 0, len(byTime))
	var total orderdto.SettlementPeriod
	for _, p := range byTime {
		total.Orders += p.Orders
		total.Revenue += p.Revenue
		total.OutboundCost += p.OutboundCost
		total.ShippingCost += p.ShippingCost
		total.Fees += p.Fees
		total.Profit += p.Profit
		total.Adjustments += p.Adjustments
		periods = append(periods, settlementRatios(p))
	}
	sort.Slice(periods, func(i, j int) bool { return periods[i].Bucket.Before(periods[j].Bucket) })
	return periods, settlementRatios(total)
}

func settlementRatios(p orderdto.SettlementPeriod) orderdto.SettlementPeriod {
	p.TotalCost = p.OutboundCost + p.ShippingCost + p.Fees
	p.NetProfit = p.Profit - p.Adjustments
	p.AOV = ratioCents(p.Revenue, p.Orders)
	p.Margin = ratioFloat(p.Profit, p.Revenue) * 100
	p.CostReturn = ratioFloat(p.Profit, p.TotalCost) * 100
	return p
}

// CompletedWorkbench 读取时间窗内冻结订单分页及顶层商品排行。
func (s *Service) CompletedWorkbench(ctx context.Context, projectID string, q *orderdto.OverviewQuery) (*orderdto.CompletedWorkbenchView, error) {
	summary, err := s.SettlementSummary(ctx, projectID, q.From, q.To, q.Grain)
	if err != nil {
		return nil, err
	}
	from, to, err := normalizeRangeWindow(summary.From, summary.To, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	const limit = 20
	page := pagination.ClampPage(max(q.Page, 1), limit, summary.Total.Orders)
	if projectID == "" {
		return &orderdto.CompletedWorkbenchView{Pagination: pagination.NewPage(0, 1, limit), Settlement: summary, Page: page, Limit: limit}, nil
	}
	rows, total, err := s.orders.SettlementOrders(ctx, projectID, ordermodel.OrderStatusCompleted, from, to, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	orders, err := s.completedOrderData(ctx, projectID, rows)
	if err != nil {
		return nil, err
	}
	products, err := s.items.SettledProductRank(ctx, projectID, ordermodel.OrderStatusCompleted, from, to, 20)
	if err != nil {
		return nil, err
	}
	out := &orderdto.CompletedWorkbenchView{
		Pagination: pagination.NewPage(total, page, limit), SelectedProject: projectID, Settlement: summary, Orders: orders, Total: total, Page: page, Limit: limit,
	}
	for _, p := range products {
		out.Products = append(out.Products, &orderdto.OverviewProductStats{ProductID: p.ProductID, ProductName: p.ProductName, Units: p.Units, Sales: p.Sales})
	}
	return out, nil
}

func (s *Service) completedOrderData(ctx context.Context, projectID string, rows []ordermodel.SettlementDetailRow) ([]orderdto.SettlementOrder, error) {
	base := make([]ordermodel.WorkbenchOrderRow, 0, len(rows))
	for _, row := range rows {
		base = append(base, row.WorkbenchOrderRow)
	}
	orders, err := s.workbenchOrderData(ctx, projectID, base)
	if err != nil {
		return nil, err
	}
	out := make([]orderdto.SettlementOrder, 0, len(rows))
	for i, row := range rows {
		out = append(out, orderdto.SettlementOrder{WorkbenchOrder: orders[i], CompletedAt: row.CompletedAt, Revenue: row.Revenue,
			OutboundCost: row.OutboundCost, ShippingCost: row.ShippingCost, Profit: row.Profit, Margin: ratioFloat(row.Profit, row.Revenue) * 100})
	}
	return out, nil
}
