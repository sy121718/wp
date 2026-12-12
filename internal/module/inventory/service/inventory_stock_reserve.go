package inventoryservice

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/database"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
)

func (s *Service) ReserveStock(ctx context.Context, req *inventorydto.ReserveStockReq) (res *inventorydto.StockReserveResp, err error) {
	out, err := s.reserveStockOn(ctx, nil, req, resolveReserveOp)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error) {
	_, err = s.reserveStockOn(ctx, tx, req, resolveReserveOp)
	return err
}

func (s *Service) ReleaseStock(ctx context.Context, req *inventorydto.ReserveStockReq) (res *inventorydto.StockReserveResp, err error) {
	return s.reserveStockOn(ctx, nil, req, resolveReleaseOp)
}

func (s *Service) ReleaseStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error) {
	_, err = s.reserveStockOn(ctx, tx, req, resolveReleaseOp)
	return err
}

type reserveOp struct {
	sign int

	insufficient string
}

var (
	resolveReserveOp = reserveOp{sign: +1, insufficient: inventoryenums.ErrStockInsufficient}
	resolveReleaseOp = reserveOp{sign: -1, insufficient: inventoryenums.ErrReserveUnderflow}
)

func (s *Service) reserveStockOn(ctx context.Context, tx *gorm.DB,
	req *inventorydto.ReserveStockReq, op reserveOp) (out *inventorydto.StockReserveResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if len(req.Lines) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesRequired)
	}
	if len(req.Lines) > maxBatchLines {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesTooMany)
	}
	// 已持有订单事务时，工程校验、选仓和 SKU 定位不能另借连接，否则池满后会互相等待。
	if tx != nil && !database.InTx(ctx) {
		ctx = database.WithTxCtx(ctx, tx, "")
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	targets, err := s.reserveTargets(ctx, projectID, req.Lines, op.sign)
	if err != nil {
		return nil, err
	}
	apply := func(t *gorm.DB) error {
		res, aerr := s.applyReservations(ctx, t, projectID, targets, op)
		if aerr != nil {
			return aerr
		}
		out = res
		return nil
	}
	if tx != nil {
		return out, apply(tx)
	}
	if err = s.m.Transaction(ctx, apply); err != nil {
		return nil, err
	}
	return out, nil
}

type reserveTarget struct {
	key       stockKey
	warehouse *inventorymodel.WarehouseEntity
	variantID string
	skuCode   string
	delta     int
}

func (s *Service) reserveTargets(ctx context.Context, projectID string,
	lines []inventorydto.ReserveStockLine, sign int) (targets []*reserveTarget, err error) {
	for i := range lines {
		if strings.TrimSpace(lines[i].VariantID) == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrStockVariantRequired)
		}
		if lines[i].Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
	}
	// 未指定仓库的行按扣减优先级跨仓拆分；这里拿到的是带仓的行。
	// 释放方向必须按「已预占的量」在仓间摊回，而不是按新可用量重新分配
	// （可用量已扣掉预占，按可用量摊会误报不足）。
	lines, err = s.assignReserveWarehousesBySign(ctx, projectID, lines, sign)
	if err != nil {
		return nil, err
	}

	byKey := make(map[stockKey]*reserveTarget, len(lines))
	order := make([]stockKey, 0, len(lines))
	for i := range lines {
		line := lines[i]
		variantID := strings.TrimSpace(line.VariantID)
		wh, werr := s.resolveWarehouse(ctx, projectID, strings.TrimSpace(line.WarehouseID))
		if werr != nil {
			return nil, werr
		}

		key, serr := s.resolveLineStockKey(ctx, projectID, wh, variantID, line.SKUCode)
		if serr != nil {
			return nil, serr
		}
		if t, ok := byKey[key]; ok {
			t.delta += line.Quantity
			continue
		}
		byKey[key] = &reserveTarget{
			key: key, warehouse: wh, variantID: variantID,
			skuCode: key.skuCode,
			delta:   line.Quantity,
		}
		order = append(order, key)
	}

	sorted := make([]stockKey, len(order))
	copy(sorted, order)
	slices.SortFunc(sorted, func(a, b stockKey) int {
		return cmp.Or(cmp.Compare(a.warehouseID, b.warehouseID), cmp.Compare(a.skuCode, b.skuCode))
	})
	targets = make([]*reserveTarget, 0, len(sorted))
	for _, k := range sorted {
		targets = append(targets, byKey[k])
	}
	return targets, nil
}

// assignReserveWarehouses 给未指定仓库的预占行按扣减优先级（deduct_priority ASC，
// 同优先级按仓码）跨仓拆分；显式指定仓库的行原样保留。
//
// 为什么必须支持未指定：订单抓单 / 代客建单只认变体，不先选仓；
// 让调用方先查默认仓再填进来，等于把「默认仓」重新升级成硬依赖 ——
// 默认仓停用或缺失时整单预占失败，而货明明摆在别的仓里。
// assignReserveWarehousesBySign 按方向挑摊回口径：预占(+1)按可用量，释放(-1)按已预占量。
func (s *Service) assignReserveWarehousesBySign(ctx context.Context, projectID string,
	lines []inventorydto.ReserveStockLine, sign int) (out []inventorydto.ReserveStockLine, err error) {
	return s.assignReserveWarehousesWith(ctx, projectID, lines, sign)
}

func (s *Service) assignReserveWarehouses(ctx context.Context, projectID string,
	lines []inventorydto.ReserveStockLine) (out []inventorydto.ReserveStockLine, err error) {
	return s.assignReserveWarehousesWith(ctx, projectID, lines, 1)
}

func (s *Service) assignReserveWarehousesWith(ctx context.Context, projectID string,
	lines []inventorydto.ReserveStockLine, sign int) (out []inventorydto.ReserveStockLine, err error) {
	hasPending := false
	variantIDs := make([]string, 0, len(lines))
	skuCodes := make([]string, 0, len(lines))
	seenVar := make(map[string]bool, len(lines))
	seenSKU := make(map[string]bool, len(lines))
	for i := range lines {
		if strings.TrimSpace(lines[i].WarehouseID) != "" {
			continue
		}
		hasPending = true
		v := strings.TrimSpace(lines[i].VariantID)
		if v != "" && !seenVar[v] {
			seenVar[v] = true
			variantIDs = append(variantIDs, v)
		}
		sku := strings.ToUpper(strings.TrimSpace(lines[i].SKUCode))
		if sku != "" && !seenSKU[sku] {
			seenSKU[sku] = true
			skuCodes = append(skuCodes, sku)
		}
	}
	if !hasPending {
		return lines, nil
	}
	candidates, err := s.deductCandidatesOf(ctx, projectID, variantIDs, skuCodes)
	if err != nil {
		return nil, err
	}
	byVar, bySKU := indexDeductCandidates(candidates, sign)
	out = make([]inventorydto.ReserveStockLine, len(lines))
	copy(out, lines)

	cursor := make(map[string]int, len(lines))
	for i := range lines {
		if strings.TrimSpace(lines[i].WarehouseID) != "" {
			continue
		}
		line := lines[i]
		cands, ckey := pickDeductCandidates(line.VariantID, line.SKUCode, byVar, bySKU)
		pieces, aerr := allocatePieces(cands, cursor[ckey], line.Quantity)
		if aerr != nil {
			return nil, aerr
		}
		cursor[ckey] += line.Quantity

		out[i].WarehouseID = pieces[0].warehouseID
		if pieces[0].skuCode != "" {
			out[i].SKUCode = pieces[0].skuCode
		}
		out[i].Quantity = pieces[0].take
		for _, p := range pieces[1:] {
			extra := line
			extra.WarehouseID = p.warehouseID
			if p.skuCode != "" {
				extra.SKUCode = p.skuCode
			}
			extra.Quantity = p.take
			out = append(out, extra)
		}
	}
	return out, nil
}

func (s *Service) applyReservations(ctx context.Context, tx *gorm.DB, projectID string,
	targets []*reserveTarget, op reserveOp) (out *inventorydto.StockReserveResp, err error) {
	now := time.Now().UTC()
	out = &inventorydto.StockReserveResp{
		ProjectID: projectID,
		Lines:     make([]*inventorydto.StockReserveLineResp, 0, len(targets)),
	}
	for _, t := range targets {
		variantID := t.variantID
		row, lerr := s.m.LockStockBySKUTx(ctx, tx, projectID, t.key.warehouseID, t.key.skuCode)
		if lerr != nil {
			if errors.Is(lerr, gorm.ErrRecordNotFound) {

				return nil, inventoryenums.Err(inventoryenums.ErrStockNotFound)
			}
			return nil, lerr
		}
		if !row.TrackQuantity {

			continue
		}
		delta := op.sign * t.delta
		affected, uerr := s.m.UpdateStockReservedTx(ctx, tx, row.ID, delta, now)
		if uerr != nil {
			return nil, uerr
		}
		if affected == 0 {

			return nil, inventoryenums.Err(op.insufficient)
		}
		remaining := row.ReservedQuantity + delta
		out.Lines = append(out.Lines, &inventorydto.StockReserveLineResp{
			StockID: row.ID, WarehouseID: row.WarehouseID,
			WarehouseCode:     t.warehouse.Code,
			VariantID:         variantID,
			SKUCode:           orString(t.skuCode, row.SKUCode),
			Delta:             delta,
			ReservedQuantity:  remaining,
			Quantity:          row.Quantity,
			AvailableQuantity: availableOf(row.Quantity, remaining),
		})
	}
	return out, nil
}

func availableOf(quantity, reserved int) int {
	if v := quantity - reserved; v > 0 {
		return v
	}
	return 0
}

func (s *Service) StockAlert(ctx context.Context, projectID string) (res *inventorydto.StockAlertResp, err error) {
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	row, err := s.m.StockAlertCounts(ctx, pid)
	if err != nil {
		return nil, err
	}
	return &inventorydto.StockAlertResp{
		ProjectID: pid, Total: row.Total,
		OutOfStock: row.OutOfStock, LowStock: row.LowStock,
		Alert: row.OutOfStock + row.LowStock,
	}, nil
}
