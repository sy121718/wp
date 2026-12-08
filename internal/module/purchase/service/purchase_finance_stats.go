package purchaseservice

import (
	"context"
	"time"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchasemodel "go_wp/internal/module/purchase/model"
)

// AgingBuckets 是应付账龄分档（未到期 / 逾期 1–30 / 31–60 / 60+）。
type AgingBuckets struct {
	NotDue  float64
	Over30  float64
	Over60  float64
	Over90  float64
	Total   float64
	DueSoon float64
	Overdue float64
}

// PayableAging 计算应付账龄分档与即将到期/逾期金额。
func (s *Service) PayableAging(ctx context.Context, projectID string) (*AgingBuckets, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	settings, _ := s.GetPurchaseSettings(ctx, pid)
	alertDays := 7
	if settings != nil {
		alertDays = settings.DueAlertDays
	}
	bills, berr := s.m.ListBills(ctx, pid, 5000, 0)
	if berr != nil {
		return nil, berr
	}
	paid, perr := s.m.ListPayments(ctx, pid, 5000, 0)
	if perr != nil {
		return nil, perr
	}
	// 按账单汇总已付（主币种）。
	paidByBill := map[string]float64{}
	for _, p := range paid {
		if p.BillID != nil {
			paidByBill[*p.BillID] += p.BaseAmount
		}
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := &AgingBuckets{}
	for _, b := range bills {
		if b.IsReversal {
			continue
		}
		remain := b.BaseAmount - paidByBill[b.ID]
		if remain <= 0 {
			continue
		}
		out.Total += remain
		if b.DueAt == nil {
			out.NotDue += remain
			continue
		}
		due := time.Date(b.DueAt.Year(), b.DueAt.Month(), b.DueAt.Day(), 0, 0, 0, 0, time.UTC)
		if !due.Before(today) {
			out.NotDue += remain
			if due.Sub(today) <= time.Duration(alertDays)*24*time.Hour {
				out.DueSoon += remain
			}
			continue
		}
		overdueDays := int(today.Sub(due).Hours() / 24)
		out.Overdue += remain
		switch {
		case overdueDays <= 30:
			out.Over30 += remain
		case overdueDays <= 60:
			out.Over60 += remain
		default:
			out.Over90 += remain
		}
	}
	return out, nil
}

// ThreeWayCompare 返回某采购单的三单对照：订购数 / 到货数 / 账单数（账单按行无法精确拆，用总额估件数近似）。
func (s *Service) ThreeWayCompare(ctx context.Context, projectID, orderID string) (*purchasedto.ThreeWayMatchView, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	order, oerr := s.m.GetPurchaseOrder(ctx, orderID, pid)
	if oerr != nil {
		return nil, oerr
	}
	lines, lerr := s.m.ListPurchaseLines(ctx, orderID, pid)
	if lerr != nil {
		return nil, lerr
	}
	out := &purchasedto.ThreeWayMatchView{}
	for _, l := range lines {
		out.OrderedQty += l.Quantity
		out.ReceivedQty += l.ReceivedQuantity
	}
	settings, _ := s.GetPurchaseSettings(ctx, pid)
	tolerance := 5
	if settings != nil {
		tolerance = settings.MatchTolerancePct
	}
	// 账单数：按该单关联账单的主币种金额 / 订购均单价估算件数。
	var billedBase float64
	bills, _ := s.m.ListBills(ctx, pid, 5000, 0)
	for _, b := range bills {
		if b.IsReversal {
			continue
		}
		if containsID(b.OrderIDs, orderID) {
			billedBase += b.BaseAmount
		}
	}
	orderBase := order.BaseTotal
	if orderBase <= 0 {
		orderBase = s.orderBaseTotalOf(ctx, pid, order)
	}
	if out.OrderedQty > 0 && orderBase > 0 {
		out.BilledQty = int(float64(out.OrderedQty) * billedBase / orderBase)
	}
	_ = purchasemodel.BillEntity{}
	if out.OrderedQty > 0 && billedBase > 0 && orderBase > 0 {
		diffPct := abs64((billedBase - orderBase) / orderBase * 100)
		out.OverTolerance = diffPct > float64(tolerance)
	}
	return out, nil
}

func containsID(rawJSON, id string) bool {
	return len(rawJSON) > 0 && indexOf(rawJSON, id) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
