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
	out, err := s.reserveStockOn(ctx, nil, req, false)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error) {
	_, err = s.reserveStockOn(ctx, tx, req, false)
	return err
}

func (s *Service) ReleaseStock(ctx context.Context, req *inventorydto.ReserveStockReq) (res *inventorydto.StockReserveResp, err error) {
	return s.reserveStockOn(ctx, nil, req, true)
}

func (s *Service) ReleaseStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error) {
	_, err = s.reserveStockOn(ctx, tx, req, true)
	return err
}

func (s *Service) reserveStockOn(ctx context.Context, tx *gorm.DB,
	req *inventorydto.ReserveStockReq, release bool) (out *inventorydto.StockReserveResp, err error) {
	if req == nil || strings.TrimSpace(req.SourceRef) == "" || strings.TrimSpace(req.SourceType) == "" {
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
	apply := func(t *gorm.DB) error {
		if release {
			out, err = s.consumeReservationsTx(ctx, t, projectID, req.SourceType, req.SourceRef, req.Lines, false)
			return err
		}
		targets, terr := s.reserveTargets(database.WithTxCtx(ctx, t, ""), projectID, req.Lines)
		if terr != nil {
			return terr
		}
		out, err = s.applyReservations(ctx, t, projectID, targets, req)
		return err
	}
	if tx != nil {
		err = apply(tx)
		return out, err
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
	lines []inventorydto.ReserveStockLine) (targets []*reserveTarget, err error) {
	for i := range lines {
		if strings.TrimSpace(lines[i].VariantID) == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrStockVariantRequired)
		}
		if lines[i].Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
	}
	// 未指定仓库的行按扣减优先级跨仓拆分；这里拿到的是带仓的行。
	lines, err = s.assignReserveWarehouses(ctx, projectID, lines)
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
func (s *Service) assignReserveWarehouses(ctx context.Context, projectID string,
	lines []inventorydto.ReserveStockLine) (out []inventorydto.ReserveStockLine, err error) {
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
	byVar, bySKU := indexDeductCandidates(candidates)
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
	targets []*reserveTarget, req *inventorydto.ReserveStockReq) (out *inventorydto.StockReserveResp, err error) {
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
		delta := t.delta
		affected, uerr := s.m.UpdateStockReservedTx(ctx, tx, projectID, row.ID, delta, now)
		if uerr != nil {
			return nil, uerr
		}
		if affected == 0 {

			return nil, inventoryenums.Err(inventoryenums.ErrStockInsufficient)
		}
		if err := s.m.AddReservationTx(ctx, tx, inventorymodel.Reservation{ProjectID: projectID, StockID: row.ID, SourceType: req.SourceType, SourceRef: req.SourceRef, Quantity: delta, UpdateTime: now}); err != nil {
			return nil, err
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

// consumeReservationsTx 仅核销这一来源的预占。发包先用实发仓份额，不足再释放本单其他仓份额。
// 直接释放指定仓时不跨仓。所有行先分配后写入，旧库只有汇总而无归属的额度不能挪用。
func (s *Service) consumeReservationsTx(ctx context.Context, tx *gorm.DB, project, source, ref string, lines []inventorydto.ReserveStockLine, shipment bool) (*inventorydto.StockReserveResp, error) {
	rows, err := s.m.LockReservationsTx(ctx, tx, project, source, ref)
	if err != nil {
		return nil, err
	}
	used := make([]int, len(rows))
	if lines == nil {
		for i, row := range rows {
			used[i] = row.Quantity
		}
	}
	for _, line := range lines {
		sku := strings.ToUpper(strings.TrimSpace(line.SKUCode))
		wh := strings.TrimSpace(line.WarehouseID)
		need := line.Quantity
		if need <= 0 || sku == "" && line.VariantID == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
		}
		for pass := 0; pass < 2 && need > 0; pass++ {
			for i, row := range rows {
				if sku != "" && !strings.EqualFold(row.SKUCode, sku) || sku == "" && inventorymodel.PtrString(row.VariantID) != line.VariantID {
					continue
				}
				other := wh != "" && wh != row.WarehouseID
				if other != (pass == 1) || other && !shipment {
					continue
				}
				take := min(need, row.Quantity-used[i])
				used[i] += take
				need -= take
				if need == 0 {
					break
				}
			}
		}
		if need != 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrReserveUnderflow)
		}
	}
	now := time.Now().UTC()
	out := &inventorydto.StockReserveResp{ProjectID: project}
	for i, row := range rows {
		n := used[i]
		if n == 0 {
			continue
		}
		affected, err := s.m.ConsumeReservationTx(ctx, tx, row.Reservation, n, now)
		if err != nil {
			return nil, err
		}
		if affected != 1 {
			return nil, inventoryenums.Err(inventoryenums.ErrReserveUnderflow)
		}
		out.Lines = append(out.Lines, &inventorydto.StockReserveLineResp{
			StockID: row.StockID, WarehouseID: row.WarehouseID, WarehouseCode: row.WarehouseCode,
			VariantID: inventorymodel.PtrString(row.VariantID), SKUCode: row.SKUCode, Delta: -n,
			ReservedQuantity: row.Reserved - n, Quantity: row.OnHand, AvailableQuantity: availableOf(row.OnHand, row.Reserved-n),
		})
	}
	return out, nil
}
