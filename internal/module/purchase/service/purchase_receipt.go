package purchaseservice

import (
	"context"
	"errors"
	"fmt"
	mediaenums "go_wp/internal/module/media/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

// SubmitReceipt 接收已通过绑定校验的整组收货行。空数量或零数量表示本批不收该行。
func (s *Service) SubmitReceipt(ctx context.Context, form *purchasedto.PurchaseReceiptFormReq, operatorID string) error {
	req, err := receiptRequest(form, operatorID)
	if err != nil {
		return err
	}
	_, err = s.RegisterReceipt(ctx, req)
	return err
}

func receiptRequest(form *purchasedto.PurchaseReceiptFormReq, operatorID string) (*purchasedto.RegisterReceiptReq, error) {
	if err := form.Validate(); err != nil {
		return nil, err
	}
	req := &purchasedto.RegisterReceiptReq{
		ProjectID: strings.TrimSpace(form.ProjectID), OrderID: strings.TrimSpace(form.OrderID),
		WarehouseID: strings.TrimSpace(form.WarehouseID), RequestID: strings.TrimSpace(form.RequestID),
		Remark: strings.TrimSpace(form.Remark), OperatorID: operatorID, AttachmentIDs: form.AttachmentIDs,
	}
	for i, id := range form.LineID {
		qty, _ := strconv.Atoi(strings.TrimSpace(form.Quantity[i]))
		if qty == 0 {
			continue
		}
		line := purchasedto.ReceiptLineReq{LineID: strings.TrimSpace(id), Quantity: qty}
		if raw := strings.TrimSpace(form.UnitPrice[i]); raw != "" {
			price, _ := strconv.ParseFloat(raw, 64)
			line.UnitPrice = &price
		}
		req.Lines = append(req.Lines, line)
	}
	return req, nil
}

// 采购入库：收货登记、生产入库、成本回写与收货记录查询。
func (s *Service) RegisterReceipt(ctx context.Context, req *purchasedto.RegisterReceiptReq) (res *purchasedto.ReceiptResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	requestID, err := normalizeRequestID(req.RequestID)
	if err != nil {
		return nil, err
	}

	replay, err := s.idempotentReceipt(ctx, projectID, requestID)
	if err != nil {
		return nil, err
	}
	if replay != nil {
		return s.receiptResp(ctx, replay, true)
	}
	if len(req.Lines) == 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrReceiptLinesRequired)
	}
	if len(req.Lines) > maxReceiptLines {
		return nil, purchaseenums.Err(purchaseenums.ErrStockLinesTooMany)
	}
	receivedAt, now := time.Now().UTC(), time.Now().UTC()
	if req.ReceivedAt != nil {
		receivedAt = req.ReceivedAt.Time().UTC()
	}
	ps, serr := s.purchaseSettingsOf(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	attachmentIDs, aerr := s.resolveReceiptAttachments(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if ps.RequireReceiptVoucher && len(attachmentIDs) == 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrAttachmentRequired)
	}

	var (
		receipt    *purchasemodel.ReceiptEntity
		items      []*purchasemodel.ReceiptItemEntity
		stockLines []inventorydto.StockChangeLineReq
	)
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {

		locked, lerr := s.m.LockPurchaseOrderTx(ctx, tx, strings.TrimSpace(req.OrderID), projectID)
		if lerr != nil {
			return mapPurchaseOrderNotFound(lerr)
		}
		if locked.ProjectID != projectID {
			return purchaseenums.Err(purchaseenums.ErrPurchaseOrderNotFound)
		}
		source, lerr := s.resolvePurchaseSource(ctx, projectID, locked.SourceID)
		if lerr != nil {
			return lerr
		}

		wantWarehouse := strings.TrimSpace(req.WarehouseID)
		if wantWarehouse == "" {
			wantWarehouse = locked.WarehouseID
		}
		wh, lerr := s.inventory.ResolveWarehouse(ctx, projectID, wantWarehouse)
		if lerr != nil {
			return lerr
		}
		lines, lerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if lerr != nil {
			return lerr
		}
		if len(lines) == 0 {
			return purchaseenums.Err(purchaseenums.ErrPurchaseLinesRequired)
		}
		// 收货时刻冻结汇率：单据币种 → 站点主币种；缺失直接报错，绝不按 1。
		orderCurrency := strings.ToUpper(strings.TrimSpace(locked.Currency))
		if orderCurrency == "" {
			orderCurrency = "CNY"
		}
		fxRate, fxID, _, fxErr := s.freezeFX(ctx, projectID, orderCurrency, 1)
		if fxErr != nil {
			return fxErr
		}
		byID := make(map[string]*purchasemodel.PurchaseLineEntity, len(lines))
		outstanding := false
		for _, line := range lines {
			byID[line.ID] = line
			if line.ReceivedQuantity < line.Quantity {
				outstanding = true
			}
		}
		if !outstanding {

			return purchaseenums.Err(purchaseenums.ErrReceiptOrderDone)
		}

		if locked.FrozenAt != nil || !purchaseenums.IsReceivableStatus(locked.Status) {
			return purchaseenums.Err(purchaseenums.ErrPurchaseStatusNotReceivable)
		}
		receiptID := uuid.NewString()
		seq, cerr := s.m.CountOrderReceiptsTx(ctx, tx, locked.ID, projectID)
		if cerr != nil {
			return cerr
		}
		items = make([]*purchasemodel.ReceiptItemEntity, 0, len(req.Lines))
		stockLines = make([]inventorydto.StockChangeLineReq, 0, len(req.Lines))
		seenLineIDs := make(map[string]struct{}, len(req.Lines))
		for _, row := range req.Lines {
			lineID := strings.TrimSpace(row.LineID)
			if _, exists := seenLineIDs[lineID]; exists {
				return purchaseenums.Err(purchaseenums.ErrReceiptLineDuplicate)
			}
			seenLineIDs[lineID] = struct{}{}
			line, ok := byID[lineID]
			if !ok {
				return purchaseenums.Err(purchaseenums.ErrPurchaseLineNotFound)
			}
			if row.Quantity <= 0 {
				return purchaseenums.Err(purchaseenums.ErrReceiptQuantityInvalid)
			}

			skuCode, nerr := normalizeStockSKU(line.SKUCode, wh.Code)
			if nerr != nil {
				return nerr
			}

			unitPrice := line.UnitPrice
			if row.UnitPrice != nil {
				if *row.UnitPrice <= 0 {
					return purchaseenums.Err(purchaseenums.ErrPurchasePriceInvalid)
				}
				unitPrice = *row.UnitPrice
			}

			affected, ierr := s.m.IncrPurchaseLineReceivedTx(ctx, tx, line.ID, row.Quantity, projectID, now)
			if ierr != nil {
				return ierr
			}
			if affected == 0 {
				return purchaseenums.Err(purchaseenums.ErrReceiptOverReceive)
			}
			receiptLineID := line.ID
			items = append(items, &purchasemodel.ReceiptItemEntity{
				ID: uuid.NewString(), ReceiptID: receiptID, ProjectID: projectID,
				LineID: &receiptLineID, SKUCode: skuCode, Quantity: row.Quantity, UnitPrice: unitPrice,
				FXRate: fxRate, FXRateID: fxID, CreatedAt: now,
			})

			lineCost := unitPrice
			stockLines = append(stockLines, inventorydto.StockChangeLineReq{
				SKUCode: skuCode, WarehouseID: wh.ID, Quantity: row.Quantity,
				CostPrice: &lineCost,
			})
		}

		applyLandedCosts(locked, lines, stockLines, items, fxRate)

		fresh, lerr := s.m.ListPurchaseLinesTx(ctx, tx, locked.ID, projectID)
		if lerr != nil {
			return lerr
		}
		status := statusAfterDerive(locked.Status, derivePurchaseStatus(fresh))
		receipt = &purchasemodel.ReceiptEntity{
			ID: receiptID, ProjectID: projectID,
			Code: fmt.Sprintf("%s-R%d", locked.Code, seq+1),
			Kind: purchaseenums.ReceiptKindPurchase, OrderID: &locked.ID,
			SourceID: source.ID, WarehouseID: wh.ID, RequestID: requestID,
			Status: purchaseenums.ReceiptStatusPending,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			ReceivedAt: receivedAt, Metadata: json.Or(nil, "{}"),
			AttachmentIDs: receiptAttachmentIDsJSON(attachmentIDs), CreatedAt: now,
		}
		if cerr := s.m.CreateReceiptTx(ctx, tx, receipt, items); cerr != nil {
			return cerr
		}
		if uerr := s.m.UpdatePurchaseOrderStatusTx(ctx, tx, locked.ID, status, projectID, now); uerr != nil {
			return uerr
		}
		// 所有订购行收齐 → 自动完结并冻结（冻结后只能走更正，不提供解冻）。
		if status == purchaseenums.PurchaseStatusReceived {
			if ferr := s.m.FreezePurchaseOrderTx(ctx, tx, locked.ID, projectID, now); ferr != nil {
				return ferr
			}
		}

		batchID, cerr := s.inventory.ChangeStockTxWithBatch(ctx, tx, &inventorydto.ChangeStockReq{
			ProjectID: projectID, Direction: purchaseenums.DirectionIn,
			ReasonCode: reasonCodePurchaseIn,
			SourceType: purchaseenums.MovementSourcePurchaseOrder, SourceRef: locked.Code,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			// 采购收货按移动加权平均合并成本：旧库存 + 新到货价加权，而不是直接覆盖。
			WeightedCost: true,
			Lines:        stockLines,
		})
		if cerr != nil {
			return cerr
		}

		// 同事务建批：若库存服务实现 BatchInventoryPort，为每条收货明细建入库批并回写 batch_id。
		if bp, ok := s.inventory.(inventorycontract.BatchInventoryPort); ok {
			batchReceivedAt := receipt.ReceivedAt
			if batchReceivedAt.IsZero() {
				batchReceivedAt = receipt.CreatedAt
			}
			for _, item := range items {
				unitFreight := 0.0
				if item.Quantity > 0 {
					unitFreight = item.AllocatedFee / float64(item.Quantity)
				}
				baseUnitCost := item.UnitPrice + unitFreight
				if item.BaseUnitCost != nil {
					baseUnitCost = *item.BaseUnitCost
				}
				createdBatch, berr := bp.CreateInboundBatchTx(ctx, tx, &inventorycontract.CreateInboundBatchReq{
					ProjectID:    projectID,
					WarehouseID:  wh.ID,
					SKUCode:      item.SKUCode,
					SourceType:   purchaseenums.ReceiptKindPurchase,
					SourceRef:    receipt.Code,
					ReceivedAt:   batchReceivedAt,
					Quantity:     item.Quantity,
					Currency:     orderCurrency,
					FXRate:       item.FXRate,
					UnitCost:     item.UnitPrice,
					UnitFreight:  unitFreight,
					BaseUnitCost: baseUnitCost,
					Remark:       receipt.Remark,
					OperatorID:   receipt.OperatorID,
					OperatorName: receipt.OperatorID,
				})
				if berr != nil {
					return berr
				}
				if createdBatch != nil && strings.TrimSpace(createdBatch.ID) != "" {
					bid := strings.TrimSpace(createdBatch.ID)
					item.BatchID = &bid
					if uerr := s.m.SetReceiptItemBatchTx(ctx, tx, item.ID, bid, projectID); uerr != nil {
						return uerr
					}
				}
			}
		}

		receipt.MovementBatchID = batchID
		receipt.Status = purchaseenums.ReceiptStatusPosted
		return s.m.SetReceiptMovementTx(ctx, tx, receipt.ID, batchID,
			purchaseenums.ReceiptStatusPosted, projectID)
	})
	if err != nil {

		if database.IsUniqueViolation(err) {
			if replay, rerr := s.idempotentReceipt(ctx, projectID, requestID); rerr == nil && replay != nil {
				return s.receiptResp(ctx, replay, true)
			}
		}
		return nil, err
	}

	return s.receiptResp(ctx, receipt, false)
}

// applyLandedCosts 把整单到岸成本（运费 / 税费 / 其他费）按整单订购总件数摊到本次到货与收货行。
// 只算进库存行成本与收货行冻结快照，不改入库单行的供货商成交单价。
func applyLandedCosts(locked *purchasemodel.PurchaseOrderEntity, lines []*purchasemodel.PurchaseLineEntity,
	stockLines []inventorydto.StockChangeLineReq, items []*purchasemodel.ReceiptItemEntity, fxRate *float64) {
	orderTotalQty := 0
	for _, line := range lines {
		orderTotalQty += line.Quantity
	}
	landedPerUnit := (locked.ShippingFee + locked.TaxFee + locked.OtherFee) / float64(max(orderTotalQty, 1))
	rate := 1.0
	if fxRate != nil {
		rate = *fxRate
	}
	for i := range stockLines {
		if stockLines[i].CostPrice == nil {
			continue
		}
		// 库存移动加权成本与收货行 BaseUnitCost 统一按冻结汇率折算为主币种单位成本。
		v := (*stockLines[i].CostPrice + landedPerUnit) * rate
		stockLines[i].CostPrice = &v
	}
	for i := range items {
		items[i].AllocatedFee = landedPerUnit * float64(items[i].Quantity)
		base := (items[i].UnitPrice + landedPerUnit) * rate
		items[i].BaseUnitCost = &base
	}
}

func (s *Service) RegisterProductionInbound(ctx context.Context, req *purchasedto.ProductionInboundReq) (res *purchasedto.ReceiptResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	requestID, err := normalizeRequestID(req.RequestID)
	if err != nil {
		return nil, err
	}
	replay, err := s.idempotentReceipt(ctx, projectID, requestID)
	if err != nil {
		return nil, err
	}
	if replay != nil {
		return s.receiptResp(ctx, replay, true)
	}
	variantID := strings.TrimSpace(req.VariantID)
	if variantID == "" {
		return nil, purchaseenums.Err(purchaseenums.ErrProductionVariantRequired)
	}
	if req.Quantity <= 0 {
		return nil, purchaseenums.Err(purchaseenums.ErrReceiptQuantityInvalid)
	}
	if req.UnitCost == nil || *req.UnitCost < 0 {

		return nil, purchaseenums.Err(purchaseenums.ErrProductionCostInvalid)
	}
	source, err := s.resolvePurchaseSource(ctx, projectID, req.SourceID)
	if err != nil {
		return nil, err
	}
	if source.Type != purchaseenums.SourceTypeInternal {

		return nil, purchaseenums.Err(purchaseenums.ErrProductionSourceNotInternal)
	}
	wh, err := s.inventory.ResolveWarehouse(ctx, projectID, req.WarehouseID)
	if err != nil {
		return nil, err
	}

	skuCode, err := normalizeStockSKU(req.SKUCode, wh.Code)
	if err != nil {
		return nil, err
	}
	receivedAt, now := time.Now().UTC(), time.Now().UTC()
	if req.ReceivedAt != nil {
		receivedAt = req.ReceivedAt.Time().UTC()
	}
	receiptID := uuid.NewString()
	code := productionReceiptCode(receiptID)
	receipt := &purchasemodel.ReceiptEntity{
		ID: receiptID, ProjectID: projectID, Code: code,
		Kind: purchaseenums.ReceiptKindProduction, OrderID: nil,
		SourceID: source.ID, WarehouseID: wh.ID, RequestID: requestID,
		Status: purchaseenums.ReceiptStatusPending,
		Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
		ReceivedAt: receivedAt, Metadata: json.Or(nil, "{}"),
		AttachmentIDs: receiptAttachmentIDsJSON(nil), CreatedAt: now,
	}
	item := &purchasemodel.ReceiptItemEntity{
		ID: uuid.NewString(), ReceiptID: receiptID, ProjectID: projectID, LineID: nil,
		SKUCode: skuCode, Quantity: req.Quantity,
		UnitPrice: *req.UnitCost, CreatedAt: now,
	}

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if cerr := s.m.CreateReceiptTx(ctx, tx, receipt, []*purchasemodel.ReceiptItemEntity{item}); cerr != nil {
			return cerr
		}
		batchID, cerr := s.inventory.ChangeStockTxWithBatch(ctx, tx, &inventorydto.ChangeStockReq{
			ProjectID: projectID, Direction: purchaseenums.DirectionIn,
			ReasonCode: reasonCodeProductionIn,
			SourceType: purchaseenums.MovementSourceProduction, SourceRef: code,
			Remark: strings.TrimSpace(req.Remark), OperatorID: strings.TrimSpace(req.OperatorID),
			WeightedCost: true,
			Lines: []inventorydto.StockChangeLineReq{{
				VariantID: variantID, ProductID: strings.TrimSpace(req.ProductID),
				SKUCode: skuCode, WarehouseID: wh.ID, Quantity: req.Quantity,

				CostPrice: req.UnitCost,
			}},
		})
		if cerr != nil {
			return cerr
		}
		receipt.MovementBatchID = batchID
		receipt.Status = purchaseenums.ReceiptStatusPosted
		return s.m.SetReceiptMovementTx(ctx, tx, receipt.ID, batchID,
			purchaseenums.ReceiptStatusPosted, projectID)
	}); err != nil {
		if database.IsUniqueViolation(err) {
			if replay, rerr := s.idempotentReceipt(ctx, projectID, requestID); rerr == nil && replay != nil {
				return s.receiptResp(ctx, replay, true)
			}
		}
		return nil, err
	}
	return s.receiptResp(ctx, receipt, false)
}

func (s *Service) ListPurchaseHistory(ctx context.Context, req *purchasedto.ListPurchaseHistoryReq) (list []*purchasedto.PurchaseHistoryResp, err error) {
	if req == nil {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	filter := purchasemodel.HistoryFilter{
		ProjectID: projectID,
		SKUCode:   strings.TrimSpace(req.SKUCode),
		VariantID: strings.TrimSpace(req.VariantID),
		SourceID:  strings.TrimSpace(req.SourceID),
		OrderID:   strings.TrimSpace(req.OrderID),
	}
	page, size := historyPageArgs(req.Page, req.Size)
	rows, err := s.m.ListHistoryRows(ctx, filter, size, pagination.PageOffset(page, size))
	if err != nil {
		return nil, err
	}
	names := s.warehouseNames(ctx, projectID)
	list = make([]*purchasedto.PurchaseHistoryResp, 0, len(rows))
	for _, r := range rows {
		orderID := ""
		if r.OrderID != nil {
			orderID = *r.OrderID
		}
		list = append(list, &purchasedto.PurchaseHistoryResp{
			ReceiptID: r.ReceiptID, ReceiptCode: r.ReceiptCode, Kind: r.Kind,
			OrderID: orderID, OrderCode: r.OrderCode,
			SourceID: r.SourceID, SourceName: r.SourceName, SourceType: r.SourceType,
			WarehouseID: r.WarehouseID, WarehouseName: names[r.WarehouseID],
			SKUCode:  r.SKUCode,
			Quantity: r.Quantity, UnitPrice: r.UnitPrice,
			MovementBatchID: r.MovementBatchID, Remark: r.Remark,
			OperatorID: r.OperatorID, ReceivedAt: utils.NewJSONTime(r.ReceivedAt),
		})
	}
	return list, nil
}

func (s *Service) idempotentReceipt(ctx context.Context, projectID, requestID string) (e *purchasemodel.ReceiptEntity, err error) {
	if requestID == "" {
		return nil, nil
	}
	got, gerr := s.m.FindReceiptByRequestID(ctx, projectID, requestID)
	if gerr == nil {
		return got, nil
	}
	if errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return nil, gerr
}

func (s *Service) receiptResp(ctx context.Context, e *purchasemodel.ReceiptEntity, idempotent bool) (res *purchasedto.ReceiptResp, err error) {
	items, err := s.m.ListReceiptItems(ctx, e.ID, e.ProjectID)
	if err != nil {
		return nil, err
	}
	resp := &purchasedto.ReceiptResp{
		ID: e.ID, Code: e.Code, Kind: e.Kind, SourceID: e.SourceID,
		WarehouseID: e.WarehouseID, Status: e.Status, MovementBatchID: e.MovementBatchID,
		Remark: e.Remark, OperatorID: e.OperatorID, ReceivedAt: utils.NewJSONTime(e.ReceivedAt),
		Idempotent: idempotent,
		Items:      make([]*purchasedto.ReceiptItemResp, 0, len(items)),
	}
	if e.OrderID != nil {
		resp.OrderID = *e.OrderID
		if order, oerr := s.m.GetPurchaseOrder(ctx, *e.OrderID, e.ProjectID); oerr == nil {
			resp.OrderCode = order.Code
		}
	}
	if source, serr := s.m.GetSource(ctx, e.SourceID, e.ProjectID); serr == nil {
		resp.SourceName = source.Name
	}
	if wh, werr := s.inventory.ResolveWarehouse(ctx, e.ProjectID, e.WarehouseID); werr == nil {
		resp.WarehouseName = wh.Name
	}
	for _, it := range items {
		lineID := ""
		if it.LineID != nil {
			lineID = *it.LineID
		}
		batchID := ""
		if it.BatchID != nil {
			batchID = *it.BatchID
		}
		resp.Items = append(resp.Items, &purchasedto.ReceiptItemResp{
			ID: it.ID, LineID: lineID, SKUCode: it.SKUCode, Quantity: it.Quantity,
			UnitPrice: it.UnitPrice, BatchID: batchID,
		})
	}
	resp.AttachmentIDs = decodeReceiptAttachmentIDs(e.AttachmentIDs)
	return resp, nil
}

func normalizeRequestID(raw string) (out string, err error) {
	out = strings.TrimSpace(raw)
	if out == "" {
		return "", nil
	}
	if len(out) > maxRequestIDLen {
		return "", purchaseenums.Err(purchaseenums.ErrReceiptRequestInvalid)
	}
	for _, r := range out {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' {
			continue
		}
		return "", purchaseenums.Err(purchaseenums.ErrReceiptRequestInvalid)
	}
	return out, nil
}

func productionReceiptCode(receiptID string) (code string) {
	short := strings.ToUpper(strings.ReplaceAll(receiptID, "-", ""))
	if len(short) > 8 {
		short = short[:8]
	}
	return "PROD-" + short
}

func historyPageArgs(page, size int) (outPage, outSize int) {
	outPage, outSize = 1, defaultHistoryPageSize
	if page > 0 {
		outPage = page
	}
	if size > 0 {
		outSize = size
		if outSize > maxHistoryPageSize {
			outSize = maxHistoryPageSize
		}
	}
	return outPage, outSize
}

func (s *Service) warehouseNames(ctx context.Context, projectID string) map[string]string {
	if s.inventory == nil || projectID == "" {
		return map[string]string{}
	}
	list, err := s.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(list))
	for _, wh := range list {
		if wh != nil {
			out[wh.ID] = wh.Name
		}
	}
	return out
}

// feeOrZero 把可选费用收成非负数值；负数按 0 处理（schema 同为 >= 0）。
func feeOrZero(v *float64) float64 {
	if v == nil || *v < 0 {
		return 0
	}
	return *v
}

// resolveReceiptAttachments 校验收货凭证：给了就必须在媒体库里真实存在。
// 工程设置决定是否必填，媒体库是全局资源。只对校验后的有效凭证集合判空。
func (s *Service) resolveReceiptAttachments(ctx context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return out, nil
	}
	if s.media == nil {
		return nil, missingDependencyError()
	}
	uids := make([]uint64, 0, len(out))
	for _, id := range out {
		uids = append(uids, uint64(id))
	}
	resolved, err := s.media.ListByIDs(ctx, uids)
	if err != nil {
		if facing.KeyOf(err) == mediaenums.ErrAttachmentNotFound {
			return nil, purchaseenums.Err(purchaseenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	found := make(map[int64]struct{}, len(resolved))
	for _, brief := range resolved {
		if brief != nil && brief.ID > 0 {
			found[int64(brief.ID)] = struct{}{}
		}
	}
	for _, id := range out {
		if _, ok := found[id]; !ok {
			return nil, purchaseenums.Err(purchaseenums.ErrAttachmentNotFound)
		}
	}
	return out, nil
}

func receiptAttachmentIDsJSON(ids []int64) json.RawMessage {
	raw, err := json.Marshal(ids)
	if err != nil {
		return json.RawMessage("[]")
	}
	return raw
}

// decodeReceiptAttachmentIDs 把回执的 JSONB 凭证数组读回 id 列表；坏值按空处理。
func decodeReceiptAttachmentIDs(raw json.RawMessage) []int64 {
	if len(raw) == 0 {
		return []int64{}
	}
	out := make([]int64, 0, 4)
	if err := json.Unmarshal(raw, &out); err != nil {
		return []int64{}
	}
	return out
}

// PurchaseDetailPage 聚合采购单详情页所需的业务事实：订单、动作可用性、三单对照。
// 控制器只做绑定与出口，页面数据的取数与判定归 service。
