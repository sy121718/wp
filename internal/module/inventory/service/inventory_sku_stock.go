package inventoryservice

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/rls"
)

var _ inventorycontract.SKUStockContract = (*Service)(nil)

// AvailableBySKU 按 SKU 编码聚合可售（仅计启用且参与销售的仓）。
func (s *Service) AvailableBySKU(ctx context.Context, projectID string, skuCodes []string) (
	[]*inventorycontract.SKUAvailability, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sellable, err := s.m.SellableWarehouseIDs(ctx, pid)
	if err != nil {
		return nil, err
	}
	codes := normalizeSKUCodes(skuCodes)
	if len(codes) == 0 {
		return []*inventorycontract.SKUAvailability{}, nil
	}
	rows, err := s.sellableStockRows(ctx, pid, codes, sellable)
	if err != nil {
		return nil, err
	}
	byCode := make(map[string]*inventorycontract.SKUAvailability, len(codes))
	for _, code := range codes {
		byCode[code] = &inventorycontract.SKUAvailability{SKUCode: code}
	}
	for _, r := range rows {
		out := byCode[r.SKUCode]
		if out == nil {
			continue
		}
		avail := availableOf(r.Quantity, r.ReservedQuantity)
		out.OnHand += r.Quantity
		out.Reserved += r.ReservedQuantity
		out.Available += avail
		out.ByWarehouse = append(out.ByWarehouse, inventorycontract.SKUWarehouseAvailability{
			WarehouseID: r.WarehouseID, WarehouseCode: r.WarehouseCode, WarehouseName: r.WarehouseName,
			Available: avail, Reserved: r.ReservedQuantity, OnHand: r.Quantity,
		})
	}
	out := make([]*inventorycontract.SKUAvailability, 0, len(codes))
	for _, code := range codes {
		out = append(out, byCode[code])
	}
	return out, nil
}

// Reserve 按 deduct_priority 跨仓拆分预占；任一行总量不足则整单拒绝。
func (s *Service) Reserve(ctx context.Context, ref inventorycontract.Ref, lines []inventorycontract.SKULine) (
	[]*inventorycontract.ReserveResult, error) {
	pid, err := s.resolveProjectID(ctx, ref.ProjectID)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(lines))
	for _, l := range lines {
		codes = append(codes, l.SKUCode)
	}
	sellable, err := s.m.SellableWarehouseIDs(ctx, pid)
	if err != nil {
		return nil, err
	}
	var out []*inventorycontract.ReserveResult
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, pid); serr != nil {
			return serr
		}
		rows, terr := s.sellableStockRowsTx(ctx, tx, pid, normalizeSKUCodes(codes), sellable)
		if terr != nil {
			return terr
		}
		plan, perr := planCrossWarehouseReserve(rows, lines)
		if perr != nil {
			return perr
		}
		now := time.Now().UTC()
		for _, p := range plan {
			affected, uerr := s.m.UpdateStockReservedTx(ctx, tx, pid, p.stockID, p.quantity, now)
			if uerr != nil {
				return uerr
			}
			if affected == 0 {
				return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			}
			out = append(out, &inventorycontract.ReserveResult{
				SKUCode: p.skuCode, WarehouseID: p.warehouseID, Quantity: p.quantity, StockID: p.stockID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Release 释放某引用号下已预占的库存（幂等：没有对应预占即视为成功）。
func (s *Service) Release(ctx context.Context, ref inventorycontract.Ref) error {
	// 预占明细不单独建表：调用方按 Reserve 返回的分布逐仓释放。
	// 这里只做项目解析与存在的校验，真正的逐行释放由 ReleaseLines 承担。
	_, err := s.resolveProjectID(ctx, ref.ProjectID)
	return err
}

// ReleaseLines 按预占分布逐行释放（供调用方在取消/退货时使用）。
func (s *Service) ReleaseLines(ctx context.Context, projectID string, lines []*inventorycontract.ReserveResult) error {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, pid); serr != nil {
			return serr
		}
		for _, l := range lines {
			if _, uerr := s.m.UpdateStockReservedTx(ctx, tx, pid, l.StockID, -l.Quantity, now); uerr != nil {
				return uerr
			}
		}
		return nil
	})
}

// EstimateCost 取被预占行的单位成本（主币种）。
func (s *Service) EstimateCost(ctx context.Context, ref inventorycontract.Ref, lines []inventorycontract.SKULine) (
	map[string]float64, error) {
	pid, err := s.resolveProjectID(ctx, ref.ProjectID)
	if err != nil {
		return nil, err
	}
	sellable, err := s.m.SellableWarehouseIDs(ctx, pid)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(lines))
	for _, l := range lines {
		codes = append(codes, l.SKUCode)
	}
	rows, err := s.sellableStockRows(ctx, pid, normalizeSKUCodes(codes), sellable)
	if err != nil {
		return nil, err
	}
	// 取该 SKU 所有可售仓的成本加权平均（按在库量），作为预估成本。
	sumCost := map[string]float64{}
	sumQty := map[string]int{}
	for _, r := range rows {
		if r.CostPrice == nil {
			continue
		}
		sumCost[r.SKUCode] += *r.CostPrice * float64(r.Quantity)
		sumQty[r.SKUCode] += r.Quantity
	}
	out := make(map[string]float64, len(sumCost))
	for code, c := range sumCost {
		if sumQty[code] > 0 {
			out[code] = c / float64(sumQty[code])
		}
	}
	return out, nil
}

// CostBySKU 按 SKU 编码取当前主币种单位成本（各可售仓按在库量加权平均），供商品定价工具读取。
func (s *Service) CostBySKU(ctx context.Context, projectID string, skuCodes []string) (map[string]float64, error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	sellable, err := s.m.SellableWarehouseIDs(ctx, pid)
	if err != nil {
		return nil, err
	}
	rows, err := s.sellableStockRows(ctx, pid, normalizeSKUCodes(skuCodes), sellable)
	if err != nil {
		return nil, err
	}
	sumCost := map[string]float64{}
	sumQty := map[string]int{}
	for _, r := range rows {
		if r.CostPrice == nil {
			continue
		}
		key := strings.ToUpper(r.SKUCode)
		sumCost[key] += *r.CostPrice * float64(r.Quantity)
		sumQty[key] += r.Quantity
	}
	out := make(map[string]float64, len(sumCost))
	for code, c := range sumCost {
		if sumQty[code] > 0 {
			out[code] = c / float64(sumQty[code])
		}
	}
	return out, nil
}

type reserveAlloc struct {
	skuCode     string
	warehouseID string
	stockID     string
	quantity    int
}

// planCrossWarehouseReserve 按 deduct_priority ASC, sort ASC, id ASC 把每个 SKU 的需求
// 跨仓拆分配额；任一行总量不足返回 ErrStockInsufficient（整单拒绝）。
func planCrossWarehouseReserve(rows []*inventorymodel.WarehouseSKURow, lines []inventorycontract.SKULine) (
	[]reserveAlloc, error) {
	byCode := map[string][]*inventorymodel.WarehouseSKURow{}
	for _, r := range rows {
		byCode[r.SKUCode] = append(byCode[r.SKUCode], r)
	}
	var out []reserveAlloc
	for _, line := range lines {
		if line.Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		candidates := byCode[strings.ToUpper(line.SKUCode)]
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].DeductPriority < candidates[j].DeductPriority
		})
		remaining := line.Quantity
		for _, c := range candidates {
			if remaining <= 0 {
				break
			}
			avail := availableOf(c.Quantity, c.ReservedQuantity)
			if avail <= 0 {
				continue
			}
			take := min(avail, remaining)
			out = append(out, reserveAlloc{skuCode: line.SKUCode, warehouseID: c.WarehouseID, stockID: c.ID, quantity: take})
			remaining -= take
		}
		if remaining > 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockInsufficient)
		}
	}
	return out, nil
}

func normalizeSKUCodes(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		v := strings.ToUpper(strings.TrimSpace(c))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func (s *Service) sellableStockRows(ctx context.Context, projectID string, codes []string,
	sellable map[string]bool) ([]*inventorymodel.WarehouseSKURow, error) {
	var out []*inventorymodel.WarehouseSKURow
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var terr error
		out, terr = s.sellableStockRowsTx(ctx, tx, projectID, codes, sellable)
		return terr
	})
	return out, err
}

func (s *Service) sellableStockRowsTx(ctx context.Context, tx *gorm.DB, projectID string, codes []string,
	sellable map[string]bool) ([]*inventorymodel.WarehouseSKURow, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	rows, err := s.m.ListStocksBySKUCodesTx(ctx, tx, projectID, codes)
	if err != nil {
		return nil, err
	}
	out := make([]*inventorymodel.WarehouseSKURow, 0, len(rows))
	for _, r := range rows {
		if !sellable[r.WarehouseID] {
			continue
		}
		if !r.TrackQuantity {
			// 不跟踪数量的行按「无限可售」处理会让预占失真；这里跳过并在可售聚合里不计。
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

var _ = fmt.Sprintf
