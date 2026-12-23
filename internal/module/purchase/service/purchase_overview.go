package purchaseservice

import (
	"context"
	"sort"
	"strings"
	"time"

	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

var _ purchasecontract.OverviewStatsReader = (*Service)(nil)

// PurchaseOverview 汇总采购概览：本期采购额、应付余额与账龄、供应商占比、SKU 价格波动、汇兑差异。
func (s *Service) PurchaseOverview(ctx context.Context, projectID, from, to string) (
	*purchasecontract.PurchaseOverviewStats, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fromAt, toAt := parsePurchaseRange(from, to)
	out := &purchasecontract.PurchaseOverviewStats{}

	// 未结账单与账龄共享单条 SQL 聚合结果，避免重复拉取与 2000/5000 行截断。
	unpaidRows, uerr := s.m.ListUnpaidBillsWithPaid(ctx, pid)
	if uerr != nil {
		return nil, uerr
	}
	settings, err := s.purchaseSettingsOf(ctx, pid)
	if err != nil {
		return nil, err
	}
	credits, cerr := s.m.ReturnCreditByOrder(ctx, pid)
	if cerr != nil {
		return nil, cerr
	}
	aging := agingBucketsOf(unpaidRows, settings.DueAlertDays, time.Now().UTC(), credits)
	out.PayableTotal, out.PayableNotDue = aging.Total, aging.NotDue
	out.PayableOver30, out.PayableOver60, out.PayableOver90 = aging.Over30, aging.Over60, aging.Over90
	out.DueSoon, out.Overdue = aging.DueSoon, aging.Overdue
	aw, ax := utils.StackedSegmentLayout([]float64{out.PayableOver30, out.PayableOver60, out.PayableOver90})
	out.Over30Width, out.Over60Width, out.Over90Width = aw[0], aw[1], aw[2]
	out.Over60X, out.Over90X = ax[1], ax[2]

	// 本期采购额与供应商占比（按采购单主币种金额）。
	orders, oerr := s.m.ListOrdersInRange(ctx, pid, fromAt, toAt)
	if oerr != nil {
		return nil, oerr
	}
	// 仅历史未冻结金额的单据需要批量回算；不逐单查行项目。
	var legacyOrders []string
	for _, o := range orders {
		if o.BaseTotal <= 0 {
			legacyOrders = append(legacyOrders, o.ID)
		}
	}
	lines, err := s.m.ListPurchaseLinesByOrders(ctx, legacyOrders, pid)
	if err != nil {
		return nil, err
	}
	linesByOrder := make(map[string][]*purchasemodel.PurchaseLineEntity, len(legacyOrders))
	for _, line := range lines {
		linesByOrder[line.OrderID] = append(linesByOrder[line.OrderID], line)
	}
	supplierAmount := map[string]float64{}
	for _, o := range orders {
		amt := orderBaseTotalOf(o, linesByOrder[o.ID])
		out.PeriodPurchaseBase += amt
		supplierAmount[o.SourceID] += amt
	}
	names, nerr := s.m.SourceNames(ctx, pid)
	if nerr != nil {
		return nil, nerr
	}
	for sid, amt := range supplierAmount {
		out.SupplierShares = append(out.SupplierShares, purchasecontract.SupplierShare{
			SupplierName: names[sid], Amount: amt,
		})
	}
	sort.SliceStable(out.SupplierShares, func(i, j int) bool {
		return out.SupplierShares[i].Amount > out.SupplierShares[j].Amount
	})
	if out.PeriodPurchaseBase > 0 {
		for i := range out.SupplierShares {
			out.SupplierShares[i].SharePct = out.SupplierShares[i].Amount / out.PeriodPurchaseBase * 100
		}
	}

	// 未结账单明细由「未结与逾期账单」懒加载页签（PurchaseOverviewUnpaidBills）按需拉取，首屏不重复拼装。

	// 汇兑差异合计（付款）：数据库侧精确 SUM，无 5000 行截断。
	fxDiff, ferr := s.m.SumPaymentFXDiff(ctx, pid)
	if ferr != nil {
		return nil, ferr
	}
	out.FXDiffTotal = fxDiff

	// 同 SKU 近期采购价波动。
	spread, serr := s.m.SKUPriceSpread(ctx, pid, fromAt, toAt)
	if serr != nil {
		return nil, serr
	}
	for _, r := range spread {
		out.SKUPriceSpread = append(out.SKUPriceSpread, purchasecontract.SKUPriceSpread{
			SKUCode: r.SKUCode, MinPrice: r.MinPrice, MaxPrice: r.MaxPrice, LastPrice: r.LastPrice,
		})
	}
	return out, nil
}

// PurchaseOverviewUnpaidBills 按需查询采购概览「未结与逾期账单」页签所需的未结账单明细。
func (s *Service) PurchaseOverviewUnpaidBills(ctx context.Context, projectID string) ([]purchasecontract.UnpaidBill, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	unpaidRows, uerr := s.m.ListUnpaidBillsWithPaid(ctx, pid)
	if uerr != nil {
		return nil, uerr
	}
	names, nerr := s.m.SourceNames(ctx, pid)
	if nerr != nil {
		return nil, nerr
	}
	return buildUnpaidBills(unpaidRows, names, time.Now().UTC()), nil
}

// UnpaidBillOptions 交「某供应商 / 某采购单」当前的未结账单，供付款抽屉下拉。
// 在数据库侧按供应商及订单 JSONB 成员关系（或无关联通用账单）精确过滤，
// 避免拉全工程再按 firstIDOf(order_ids) 误漏多单关联账单。
func (s *Service) UnpaidBillOptions(ctx context.Context, projectID, sourceID, orderID string) (
	[]purchasecontract.UnpaidBill, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, uerr := s.m.ListUnpaidBillsWithPaidFiltered(ctx, pid, strings.TrimSpace(sourceID), strings.TrimSpace(orderID))
	if uerr != nil {
		return nil, uerr
	}
	return buildUnpaidBills(rows, nil, time.Now().UTC()), nil
}

// SourceNameOf 取供应商名称（抽屉里只读展示，不再让人手填 id）。
func (s *Service) SourceNameOf(ctx context.Context, projectID, sourceID string) (string, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return "", err
	}
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return "", nil
	}
	source, err := s.m.GetSource(ctx, sourceID, pid)
	if err != nil {
		return "", err
	}
	return source.Name, nil
}

// buildUnpaidBills 由 SQL 聚合行组装未结账单明细。
// 逾期天数按 UTC 自然日算，与账龄分档同一口径；同逾期天数与记账日按 BillNo/ID 稳定排序。
func buildUnpaidBills(rows []purchasemodel.UnpaidBillRow,
	sourceNames map[string]string, now time.Time) []purchasecontract.UnpaidBill {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := make([]purchasecontract.UnpaidBill, 0, len(rows))
	for _, b := range rows {
		if b.IsReversal {
			continue
		}
		paid := b.PaidAmount
		unpaid := b.Amount - paid
		if unpaid <= 0 {
			continue
		}
		row := purchasecontract.UnpaidBill{
			ID: b.ID, BillNo: b.BillNo, SourceID: b.SourceID,
			SourceName: sourceNames[b.SourceID],
			OrderID:    firstIDOf(b.OrderIDs),
			Currency:   b.Currency, Amount: b.Amount,
			PaidAmount: paid, UnpaidAmount: unpaid,
			BookedAt: b.BookedAt.Format("2006-01-02"),
			Status:   unpaidStatusOf(paid),
		}
		if b.DueAt != nil {
			row.DueAt = b.DueAt.Format("2006-01-02")
			due := time.Date(b.DueAt.Year(), b.DueAt.Month(), b.DueAt.Day(), 0, 0, 0, 0, time.UTC)
			if due.Before(today) {
				row.OverdueDays = int(today.Sub(due).Hours() / 24)
				row.Status = "overdue"
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].OverdueDays != out[j].OverdueDays {
			return out[i].OverdueDays > out[j].OverdueDays
		}
		if out[i].BookedAt != out[j].BookedAt {
			return out[i].BookedAt > out[j].BookedAt
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// unpaidStatusOf 三态：未付 / 部分已付 / （逾期由调用侧覆盖）。
func unpaidStatusOf(paid float64) string {
	if paid <= 0 {
		return "unpaid"
	}
	return "partial"
}

// firstIDOf 从账单的 order_ids JSON 数组中取第一个订单 id（账单可挂多张采购单，行内直达付款只带主单）。
func firstIDOf(rawJSON string) string {
	if rawJSON == "" {
		return ""
	}
	var ids []string
	if err := jsonx.Unmarshal([]byte(rawJSON), &ids); err != nil || len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func parsePurchaseRange(from, to string) (time.Time, time.Time) {
	now := time.Now().UTC()
	toAt := now
	fromAt := now.AddDate(0, 0, -30)
	if t, err := time.Parse(time.RFC3339, from); err == nil {
		fromAt = t.UTC()
	} else if t, err := time.Parse("2006-01-02", from); err == nil {
		fromAt = t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, to); err == nil {
		toAt = t.UTC()
	} else if t, err := time.Parse("2006-01-02", to); err == nil {
		toAt = t.UTC().Add(24 * time.Hour)
	}
	return fromAt, toAt
}

var _ = purchasemodel.PurchaseOrderEntity{}
