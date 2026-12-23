package inventoryservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/utils"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web/bulkids"
)

const (
	TransferStatusRequested = "requested"
	TransferStatusPending   = "pending"
	TransferStatusInTransit = "in_transit"
	TransferStatusCompleted = "completed"
	TransferStatusRejected  = "rejected"
	TransferStatusCancelled = "cancelled"
)

const maxTransferRejectReasonLen = 500

const (
	defaultTransferStockOptionLimit = 200
	maxTransferStockOptionLimit     = 500
)

const (
	TransferAttachmentRequest = "request"
	TransferAttachmentShip    = "ship"
	TransferAttachmentReceive = "receive"
)

func (s *Service) CreateTransfer(ctx context.Context, req *inventorydto.CreateTransferReq) (res *inventorydto.TransferResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	requestID := strings.TrimSpace(req.RequestID)
	if existing, ferr := s.m.FindTransferByRequestID(ctx, projectID, requestID); ferr != nil {
		return nil, ferr
	} else if existing != nil {
		return s.transferResp(ctx, projectID, existing.ID)
	}
	fromWh, err := s.resolveWarehouse(ctx, projectID, req.FromWarehouseID)
	if err != nil {
		return nil, err
	}
	// 目标仓发起时可不预设：签收时再定（谁收货谁选仓，比申请时拍脑袋更准）。
	// 若申请时就给了，仍要校验它存在、启用且不是源仓本身。
	var toWarehouseID *string
	if toID := strings.TrimSpace(req.ToWarehouseID); toID != "" {
		toWh, werr := s.resolveWarehouse(ctx, projectID, toID)
		if werr != nil {
			return nil, werr
		}
		if fromWh.ID == toWh.ID {
			return nil, inventoryenums.Err(inventoryenums.ErrTransferSameWarehouse)
		}
		toWarehouseID = &toWh.ID
	}
	if len(req.Lines) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrTransferLinesRequired)
	}

	requestAtts, err := s.resolveAttachmentIDs(ctx, projectID, req.AttachmentIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	transferID := uuid.NewString()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		items, ierr := s.transferItemsTx(ctx, tx, projectID, fromWh, transferID, req.Lines)
		if ierr != nil {
			return ierr
		}
		no, nerr := s.nextTransferNoTx(ctx, tx, projectID, now)
		if nerr != nil {
			return nerr
		}
		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(requestAtts))
		for i, att := range requestAtts {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				AttachmentID: att, UsageType: TransferAttachmentRequest, Sort: i, CreateTime: now,
			})
		}
		return s.m.CreateTransferTx(ctx, tx, &inventorymodel.TransferEntity{
			ID: transferID, ProjectID: projectID, TransferNo: no,
			FromWarehouseID: fromWh.ID, ToWarehouseID: toWarehouseID,
			Status: TransferStatusRequested, Remark: strings.TrimSpace(req.Remark),
			CreateBy: req.OperatorID, RequestID: requestID,

			RequestedBy: req.OperatorID, RequestedAt: &now,
			CreateTime: now, UpdateTime: now,
		}, items, atts)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, transferID)
}

func (s *Service) transferItemsTx(ctx context.Context, tx *gorm.DB, projectID string,
	fromWh *inventorymodel.WarehouseEntity, transferID string,
	lines []inventorydto.TransferLineReq) (items []*inventorymodel.TransferItemEntity, err error) {
	if len(lines) > maxBatchLines {
		return nil, inventoryenums.Err(inventoryenums.ErrStockLinesTooMany)
	}

	rows, err := s.m.ListStocksByWarehouseTx(ctx, tx, projectID, fromWh.ID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	items = make([]*inventorymodel.TransferItemEntity, 0, len(lines))
	seen := make(map[string]bool, len(lines))

	wanted := make(map[string]int, len(lines))
	order := make([]string, 0, len(lines))
	for _, line := range lines {
		sid := strings.TrimSpace(line.StockID)
		if sid == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
		}
		if line.Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		if _, ok := wanted[sid]; !ok {
			order = append(order, sid)
		}
		wanted[sid] += line.Quantity
		seen[sid] = true
	}
	for _, sid := range order {
		row, ok := byID[sid]
		if !ok {

			return nil, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		want := wanted[sid]
		if availableOf(row.Quantity, row.ReservedQuantity) < want {
			return nil, inventoryenums.Err(inventoryenums.ErrStockNotEnough)
		}
		items = append(items, &inventorymodel.TransferItemEntity{
			TransferID: transferID, StockID: row.ID,
			VariantID: row.VariantID, SKUCode: row.SKUCode, Quantity: want,
		})
	}
	_ = seen
	return items, nil
}

func (s *Service) ShipTransfer(ctx context.Context, req *inventorydto.TransferShipReq) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}

	settings, _ := s.GetInventorySettings(ctx, projectID)
	if (settings == nil || settings.RequireTransferVoucher) && len(req.AttachmentIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	ids, aerr := s.resolveAttachmentIDs(ctx, projectID, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if e.Status != TransferStatusPending {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		items, ierr := s.m.ListTransferItemsTx(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}

		lines := make([]inventorydto.StockChangeLineReq, 0, len(items))
		for _, it := range items {
			var variantID string
			if it.VariantID != nil {
				variantID = *it.VariantID
			}
			lines = append(lines, inventorydto.StockChangeLineReq{
				WarehouseID: e.FromWarehouseID,
				VariantID:   variantID,
				SKUCode:     it.SKUCode,
				Quantity:    it.Quantity,
			})
		}

		if lerr := s.transferOutTx(ctx, tx, e, items, lines, strings.TrimSpace(req.OperatorName)); lerr != nil {
			return lerr
		}
		if e, uerr := s.m.GetTransferTx(ctx, tx, projectID, e.ID); uerr == nil {
			_ = e
		}
		e.Status = TransferStatusInTransit
		e.ShippedBy = req.OperatorID
		e.ShippedAt = &now
		e.UpdateTime = now
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		if uerr := s.m.UpdateTransferTx(ctx, tx, e); uerr != nil {
			return uerr
		}

		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(ids))
		for i, att := range ids {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				TransferID: e.ID, AttachmentID: att,
				UsageType: TransferAttachmentShip, Sort: i, CreateTime: now,
			})
		}
		return s.m.CreateTransferAttachmentsTx(ctx, tx, projectID, atts)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, req.ID)
}

func (s *Service) transferOutTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, lines []inventorydto.StockChangeLineReq, operatorName string) error {

	srcRows, serr := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, e.FromWarehouseID)
	if serr != nil {
		return serr
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(srcRows))
	for _, r := range srcRows {
		byID[r.ID] = r
	}
	claimed := make([]inventorymodel.TransferItemEntity, 0, len(items))
	for _, it := range items {
		if it.VariantID != nil && strings.TrimSpace(*it.VariantID) != "" {
			claimed = append(claimed, *it)
			continue
		}

		if err := s.deductUnclaimedStockTx(ctx, tx, e.ProjectID, it.StockID, it.Quantity); err != nil {
			return err
		}
	}
	if len(claimed) == 0 {
		return nil
	}
	claimLines := make([]inventorydto.StockChangeLineReq, 0, len(claimed))
	for _, it := range claimed {
		var variantID, productID string
		if it.VariantID != nil {
			variantID = *it.VariantID
		}
		if src := byID[it.StockID]; src != nil {
			productID = inventorymodel.PtrString(src.ProductID)
		}
		claimLines = append(claimLines, inventorydto.StockChangeLineReq{
			WarehouseID: e.FromWarehouseID, VariantID: variantID, ProductID: productID,
			SKUCode: it.SKUCode, Quantity: it.Quantity,
		})
	}
	return s.DeductStockTx(ctx, tx, &inventorydto.DeductStockReq{
		ProjectID: e.ProjectID, ReasonCode: "transfer_out",
		SourceType: "transfer", SourceRef: e.TransferNo,
		Remark:       "调拨出库 → " + derefWarehouseID(e.ToWarehouseID),
		OperatorID:   strconv.FormatInt(e.ShippedBy, 10),
		OperatorName: operatorName,
		Lines:        claimLines,
	})
}

func (s *Service) deductUnclaimedStockTx(ctx context.Context, tx *gorm.DB, projectID, stockID string, quantity int) error {
	affected, err := s.m.DeductUnclaimedStockTx(ctx, tx, projectID, stockID, quantity, time.Now().UTC())
	if err != nil {
		return err
	}
	if affected == 0 {
		return inventoryenums.Err(inventoryenums.ErrStockNotEnough)
	}
	return nil
}

func (s *Service) ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	settings, _ := s.GetInventorySettings(ctx, projectID)
	if (settings == nil || settings.RequireTransferVoucher) && len(req.AttachmentIDs) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	ids, aerr := s.resolveAttachmentIDs(ctx, projectID, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if e.Status != TransferStatusInTransit {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		// 签收人定目标仓：发起时没定、或审批时改过，都以签收这次为准。
		// 目标仓没定就收货，等于货落地却没处入账，必须在写库存之前拦住。
		toID := strings.TrimSpace(req.ToWarehouseID)
		if toID == "" && e.ToWarehouseID != nil {
			toID = *e.ToWarehouseID
		}
		if toID == "" {
			return inventoryenums.Err(inventoryenums.ErrTransferToWarehouseRequired)
		}
		toWh, werr := s.resolveWarehouse(ctx, projectID, toID)
		if werr != nil {
			return werr
		}
		if toWh.ID == e.FromWarehouseID {
			return inventoryenums.Err(inventoryenums.ErrTransferSameWarehouse)
		}
		e.ToWarehouseID = &toWh.ID
		items, ierr := s.m.ListTransferItemsTx(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}
		if lerr := s.transferInTx(ctx, tx, e, items, ids, strings.TrimSpace(req.OperatorName)); lerr != nil {
			return lerr
		}
		e.Status = TransferStatusCompleted
		e.ReceivedBy = req.OperatorID
		e.ReceivedAt = &now
		e.UpdateTime = now
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		if uerr := s.m.UpdateTransferTx(ctx, tx, e); uerr != nil {
			return uerr
		}
		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(ids))
		for i, att := range ids {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				TransferID: e.ID, AttachmentID: att,
				UsageType: TransferAttachmentReceive, Sort: i, CreateTime: now,
			})
		}
		return s.m.CreateTransferAttachmentsTx(ctx, tx, projectID, atts)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, req.ID)
}

func (s *Service) transferInTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, attachmentIDs []int64, operatorName string) error {
	toWarehouseID := derefWarehouseID(e.ToWarehouseID)
	if toWarehouseID == "" {
		return inventoryenums.Err(inventoryenums.ErrTransferToWarehouseRequired)
	}
	rows, err := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, toWarehouseID)
	if err != nil {
		return err
	}

	srcRows, serr := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, e.FromWarehouseID)
	if serr != nil {
		return serr
	}

	type key struct{ variant, sku string }
	byKey := make(map[key]*inventorymodel.StockEntity, len(rows))
	for _, r := range rows {
		v := ""
		if r.VariantID != nil {
			v = *r.VariantID
		}
		byKey[key{variant: v, sku: r.SKUCode}] = r
	}
	now := time.Now().UTC()
	toCreate := make([]*inventorymodel.StockEntity, 0, len(items))
	toIncrease := make(map[string]int, len(items))
	for _, it := range items {
		v := ""
		if it.VariantID != nil {
			v = *it.VariantID
		}
		existing, ok := byKey[key{variant: v, sku: it.SKUCode}]
		if ok {
			toIncrease[existing.ID] += it.Quantity
			continue
		}

		toCreate = append(toCreate, &inventorymodel.StockEntity{
			ID: uuid.NewString(), ProjectID: e.ProjectID, WarehouseID: toWarehouseID,

			ProductID: srcProductID(srcRows, it.StockID), VariantID: it.VariantID,
			SKUCode: it.SKUCode, TrackQuantity: true, Quantity: it.Quantity,
			Metadata: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
		})
	}
	for _, row := range toCreate {
		if cerr := s.m.CreateStockRowTx(ctx, tx, row); cerr != nil {
			return cerr
		}
	}
	for stockID, qty := range toIncrease {
		if aerr := s.m.IncreaseStockQuantityTx(ctx, tx, stockID, qty, now); aerr != nil {
			return aerr
		}
	}
	// 成本合并 + 流水：源仓出库单位成本随调拨带到目标仓，按移动加权平均合并。
	// 流水必须留痕（入库记正、出库记负），否则这次移库在账上不存在。
	return s.recordTransferMovementsTx(ctx, tx, e, items, attachmentIDs, operatorName, now)
}

// recordTransferMovementsTx 为调拨签收补写源仓出库与目标仓入库流水，
// 并把源仓成本按移动加权平均合并进目标仓库存行。
func (s *Service) recordTransferMovementsTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, attachmentIDs []int64, operatorName string, now time.Time) error {
	toWarehouseID := derefWarehouseID(e.ToWarehouseID)
	srcRows, serr := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, e.FromWarehouseID)
	if serr != nil {
		return serr
	}
	dstRows, derr := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, toWarehouseID)
	if derr != nil {
		return derr
	}
	srcByID := make(map[string]*inventorymodel.StockEntity, len(srcRows))
	for _, r := range srcRows {
		srcByID[r.ID] = r
	}
	dstByKey := make(map[string]*inventorymodel.StockEntity, len(dstRows))
	for _, r := range dstRows {
		dstByKey[r.SKUCode] = r
	}
	skuNames, skuImages := s.skuNameIndex(ctx, e.ProjectID)
	movements := make([]*inventorymodel.MovementEntity, 0, len(items)*2)
	batchID := uuid.NewString()
	for _, it := range items {
		src := srcByID[it.StockID]
		if src == nil {
			continue
		}
		unitCost := src.CostPrice
		// 目标仓成本按移动加权平均合并：（旧在库 × 旧成本 + 本次数量 × 源成本）/（旧 + 本次）。
		// 注意：dstRows 是在 IncreaseStockQuantityTx / CreateStockRowTx 之后读取的，
		// dst.Quantity 已经包含了本次调入数量 it.Quantity，因此旧在库量必须先减回 it.Quantity。
		if dst := dstByKey[it.SKUCode]; dst != nil && unitCost != nil && src.CostPrice != nil {
			oldQty := dst.Quantity - it.Quantity
			if oldQty < 0 {
				oldQty = 0
			}
			if merged := weightedAvgCost(oldQty, dst.CostPrice, it.Quantity, *src.CostPrice); merged != nil {
				if uerr := s.m.UpdateStockCostTx(ctx, tx, dst.ID, *merged, now); uerr != nil {
					return uerr
				}
			}
		}
		// 源仓出库流水在发货（ShipTransfer）时已按 transfer_out 记过一条；
		// 签收这里只补目标仓入库，重复记会让源仓账上出两次。
		// 目标仓入库流水（正）
		if dst := dstByKey[it.SKUCode]; dst != nil {
			movements = append(movements, &inventorymodel.MovementEntity{
				ID: utils.NewTimeOrderedID(), ProjectID: e.ProjectID, WarehouseID: toWarehouseID,
				VariantID: it.VariantID, SKUCode: it.SKUCode,
				Direction: "in", Quantity: it.Quantity, Delta: it.Quantity,
				QuantityBefore: dst.Quantity - it.Quantity, QuantityAfter: dst.Quantity,
				StockID: &dst.ID, StockName: skuNames[it.SKUCode], StockImageURL: skuImages[it.SKUCode],
				ReasonCode: "transfer_in", SourceType: inventoryenums.MovementSourceTransfer, SourceRef: e.TransferNo,
				OperatorID: strconv.FormatInt(e.ReceivedBy, 10), OperatorName: operatorName,
				BatchID: batchID, CreatedAt: now,
				UnitCost: unitCost, TotalCost: costOf(unitCost, it.Quantity),
				AttachmentIDs: attachmentIDsJSON(attachmentIDs),
			})
		}
	}
	if len(movements) == 0 {
		return nil
	}
	return s.m.CreateMovementsTx(ctx, tx, movements)
}

// weightedAvgCost 计算移动加权平均成本；旧数量 <= 0 或旧成本为空时直接取本次成本。
func weightedAvgCost(oldQty int, oldCost *float64, addQty int, addCost float64) *float64 {
	if addQty <= 0 {
		return nil
	}
	if oldQty <= 0 || oldCost == nil {
		v := addCost
		return &v
	}
	v := (*oldCost*float64(oldQty) + addCost*float64(addQty)) / float64(oldQty+addQty)
	return &v
}

// costOf 计算流水金额；成本为空时返回 nil（尚未核算）。
func costOf(unitCost *float64, qty int) *float64 {
	if unitCost == nil {
		return nil
	}
	v := *unitCost * float64(qty)
	return &v
}

func srcProductID(rows []*inventorymodel.StockEntity, stockID string) *string {
	for _, r := range rows {
		if r.ID == stockID {
			return r.ProductID
		}
	}
	return nil
}

func (s *Service) ApproveTransfer(ctx context.Context, req *inventorydto.TransferApproveReq) (
	res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.approveTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID), req, now)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, req.ID)
}

func (s *Service) approveTransferTx(ctx context.Context, tx *gorm.DB, projectID, id string, req *inventorydto.TransferApproveReq, now time.Time) error {
	e, lerr := s.m.LockTransferTx(ctx, tx, projectID, id)
	if lerr != nil {
		return mapTransferNotFound(lerr)
	}
	if e.Status != TransferStatusRequested {
		return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
	}
	items, ierr := s.m.ListTransferItemsTx(ctx, tx, projectID, e.ID)
	if ierr != nil {
		return ierr
	}
	if lerr := s.assertTransferAvailableTx(ctx, tx, e, items); lerr != nil {
		return lerr
	}
	currentTo := ""
	if e.ToWarehouseID != nil {
		currentTo = *e.ToWarehouseID
	}
	if toID := strings.TrimSpace(req.ToWarehouseID); toID != "" && toID != currentTo {
		toWh, werr := s.resolveWarehouse(ctx, projectID, toID)
		if werr != nil {
			return werr
		}
		if toWh.ID == e.FromWarehouseID {
			return inventoryenums.Err(inventoryenums.ErrTransferSameWarehouse)
		}
		e.ToWarehouseID = &toWh.ID
	}
	e.Status = TransferStatusPending
	e.ApprovedBy = req.OperatorID
	e.ApprovedName = strings.TrimSpace(req.OperatorName)
	e.ApprovedAt = &now
	e.UpdateTime = now
	if note := strings.TrimSpace(req.Remark); note != "" {
		e.Remark = orJoinRemark(e.Remark, note)
	}
	return s.m.UpdateTransferTx(ctx, tx, e)
}

func (s *Service) RejectTransfer(ctx context.Context, req *inventorydto.TransferRejectReq) (
	res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrTransferRejectReasonRequired)
	}
	if len([]rune(reason)) > maxTransferRejectReasonLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrTransferRejectReasonTooLong,
			"最多 "+strconv.Itoa(maxTransferRejectReasonLen)+" 个字符")
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if e.Status != TransferStatusRequested {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		e.Status = TransferStatusRejected
		e.RejectedBy = req.OperatorID
		e.RejectedName = strings.TrimSpace(req.OperatorName)
		e.RejectedAt = &now
		e.RejectedReason = reason
		e.UpdateTime = now
		return s.m.UpdateTransferTx(ctx, tx, e)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, req.ID)
}

func (s *Service) assertTransferAvailableTx(ctx context.Context, tx *gorm.DB,
	e *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity) error {
	rows, err := s.m.ListStocksByWarehouseTx(ctx, tx, e.ProjectID, e.FromWarehouseID)
	if err != nil {
		return err
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	for _, it := range items {
		row, ok := byID[it.StockID]
		if !ok {

			return inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		if availableOf(row.Quantity, row.ReservedQuantity) < it.Quantity {
			return inventoryenums.Err(inventoryenums.ErrStockNotEnough)
		}
	}
	return nil
}

func (s *Service) CancelTransfer(ctx context.Context, req *inventorydto.TransferCancelReq) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.cancelTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID), req, now)
	})
	if err != nil {
		return nil, err
	}
	return s.transferResp(ctx, projectID, req.ID)
}

func (s *Service) cancelTransferTx(ctx context.Context, tx *gorm.DB, projectID, id string, req *inventorydto.TransferCancelReq, now time.Time) error {
	e, lerr := s.m.LockTransferTx(ctx, tx, projectID, id)
	if lerr != nil {
		return mapTransferNotFound(lerr)
	}

	if e.Status != TransferStatusPending && e.Status != TransferStatusRequested {
		return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
	}
	e.Status = TransferStatusCancelled
	e.UpdateTime = now
	if note := strings.TrimSpace(req.Remark); note != "" {
		e.Remark = orJoinRemark(e.Remark, note)
	}
	return s.m.UpdateTransferTx(ctx, tx, e)
}

// BulkApproveTransfers 批量审核调拨单，任一单失败即回滚整批。
func (s *Service) BulkApproveTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) error {
	return s.runBulkTransfers(ctx, req, func(tx *gorm.DB, id, projectID string, now time.Time) error {
		return s.approveTransferTx(ctx, tx, projectID, id, &inventorydto.TransferApproveReq{
			OperatorID: req.OperatorID, OperatorName: req.OperatorName,
		}, now)
	})
}

// BulkCancelTransfers 批量取消调拨单，任一单失败即回滚整批。
func (s *Service) BulkCancelTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) error {
	return s.runBulkTransfers(ctx, req, func(tx *gorm.DB, id, projectID string, now time.Time) error {
		return s.cancelTransferTx(ctx, tx, projectID, id, &inventorydto.TransferCancelReq{}, now)
	})
}

func (s *Service) runBulkTransfers(ctx context.Context, req *inventorydto.TransferBulkReq, fn func(*gorm.DB, string, string, time.Time) error) error {
	if req == nil {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	ids, err := bulkids.Normalize(req.IDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	for i, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil {
			key := inventoryenums.ErrInvalidParam
			return facing.WithBlockedItems(inventoryenums.Err(key), []facing.BlockedItem{{ID: id, ReasonKey: key}})
		}
		ids[i] = parsed.String()
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	sort.Strings(ids)
	ids = slices.Compact(ids)
	now := time.Now().UTC()
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		for _, id := range ids {
			if err := fn(tx, id, projectID, now); err != nil {
				if fact, ok := facing.FactOf(err); ok && fact.Business {
					return facing.WithBlockedItems(err, []facing.BlockedItem{{ID: id, ReasonKey: fact.Key}})
				}
				return err
			}
		}
		return nil
	})
}

func (s *Service) ListTransferStockOptions(ctx context.Context, req *inventorydto.TransferStockOptionReq) (
	list []*inventorydto.TransferStockOptionResp, err error) {
	if req == nil || strings.TrimSpace(req.WarehouseID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	if _, werr := s.resolveWarehouse(ctx, projectID, req.WarehouseID); werr != nil {
		return nil, werr
	}
	rows, err := s.m.ListStocksByWarehouse(ctx, projectID, req.WarehouseID)
	if err != nil {
		return nil, err
	}
	keyword := strings.ToLower(strings.TrimSpace(req.Keyword))
	limit := transferStockOptionLimit(req.Limit)
	skuNames, _ := s.skuNameIndex(ctx, projectID)
	list = make([]*inventorydto.TransferStockOptionResp, 0, len(rows))
	for _, r := range rows {
		available := availableOf(r.Quantity, r.ReservedQuantity)
		if available <= 0 {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(r.SKUCode), keyword) {
			continue
		}
		variantID := ""
		if r.VariantID != nil {
			variantID = *r.VariantID
		}
		list = append(list, &inventorydto.TransferStockOptionResp{
			StockID: r.ID, SKUCode: r.SKUCode, VariantID: variantID,
			Name:     skuNames[r.SKUCode],
			Quantity: r.Quantity, ReservedQuantity: r.ReservedQuantity,
			AvailableQuantity: available,
		})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].AvailableQuantity != list[j].AvailableQuantity {
			return list[i].AvailableQuantity > list[j].AvailableQuantity
		}
		return list[i].SKUCode < list[j].SKUCode
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

func transferStockOptionLimit(limit int) int {
	if limit <= 0 {
		return defaultTransferStockOptionLimit
	}
	if limit > maxTransferStockOptionLimit {
		return maxTransferStockOptionLimit
	}
	return limit
}

func (s *Service) ListTransfers(ctx context.Context, req *inventorydto.ListTransferReq) (
	list []*inventorydto.TransferRowResp, err error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	page, size := transferPageArgs(req.Page, req.Size)
	rows, err := s.m.ListTransfers(ctx, inventorymodel.TransferListFilter{
		ProjectID: projectID,
		Status:    strings.TrimSpace(req.Status),
		Statuses:  utils.MergeTrimmed(req.Status, req.Statuses),
		Keyword:   strings.TrimSpace(req.Keyword),
	}, size, pagination.PageOffset(page, size))
	if err != nil {
		return nil, err
	}
	list = make([]*inventorydto.TransferRowResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toTransferRowResp(r))
	}
	return list, nil
}

func (s *Service) CountTransfers(ctx context.Context, req *inventorydto.ListTransferReq) (n int64, err error) {
	if req == nil {
		return 0, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return 0, perr
	}
	return s.m.CountTransfers(ctx, inventorymodel.TransferListFilter{
		ProjectID: projectID,
		Status:    strings.TrimSpace(req.Status),
		Statuses:  utils.MergeTrimmed(req.Status, req.Statuses),
		Keyword:   strings.TrimSpace(req.Keyword),
	})
}

func (s *Service) ListTransfersPage(ctx context.Context, req *inventorydto.ListTransferReq) (*inventorydto.TransferPageResp, error) {
	if req == nil {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	page, size := transferPageArgs(req.Page, req.Size)
	total, err := s.CountTransfers(ctx, req)
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, size, total)
	if total == 0 {
		return &inventorydto.TransferPageResp{
			List:  []*inventorydto.TransferRowResp{},
			Total: 0,
			Page:  1,
			Limit: size,
		}, nil
	}
	scoped := *req
	scoped.Page, scoped.Size = page, size
	list, err := s.ListTransfers(ctx, &scoped)
	if err != nil {
		return nil, err
	}
	return &inventorydto.TransferPageResp{
		List:  list,
		Total: total,
		Page:  page,
		Limit: size,
	}, nil
}

func (s *Service) GetTransfer(ctx context.Context, req *inventorydto.GetTransferReq) (
	res *inventorydto.TransferDetailResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	e, gerr := s.m.GetTransfer(ctx, strings.TrimSpace(req.ID), projectID)
	if gerr != nil {
		return nil, mapTransferNotFound(gerr)
	}
	base, err := s.transferResp(ctx, projectID, e.ID)
	if err != nil {
		return nil, err
	}
	detail := &inventorydto.TransferDetailResp{Transfer: base}
	for _, att := range base.Attachments {
		switch att.UsageType {
		case TransferAttachmentRequest:
			detail.RequestAttachments = append(detail.RequestAttachments, att)
		case TransferAttachmentShip:
			detail.ShipAttachments = append(detail.ShipAttachments, att)
		case TransferAttachmentReceive:
			detail.ReceiveAttachments = append(detail.ReceiveAttachments, att)
		}
	}
	return detail, nil
}

func (s *Service) transferResp(ctx context.Context, projectID, id string) (
	res *inventorydto.TransferResp, err error) {
	e, gerr := s.m.GetTransfer(ctx, id, projectID)
	if gerr != nil {
		return nil, mapTransferNotFound(gerr)
	}
	items, ierr := s.m.ListTransferItems(ctx, projectID, id)
	if ierr != nil {
		return nil, ierr
	}
	atts, aerr := s.m.ListTransferAttachments(ctx, projectID, id)
	if aerr != nil {
		return nil, aerr
	}
	row := &inventorydto.TransferRowResp{
		ID: e.ID, TransferNo: e.TransferNo, Status: e.Status,
		Remark:          e.Remark,
		FromWarehouseID: e.FromWarehouseID, ToWarehouseID: derefWarehouseID(e.ToWarehouseID),
		CreateTime: e.CreateTime.Format(time.RFC3339),
	}

	if wh, werr := s.resolveWarehouse(ctx, projectID, e.FromWarehouseID); werr == nil {
		row.FromCode, row.FromName = wh.Code, wh.Name
	}
	if toID := derefWarehouseID(e.ToWarehouseID); toID != "" {
		if wh, werr := s.resolveWarehouse(ctx, projectID, toID); werr == nil {
			row.ToCode, row.ToName = wh.Code, wh.Name
		}
	}
	if e.ShippedAt != nil {
		row.ShippedAt = e.ShippedAt.Format(time.RFC3339)
	}
	if e.ReceivedAt != nil {
		row.ReceivedAt = e.ReceivedAt.Format(time.RFC3339)
	}
	res = &inventorydto.TransferResp{
		TransferRowResp: *row,
		CreateBy:        e.CreateBy, ShippedBy: e.ShippedBy, ReceivedBy: e.ReceivedBy,
		RequestedBy: e.RequestedBy, ApprovedBy: e.ApprovedBy,
		ApprovedName: e.ApprovedName,
		RejectedBy:   e.RejectedBy, RejectedName: e.RejectedName,
		RejectedReason: e.RejectedReason,
	}
	if e.RequestedAt != nil {
		row.RequestedAt = e.RequestedAt.Format(time.RFC3339)
		res.RequestedAt = row.RequestedAt
	}
	if e.ApprovedAt != nil {
		row.ApprovedAt = e.ApprovedAt.Format(time.RFC3339)
		res.ApprovedAt = row.ApprovedAt
	}
	if e.RejectedAt != nil {
		row.RejectedAt = e.RejectedAt.Format(time.RFC3339)
		res.RejectedAt = row.RejectedAt
	}
	total := 0
	for _, it := range items {
		variantID := ""
		if it.VariantID != nil {
			variantID = *it.VariantID
		}
		res.Items = append(res.Items, &inventorydto.TransferItemResp{
			ID: it.ID, StockID: it.StockID, VariantID: variantID,
			SKUCode: it.SKUCode, Quantity: it.Quantity,
		})
		total += it.Quantity
	}
	res.ItemCount = len(res.Items)
	res.TotalQuantity = total
	byAttID := make(map[int64]*mediadto.AttachmentResp, len(atts))
	if s.media != nil && len(atts) > 0 {
		attIDs := make([]uint64, 0, len(atts))
		for _, att := range atts {
			if att.AttachmentID > 0 {
				attIDs = append(attIDs, uint64(att.AttachmentID))
			}
		}
		if len(attIDs) > 0 {
			if resolved, aerr := s.media.ListByIDs(ctx, attIDs); aerr == nil {
				for _, brief := range resolved {
					if brief != nil {
						byAttID[int64(brief.ID)] = brief
					}
				}
			}
		}
	}
	for _, att := range atts {
		brief := &inventorydto.TransferAttachmentResp{
			AttachmentID: att.AttachmentID, UsageType: att.UsageType,
		}
		if got := byAttID[att.AttachmentID]; got != nil {
			brief.FileName, brief.FileSize = got.FileName, got.FileSize
			brief.MimeType, brief.URL = got.MimeType, got.URL
		}
		res.Attachments = append(res.Attachments, brief)
	}
	return res, nil
}

func (s *Service) resolveAttachmentIDs(ctx context.Context, _ string, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if s.media == nil || len(out) == 0 {
		return out, nil
	}
	uids := make([]uint64, 0, len(out))
	for _, id := range out {
		uids = append(uids, uint64(id))
	}
	resolved, err := s.media.ListByIDs(ctx, uids)
	if err != nil {
		if strings.Contains(err.Error(), inventoryenums.ErrAttachmentNotFound) {
			return nil, inventoryenums.Err(inventoryenums.ErrAttachmentNotFound)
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
			return nil, inventoryenums.Err(inventoryenums.ErrAttachmentNotFound)
		}
	}
	return out, nil
}

func (s *Service) nextTransferNoTx(ctx context.Context, tx *gorm.DB, projectID string, now time.Time) (string, error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	n, err := s.m.CountTransfersOnDayTx(ctx, tx, projectID, dayStart, dayStart.Add(24*time.Hour))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("TRF%s%06d", now.Format("20060102"), n+1), nil
}

func transferPageArgs(page, size int) (outPage, outSize int) {
	outPage, outSize = 1, defaultPageSize
	if page > 0 {
		outPage = page
	}
	if size > 0 {
		outSize = size
	}
	if outSize > maxPageSize {
		outSize = maxPageSize
	}
	return outPage, outSize
}

func toTransferRowResp(r *inventorymodel.TransferListRow) *inventorydto.TransferRowResp {
	if r == nil {
		return nil
	}
	out := &inventorydto.TransferRowResp{
		ID: r.ID, TransferNo: r.TransferNo, Status: r.Status,
		Remark:          r.Remark,
		FromWarehouseID: r.FromWarehouseID, FromCode: r.FromCode, FromName: r.FromName,
		ToWarehouseID: derefWarehouseID(r.ToWarehouseID), ToCode: r.ToCode, ToName: r.ToName,
		ItemCount: r.ItemCount, TotalQuantity: r.TotalQuantity,
		CreateTime: r.CreateTime.Format(time.RFC3339),
	}
	if r.ShippedAt != nil {
		out.ShippedAt = r.ShippedAt.Format(time.RFC3339)
	}
	if r.ReceivedAt != nil {
		out.ReceivedAt = r.ReceivedAt.Format(time.RFC3339)
	}
	if r.RequestedAt != nil {
		out.RequestedAt = r.RequestedAt.Format(time.RFC3339)
	}
	if r.ApprovedAt != nil {
		out.ApprovedAt = r.ApprovedAt.Format(time.RFC3339)
	}
	if r.RejectedAt != nil {
		out.RejectedAt = r.RejectedAt.Format(time.RFC3339)
	}
	out.RejectedReason = r.RejectedReason
	out.ApprovedName = r.ApprovedName
	out.RejectedName = r.RejectedName
	return out
}

func orJoinRemark(existing, extra string) string {
	if strings.TrimSpace(existing) == "" {
		return extra
	}
	return existing + "；" + extra
}

// derefWarehouseID 取目标仓 id：未定目标仓时为空串，读取方据此判「还没定」。
func derefWarehouseID(id *string) string {
	if id == nil {
		return ""
	}
	return strings.TrimSpace(*id)
}

func mapTransferNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return inventoryenums.Err(inventoryenums.ErrTransferNotFound)
	}
	return err
}

var _ inventorycontract.TransferService = (*Service)(nil)
