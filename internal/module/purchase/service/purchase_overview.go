package purchaseservice

import (
	"context"
	"sort"
	"strings"
	"time"

	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasemodel "go_wp/internal/module/purchase/model"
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

	// 账龄（主币种应付余额与分档）。
	if aging, aerr := s.PayableAging(ctx, pid); aerr == nil && aging != nil {
		out.PayableTotal, out.PayableNotDue = aging.Total, aging.NotDue
		out.PayableOver30, out.PayableOver60, out.PayableOver90 = aging.Over30, aging.Over60, aging.Over90
		out.DueSoon, out.Overdue = aging.DueSoon, aging.Overdue
		aw, ax := utils.StackedSegmentLayout([]float64{out.PayableOver30, out.PayableOver60, out.PayableOver90})
		out.Over30Width, out.Over60Width, out.Over90Width = aw[0], aw[1], aw[2]
		out.Over60X, out.Over90X = ax[1], ax[2]
	}

	// 本期采购额与供应商占比（按采购单主币种金额）。
	orders, oerr := s.m.ListOrdersInRange(ctx, pid, fromAt, toAt)
	if oerr != nil {
		return nil, oerr
	}
	supplierAmount := map[string]float64{}
	for _, o := range orders {
		amt := s.orderBaseTotalOf(ctx, pid, o)
		out.PeriodPurchaseBase += amt
		supplierAmount[o.SourceID] += amt
	}
	names, _ := s.m.SourceNames(ctx, pid)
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

	// 未结账单明细：账龄只给分档合计，概览页还要逐条账单能直达付款。
	out.UnpaidBills = s.unpaidBillsOf(ctx, pid, names)

	// 汇兑差异合计（付款）。
	payments, perr := s.m.ListPayments(ctx, pid, 5000, 0)
	if perr == nil {
		for _, p := range payments {
			out.FXDiffTotal += p.FXDiffBase
		}
	}

	// 同 SKU 近期采购价波动。
	spread, serr := s.m.SKUPriceSpread(ctx, pid, fromAt, toAt)
	if serr == nil {
		for _, r := range spread {
			out.SKUPriceSpread = append(out.SKUPriceSpread, purchasecontract.SKUPriceSpread{
				SKUCode: r.SKUCode, MinPrice: r.MinPrice, MaxPrice: r.MaxPrice, LastPrice: r.LastPrice,
			})
		}
	}
	return out, nil
}

// UnpaidBillOptions 交「某供应商 / 某采购单」当前的未结账单，供付款抽屉下拉。
// 未结口径与概览页一致：账单主币种金额减累计已付，取正数。
func (s *Service) UnpaidBillOptions(ctx context.Context, projectID, sourceID, orderID string) (
	[]purchasecontract.UnpaidBill, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	names, _ := s.m.SourceNames(ctx, pid)
	all := s.unpaidBillsOf(ctx, pid, names)
	out := make([]purchasecontract.UnpaidBill, 0, len(all))
	for _, b := range all {
		if sourceID != "" && b.SourceID != sourceID {
			continue
		}
		if orderID != "" && b.OrderID != "" && b.OrderID != orderID {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

// SourceNameOf 取供应商名称（抽屉里只读展示，不再让人手填 id）。
func (s *Service) SourceNameOf(ctx context.Context, projectID, sourceID string) (string, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(sourceID) == "" {
		return "", nil
	}
	names, nerr := s.m.SourceNames(ctx, pid)
	if nerr != nil {
		return "", nerr
	}
	return names[sourceID], nil
}

// unpaidBillsOf 汇总未结账单：已付按账单累计主币种金额，未结 = 账单主币种金额 - 已付。
// 逾期天数按 UTC 自然日算，与账龄分档同一口径。
func (s *Service) unpaidBillsOf(ctx context.Context, projectID string,
	sourceNames map[string]string) []purchasecontract.UnpaidBill {
	bills, berr := s.m.ListBills(ctx, projectID, 2000, 0)
	if berr != nil {
		return nil
	}
	payments, perr := s.m.ListPayments(ctx, projectID, 5000, 0)
	if perr != nil {
		return nil
	}
	paidByBill := map[string]float64{}
	for _, p := range payments {
		if p.BillID != nil {
			paidByBill[*p.BillID] += p.BaseAmount
		}
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := make([]purchasecontract.UnpaidBill, 0, len(bills))
	for _, b := range bills {
		if b == nil || b.IsReversal {
			continue
		}
		paid := paidByBill[b.ID]
		unpaid := b.BaseAmount - paid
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
		return out[i].BookedAt > out[j].BookedAt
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

// firstIDOf 从账单的 order_ids 里取第一个订单 id（账单可挂多张采购单，行内直达付款只带主单）。
func firstIDOf(rawJSON string) string {
	start := indexOf(rawJSON, "\"")
	if start < 0 {
		return ""
	}
	rest := rawJSON[start+1:]
	end := indexOf(rest, "\"")
	if end <= 0 {
		return ""
	}
	return rest[:end]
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
