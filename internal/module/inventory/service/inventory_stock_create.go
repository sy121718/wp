package inventoryservice

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	i18n "go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

func (s *Service) CreateStock(ctx context.Context, req *inventorydto.CreateStockReq) (res *inventorydto.StockResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	if req.Quantity < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
	}
	if req.Quantity > 0 && !req.TrackQuantity {

		return nil, inventoryenums.Err(inventoryenums.ErrStockUntrackedQuantity)
	}
	status := strings.TrimSpace(req.Status)
	if status != "" && status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
		return nil, inventoryenums.Err(inventoryenums.ErrStockStatusInvalid)
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > maxStockNameLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockNameTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockNameLimit, "max", strconv.Itoa(maxStockNameLen)))
	}
	barcode := strings.TrimSpace(req.Barcode)
	if len(barcode) > maxStockBarcodeLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockBarcodeTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockBarcodeLimit, "max", strconv.Itoa(maxStockBarcodeLen)))
	}
	remark := strings.TrimSpace(req.Remark)
	if len([]rune(remark)) > maxStockRemarkLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockRemarkTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockRemarkLimit, "max", strconv.Itoa(maxStockRemarkLen)))
	}
	imageURL := strings.TrimSpace(req.ImageURL)
	if len(imageURL) > maxStockImageURLLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrStockImageTooLong,
			i18n.ErrorDetail(inventoryenums.DetailStockImageLimit, "max", strconv.Itoa(maxStockImageURLLen)))
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	wh, err := s.resolveWarehouse(ctx, projectID, strings.TrimSpace(req.WarehouseID))
	if err != nil {
		return nil, err
	}
	skuCode, err := normalizeStockSKU(strings.TrimSpace(req.SKUCode), wh.Code)
	if err != nil {
		return nil, err
	}
	externalSKU, err := NormalizeExternalSKU(req.ExternalSKU)
	if err != nil {
		return nil, err
	}
	if err = s.assertExternalSKUProductScope(ctx, projectID, wh.ID, externalSKU, ""); err != nil {
		return nil, err
	}
	cost, err := normalizeExplicitCost(req.CostPrice)
	if err != nil {
		return nil, err
	}
	freight, err := normalizeFreight(req.FreightPrice)
	if err != nil {
		return nil, err
	}
	fx, err := normalizeFXRate(req.CostFXRate)
	if err != nil {
		return nil, err
	}
	exists, err := s.m.StockSKUCodeExists(ctx, projectID, wh.ID, skuCode, "")
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, inventoryenums.Err(inventoryenums.ErrWarehouseSKUCodeTaken)
	}
	costCurrency, baseCurrency := normalizeCostCurrencies(req.CostCurrency, req.CostBaseCurrency)
	now := time.Now().UTC()
	row := &inventorymodel.StockEntity{
		ID: uuid.NewString(), ProjectID: wh.ProjectID, WarehouseID: wh.ID,
		SKUCode: skuCode, ExternalSKU: externalSKU,
		TrackQuantity: req.TrackQuantity, Quantity: req.Quantity,
		CostPrice: cost,

		Name: name, ImageURL: imageURL, Barcode: barcode, Remark: remark,

		FreightPrice: freight, CostFXRate: fx,
		CostCurrency: costCurrency, CostBaseCurrency: baseCurrency,
		Status:   statusOf(req.Status),
		Metadata: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
	}
	if req.AlertThreshold < 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	row.AlertThreshold = req.AlertThreshold
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if cerr := s.m.CreateStockRowTx(ctx, tx, row); cerr != nil {
			return cerr
		}
		// 初始数量就是一次真实入库：必须留一条带操作人的流水，否则这批货从第一天起
		// 就「凭空存在」，日后对账找不到来源。
		if row.TrackQuantity && row.Quantity > 0 {
			if merr := s.recordInitialStockMovementTx(ctx, tx, row, req.OperatorID, req.OperatorName, now); merr != nil {
				return merr
			}
		}

		res = s.toStockResp(ctx, row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// recordInitialStockMovementTx 为「建仓 SKU 时就带的初始数量」写一条入库流水。
// 原因用内置 manual_adjust 之外的 purchase_in 不合适（这不是采购），
// 因此按实际语义写 manual_adjust 并把备注写清是初始建档。
func (s *Service) recordInitialStockMovementTx(ctx context.Context, tx *gorm.DB,
	row *inventorymodel.StockEntity, operatorID, operatorName string, now time.Time) error {
	reason, rerr := s.resolveReason(ctx, row.ProjectID, inventoryenums.ReasonManualAdjust, inventoryenums.DirectionAdjust)
	if rerr != nil {
		return rerr
	}
	reasonID := reason.ID
	stockID := row.ID
	remark := "建仓 SKU 时录入的初始数量"
	if r := strings.TrimSpace(row.Remark); r != "" {
		remark = remark + "：" + r
	}
	movement := &inventorymodel.MovementEntity{
		ID: utils.NewTimeOrderedID(), ProjectID: row.ProjectID, WarehouseID: row.WarehouseID,
		ProductID: row.ProductID, VariantID: row.VariantID, SKUCode: row.SKUCode,
		Direction: inventoryenums.DirectionAdjust, Quantity: row.Quantity, Delta: row.Quantity,
		QuantityBefore: 0, QuantityAfter: row.Quantity,
		ReasonID: &reasonID, ReasonCode: reason.Code, StockID: &stockID,
		StockName: row.Name, StockImageURL: row.ImageURL,
		SourceType: inventoryenums.MovementSourceInventoryPage, SourceRef: row.SKUCode,
		Remark: remark, OperatorID: operatorID, OperatorName: strings.TrimSpace(operatorName),
		AttachmentIDs: json.RawMessage("[]"),
		UnitCost:      row.CostPrice, BatchID: uuid.NewString(), CreatedAt: now,
	}
	return s.m.CreateMovementsTx(ctx, tx, []*inventorymodel.MovementEntity{movement})
}

func normalizeCostCurrencies(currency, base string) (out, baseOut string) {
	out = strings.ToUpper(strings.TrimSpace(currency))
	if out == "" {
		out = defaultCostCurrency
	}
	baseOut = strings.ToUpper(strings.TrimSpace(base))
	if baseOut == "" {
		baseOut = out
	}
	return out, baseOut
}

func statusOf(status string) string {
	if v := strings.TrimSpace(status); v != "" {
		return v
	}
	return inventoryenums.StatusActive
}

const defaultCostCurrency = "CNY"
