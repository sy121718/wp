package inventoryservice

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/facing"
	i18n "go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/money"
	"go_wp/pkg/web/bulkids"
)

const (
	maxStockNameLen     = 200
	maxStockBarcodeLen  = 64
	maxStockRemarkLen   = 500
	maxStockImageURLLen = 512
)

func (s *Service) UpdateStock(ctx context.Context, req *inventorydto.UpdateStockReq) (res *inventorydto.StockResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if status != "" && status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
		return nil, inventoryenums.Err(inventoryenums.ErrStockStatusInvalid)
	}
	remark := strings.TrimSpace(req.Remark)
	if len([]rune(remark)) > maxStockRemarkLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockRemarkTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockRemarkLimit, "max", strconv.Itoa(maxStockRemarkLen)))
	}
	freight, err := normalizeFreight(req.FreightPrice)
	if err != nil {
		return nil, err
	}
	var projectID string
	if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
		return nil, err
	}

	externalSKU, err := NormalizeExternalSKU(req.ExternalSKU)
	if err != nil {
		return nil, err
	}
	var out *inventorymodel.StockEntity
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		row, lerr := s.m.GetStockScopedTx(ctx, tx, req.ID, projectID)
		if lerr != nil {
			return mapStockNotFound(lerr)
		}
		if aerr := s.assertExternalSKUProductScope(ctx, projectID, row.WarehouseID, externalSKU,
			inventorymodel.PtrString(row.ProductID)); aerr != nil {
			return aerr
		}
		// 成本不可手改：只能走「成本重估单」；这里只维护仓维度的外部编码、备注、运费与状态。
		freightOut := freightPriceOr(row.FreightPrice, freight)
		patch := inventorymodel.StockPatch{
			ExternalSKU: &externalSKU, Remark: &remark, FreightPrice: freightOut,
		}
		if status != "" {
			patch.Status = &status
		}
		if uerr := s.m.UpdateStockFieldsTx(ctx, tx, req.ID, projectID, patch); uerr != nil {
			return uerr
		}
		// 名称 / 图片 / 条码与预警阈值属于 SKU 主档：编辑库存行时一并落库，
		// 否则「编辑里能填、列表里不变」。
		if kerr := s.upsertSKUMasterTx(ctx, tx, projectID, row.SKUCode, skuMasterWrite{
			Name:           strings.TrimSpace(req.Name),
			ImageURL:       strings.TrimSpace(req.ImageURL),
			Barcode:        strings.TrimSpace(req.Barcode),
			AlertThreshold: req.AlertThreshold,
		}); kerr != nil {
			return kerr
		}
		row2, gerr := s.m.GetStockScopedTx(ctx, tx, req.ID, projectID)
		if gerr != nil {
			return mapStockNotFound(gerr)
		}
		out = row2
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.toStockResp(ctx, out), nil
}

// BulkUpdateStockAlertThreshold 按选中仓库库存行对应的 SKU 批量更新低库存预警阈值。
func (s *Service) BulkUpdateStockAlertThreshold(ctx context.Context, req *inventorydto.BulkStockAlertThresholdReq) (int64, error) {
	if req == nil || req.AlertThreshold < 0 {
		return 0, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	ids, nerr := bulkids.Normalize(req.IDs)
	if nerr != nil {
		return 0, nerr
	}
	if len(ids) == 0 {
		return 0, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return 0, perr
	}
	var updated int64
	now := time.Now().UTC()
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		stocks, lerr := s.m.ListStocksByIDsTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return lerr
		}
		if len(stocks) != len(ids) {
			present := make(map[string]bool, len(stocks))
			for _, stock := range stocks {
				present[stock.ID] = true
			}
			var blocked []facing.BlockedItem
			for _, id := range ids {
				if !present[id] {
					blocked = append(blocked, facing.BlockedItem{ID: id, ReasonKey: inventoryenums.ErrStockNotFound})
				}
			}
			return facing.WithBlockedItems(inventoryenums.Err(inventoryenums.ErrStockNotFound), blocked)
		}
		seen := make(map[string]bool, len(stocks))
		codes := make([]string, 0, len(stocks))
		for _, st := range stocks {
			if st == nil {
				continue
			}
			c := strings.ToUpper(strings.TrimSpace(st.SKUCode))
			if c != "" && !seen[c] {
				seen[c] = true
				codes = append(codes, c)
			}
		}
		if len(codes) == 0 {
			return inventoryenums.Err(inventoryenums.ErrStockNotFound)
		}
		sort.Strings(codes)
		cnt, uerr := s.m.UpsertAlertThresholdBatchTx(ctx, tx, projectID, codes, req.AlertThreshold, now)
		if uerr != nil {
			return uerr
		}
		updated = cnt
		return nil
	})
	return updated, err
}

func (s *Service) UpdateStockStatus(ctx context.Context, req *inventorydto.UpdateStockStatusReq) (res *inventorydto.StockResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
		return nil, inventoryenums.Err(inventoryenums.ErrStockStatusInvalid)
	}
	var projectID string
	if projectID, err = s.resolveProjectID(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	var out *inventorymodel.StockEntity
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.m.UpdateStockFieldsTx(ctx, tx, req.ID, projectID,
			inventorymodel.StockPatch{Status: &status}); uerr != nil {
			return uerr
		}
		row, gerr := s.m.GetStockScopedTx(ctx, tx, req.ID, projectID)
		if gerr != nil {
			return mapStockNotFound(gerr)
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.toStockResp(ctx, out), nil
}

// ListWarehouseStockSummaries 按仓汇总当前库存，供库存概览页合并到仓库行。
func (s *Service) ListWarehouseStockSummaries(ctx context.Context,
	req *inventorydto.WarehouseStockSummaryReq) (list []*inventorydto.WarehouseStockSummaryResp, err error) {
	projectID := ""
	if req != nil {
		projectID = strings.TrimSpace(req.ProjectID)
	}
	if projectID, err = s.resolveProjectID(ctx, projectID); err != nil {
		return nil, err
	}
	rows, err := s.m.WarehouseStockSummaries(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list = make([]*inventorydto.WarehouseStockSummaryResp, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		list = append(list, &inventorydto.WarehouseStockSummaryResp{
			WarehouseID:       r.WarehouseID,
			SKUCount:          r.SKUCount,
			Quantity:          r.Quantity,
			ReservedQuantity:  r.ReservedQuantity,
			AvailableQuantity: r.AvailableQuantity,
			UnlimitedCount:    r.UnlimitedCount,
		})
	}
	return list, nil
}

func (s *Service) CountWarehouseSKUsByFilter(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (total int64, err error) {
	var projectID string
	if projectID, err = s.resolveProjectID(ctx, listWarehouseSKUProjectID(req)); err != nil {
		return 0, err
	}
	return s.m.CountWarehouseSKUs(ctx, inventorymodel.WarehouseSKUFilter{
		ProjectID:   projectID,
		WarehouseID: strings.TrimSpace(listWarehouseSKUWarehouseID(req)),
		Keyword:     strings.TrimSpace(listWarehouseSKUKeyword(req)),
		Status:      strings.TrimSpace(listWarehouseSKUStatus(req)),
	})
}

func normalizeFreight(p *float64) (*float64, error) {
	if p == nil {
		return nil, nil
	}
	if *p < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockFreightInvalid)
	}
	return p, nil
}

func normalizeFXRate(p *float64) (*float64, error) {
	if p == nil {
		return nil, nil
	}
	if *p <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockFXRateInvalid)
	}
	return p, nil
}

func freightPriceOr(current, next *float64) *float64 {
	if next == nil {
		return current
	}
	return next
}

const usageShownPerRow = 3

func (s *Service) ListStockSKURowsPage(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (*inventorydto.StockSKUPageResult, error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	page, size := warehouseSKUPageArgs(req)
	total, err := s.CountWarehouseSKUsByFilter(ctx, req)
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, size, total)
	if total == 0 {
		return &inventorydto.StockSKUPageResult{
			Rows:  []inventorydto.StockSKURowResp{},
			Total: 0,
			Page:  1,
			Limit: size,
		}, nil
	}
	scoped := *req
	scoped.Page, scoped.Size = page, size
	rows, err := s.ListStockSKURows(ctx, &scoped)
	if err != nil {
		return nil, err
	}
	return &inventorydto.StockSKUPageResult{
		Rows:  rows,
		Total: total,
		Page:  page,
		Limit: size,
	}, nil
}

func (s *Service) ListStockSKURows(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (rows []inventorydto.StockSKURowResp, err error) {
	var projectID string
	if projectID, err = s.resolveProjectID(ctx, listWarehouseSKUProjectID(req)); err != nil {
		return nil, err
	}
	scoped := inventorydto.ListWarehouseSKUReq{
		ProjectID:   projectID,
		WarehouseID: listWarehouseSKUWarehouseID(req),
		Keyword:     listWarehouseSKUKeyword(req),
		Status:      listWarehouseSKUStatus(req),
		Page:        req.Page,
		Size:        req.Size,
	}
	list, err := s.ListWarehouseSKUs(ctx, &scoped)
	if err != nil {
		return nil, err
	}
	out := make([]inventorydto.StockSKURowResp, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	stockIDs := make([]string, 0, len(list))
	for _, r := range list {
		if r != nil && r.ID != "" {
			stockIDs = append(stockIDs, r.ID)
		}
	}
	byStock, codes := s.usageOf(ctx, projectID, stockIDs)
	for _, r := range list {
		if r == nil {
			continue
		}
		row := inventorydto.StockSKURowResp{
			ID: r.ID, WarehouseID: r.WarehouseID,
			WarehouseName: r.WarehouseName, WarehouseCode: r.WarehouseCode, IsDefault: r.IsDefault,
			SKUCode: r.SKUCode, ExternalSKU: r.ExternalSKU, Barcode: r.Barcode,
			Name: r.Name, ImageURL: r.ImageURL,
			ReservedQuantity: r.ReservedQuantity, AvailableQuantity: r.AvailableQuantity,
			TrackQuantity:  r.TrackQuantity,
			CostText:       moneyTextOr(r.CostPrice),
			FreightText:    moneyTextOr(r.FreightPrice),
			CurrencyText:   currencyPairText(r.CostCurrency, r.CostBaseCurrency),
			FXText:         fxTextOf(r.CostFXRate, r.CostCurrency, r.CostBaseCurrency),
			FXMissing:      isFXMissing(r.CostFXRate, r.CostCurrency, r.CostBaseCurrency),
			Status:         r.Status,
			Remark:         r.Remark,
			AlertThreshold: r.AlertThreshold,
			UpdatedAt:      r.UpdatedAt,
		}

		if r.TrackQuantity {
			row.QuantityText = strconv.Itoa(r.Quantity)
		}
		ids := byStock[r.ID]
		row.VariantCount = len(ids)
		for i, id := range ids {
			if i >= usageShownPerRow {
				break
			}
			row.Variants = append(row.Variants, inventorydto.StockVariantUsage{
				VariantID: id, SKUCode: codes[id],
			})
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) usageOf(ctx context.Context, projectID string, stockIDs []string) (byStock map[string][]string, codes map[string]string) {
	byStock, codes = map[string][]string{}, map[string]string{}
	if projectID == "" || len(stockIDs) == 0 {
		return byStock, codes
	}
	// 阶段 D：按库存行自带 variant_id 线索列映射「哪条库存被哪些变体引用」。
	want := make(map[string]bool, len(stockIDs))
	for _, id := range stockIDs {
		want[id] = true
	}
	rows, lerr := s.m.ListStockRows(ctx, inventorymodel.StockFilter{ProjectID: projectID}, 0, 0)
	if lerr != nil {
		return byStock, codes
	}
	variantIDs := make([]string, 0)
	for _, r := range rows {
		if r == nil || !want[r.ID] || r.VariantID == "" {
			continue
		}
		byStock[r.ID] = append(byStock[r.ID], r.VariantID)
		variantIDs = append(variantIDs, r.VariantID)
	}
	if s.refs != nil && len(variantIDs) > 0 {
		if codeMap, cerr := s.refs.VariantSKUCodes(ctx, projectID, variantIDs); cerr == nil {
			codes = codeMap
		}
	}
	return byStock, codes
}

func moneyTextOr(v *float64) string { return money.FormatYuanOrDash(v) }

func currencyPairText(currency, base string) string {
	currency = strings.TrimSpace(currency)
	base = strings.TrimSpace(base)
	if currency == "" {
		return ""
	}
	if base == "" || strings.EqualFold(currency, base) {
		return currency
	}
	return currency + " → " + base
}

func fxTextOf(rate *float64, currency, base string) string {
	if rate != nil && *rate > 0 {
		return strconv.FormatFloat(*rate, 'f', -1, 64)
	}

	return ""
}

func isFXMissing(rate *float64, currency, base string) bool {
	if rate != nil && *rate > 0 {
		return false
	}
	currency = strings.TrimSpace(currency)
	base = strings.TrimSpace(base)
	if currency == "" || base == "" {
		return false
	}
	return !strings.EqualFold(currency, base)
}
