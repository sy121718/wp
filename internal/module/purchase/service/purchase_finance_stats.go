package purchaseservice

import (
	"context"
	"time"

	purchasedto "go_wp/internal/module/purchase/dto"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/jsonx"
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
	settings, err := s.purchaseSettingsOf(ctx, pid)
	if err != nil {
		return nil, err
	}
	rows, rerr := s.m.ListUnpaidBillsWithPaid(ctx, pid)
	if rerr != nil {
		return nil, rerr
	}
	credits, cerr := s.m.ReturnCreditByOrder(ctx, pid)
	if cerr != nil {
		return nil, cerr
	}
	return agingBucketsOf(rows, settings.DueAlertDays, time.Now().UTC(), credits), nil
}

func agingBucketsOf(rows []purchasemodel.UnpaidBillRow, alertDays int, now time.Time,
	returnCredits ...map[string]float64) *AgingBuckets {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	credits := map[string]float64{}
	if len(returnCredits) > 0 {
		for k, v := range returnCredits[0] {
			if v > 0 {
				credits[k] = v
			}
		}
	}
	out := &AgingBuckets{}
	for _, b := range rows {
		if b.IsReversal {
			continue
		}
		remain := float64(amountCents(b.BaseAmount)-appliedBookCents(b)) / 100
		if remain <= 0 {
			continue
		}
		// 采购退货按关联采购单冲减应付余额（主币种口径，不改冻结账单原行）。
		if len(credits) > 0 && b.OrderIDs != "" && b.OrderIDs != "[]" {
			var oids []string
			if err := jsonx.Unmarshal([]byte(b.OrderIDs), &oids); err == nil {
				for _, oid := range oids {
					if c := credits[oid]; c > 0 {
						take := min(remain, c)
						remain -= take
						credits[oid] -= take
						if remain <= 0 {
							break
						}
					}
				}
			}
		}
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
	return out
}

// ThreeWayCompare 返回某采购单的三单对照：订购数 / 到货数 / 账单数（账单按行无法精确拆，用总额估件数近似）。
func (s *Service) ThreeWayCompare(ctx context.Context, projectID, orderID string) (*purchasedto.ThreeWayMatchView, error) {
	order, lines, err := s.purchaseOrderWithLines(ctx, projectID, orderID)
	if err != nil {
		return nil, err
	}
	return s.threeWayMatchOf(ctx, order, lines)
}

func (s *Service) threeWayMatchOf(ctx context.Context, order *purchasemodel.PurchaseOrderEntity,
	lines []*purchasemodel.PurchaseLineEntity) (*purchasedto.ThreeWayMatchView, error) {
	out := &purchasedto.ThreeWayMatchView{}
	for _, l := range lines {
		out.OrderedQty += l.Quantity
		out.ReceivedQty += l.ReceivedQuantity
	}
	// 账单数：在数据库侧精确汇总该单关联的非冲销账单主币种金额，无固定行数截断。
	billedBase, berr := s.m.SumBillBaseByOrder(ctx, order.ProjectID, order.ID)
	if berr != nil {
		return nil, berr
	}
	orderBase := orderBaseTotalOf(order, lines)
	if out.OrderedQty > 0 && orderBase > 0 {
		out.BilledQty = int(float64(out.OrderedQty) * billedBase / orderBase)
	}
	// 使用建单固化的容差快照，避免修改全局采购设置回溯历史单据。
	if out.OrderedQty > 0 && billedBase > 0 && orderBase > 0 {
		diffPct := abs64((billedBase - orderBase) / orderBase * 100)
		out.OverTolerance = diffPct > float64(order.MatchTolerancePctSnapshot)
	}
	return out, nil
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
