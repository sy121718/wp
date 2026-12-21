package purchaseservice

import (
	"context"
	"slices"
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
	return agingBucketsOf(rows, settings.DueAlertDays, time.Now().UTC()), nil
}

func agingBucketsOf(rows []purchasemodel.UnpaidBillRow, alertDays int, now time.Time) *AgingBuckets {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	out := &AgingBuckets{}
	for _, b := range rows {
		if b.IsReversal {
			continue
		}
		remain := float64(amountCents(b.BaseAmount)-appliedBookCents(b)) / 100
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
	settings, err := s.purchaseSettingsOf(ctx, order.ProjectID)
	if err != nil {
		return nil, err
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
	if out.OrderedQty > 0 && billedBase > 0 && orderBase > 0 {
		diffPct := abs64((billedBase - orderBase) / orderBase * 100)
		out.OverTolerance = diffPct > float64(settings.MatchTolerancePct)
	}
	return out, nil
}

// containsID 按 JSON 字符串数组精确判断 orderID 成员关系，避免子串误命中（如 po-1 命中 po-10）。
func containsID(rawJSON, id string) bool {
	if rawJSON == "" || id == "" {
		return false
	}
	var ids []string
	if err := jsonx.Unmarshal([]byte(rawJSON), &ids); err != nil {
		return false
	}
	return slices.Contains(ids, id)
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
