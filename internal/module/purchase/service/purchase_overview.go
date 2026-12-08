package purchaseservice

import (
	"context"
	"sort"
	"time"

	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasemodel "go_wp/internal/module/purchase/model"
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
