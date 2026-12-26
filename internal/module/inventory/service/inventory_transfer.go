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
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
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
	return s.createTransfer(ctx, req, false)
}

func (s *Service) createTransfer(ctx context.Context, req *inventorydto.CreateTransferReq, dryRun bool) (res *inventorydto.TransferResp, err error) {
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

	requestAtts, err := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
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
		if dryRun {
			return nil
		}
		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(requestAtts))
		for i, att := range requestAtts {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				AttachmentID: att, UsageType: TransferAttachmentRequest, Sort: i, CreateTime: now,
			})
		}
		draft := &inventorymodel.TransferEntity{
			ID: transferID, ProjectID: projectID,
			FromWarehouseID: fromWh.ID, ToWarehouseID: toWarehouseID,
			Status: TransferStatusRequested, Remark: strings.TrimSpace(req.Remark),
			CreateBy: req.OperatorID, RequestID: requestID,

			RequestedBy: req.OperatorID, RequestedAt: &now,
			CreateTime: now, UpdateTime: now,
		}
		day := now.Truncate(24 * time.Hour)
		n, err := s.m.CountTransfersOnDayTx(ctx, tx, projectID, day, day.Add(24*time.Hour))
		if err != nil {
			return err
		}
		// 并发建单可取到相同起点，只有占号成功的请求才写明细。不同请求顺延，同请求返回原单。
		for seq := n + 1; ; seq++ {
			draft.TransferNo = fmt.Sprintf("TRF%s%06d", now.Format("20060102"), seq)
			inserted, err := s.m.TryCreateTransferTx(ctx, tx, draft)
			if err != nil {
				return err
			}
			if inserted {
				return s.m.CreateTransferDetailsTx(ctx, tx, draft, items, atts)
			}
			if requestID != "" {
				existing, err := s.m.FindTransferByRequestIDTx(ctx, tx, projectID, requestID)
				if err != nil {
					return err
				}
				if existing != nil {
					transferID = existing.ID
					return nil
				}
			}
			if seq-n >= 32 {
				return gorm.ErrDuplicatedKey
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if dryRun {
		return nil, nil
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

	settings, serr := s.GetInventorySettings(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	ids, aerr := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if settings.RequireTransferVoucher && len(ids) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if !transferActions(e.Status).CanShip {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		items, ierr := s.m.ListTransferItemsTx(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}

		e.ShippedBy = req.OperatorID
		if err := s.transferStockTx(ctx, tx, e, items, ids, inventoryenums.DirectionOut, req.OperatorName); err != nil {
			return err
		}
		e.Status = TransferStatusInTransit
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

func (s *Service) ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := s.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	settings, serr := s.GetInventorySettings(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	ids, aerr := s.resolveAttachmentIDs(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if settings.RequireTransferVoucher && len(ids) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	now := time.Now().UTC()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		e, lerr := s.m.LockTransferTx(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if !transferActions(e.Status).CanReceive {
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
		e.ReceivedBy = req.OperatorID
		if err := s.transferStockTx(ctx, tx, e, items, ids, inventoryenums.DirectionIn, req.OperatorName); err != nil {
			return err
		}
		e.Status = TransferStatusCompleted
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

// transferStockTx 按仓库和库存行的裸 SKU 调拨。变体只为新建目标行提供归属线索。
func (s *Service) transferStockTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, attachmentIDs []int64, direction, operatorName string) error {
	ctx = database.WithTxCtx(ctx, tx, e.ProjectID)
	whID, operatorID, reasonCode := e.FromWarehouseID, e.ShippedBy, "transfer_out"
	if direction == inventoryenums.DirectionIn {
		whID, operatorID, reasonCode = derefWarehouseID(e.ToWarehouseID), e.ReceivedBy, "transfer_in"
	}
	wh, err := s.resolveWarehouse(ctx, e.ProjectID, whID)
	if err != nil {
		return err
	}
	reason, err := s.resolveReason(ctx, e.ProjectID, reasonCode, direction)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(items))
	codes := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.StockID)
		codes = append(codes, strings.ToUpper(strings.TrimSpace(it.SKUCode)))
	}
	rows, err := s.m.TransferSourceStocksTx(ctx, tx, e.ProjectID, e.FromWarehouseID, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	skus, err := s.m.ListSKUsByCodes(ctx, e.ProjectID, codes)
	if err != nil {
		return err
	}
	changes := make([]changeItem, 0, len(items))
	for i, it := range items {
		src, code := byID[it.StockID], codes[i]
		if src == nil || code == "" || !strings.EqualFold(src.SKUCode, code) {
			return inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		if it.Quantity <= 0 {
			return inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		change := changeItem{
			key: stockKey{warehouseID: wh.ID, skuCode: code}, warehouse: wh, projectID: e.ProjectID,
			productID: inventorymodel.PtrString(src.ProductID), variantID: inventorymodel.PtrString(src.VariantID),
			skuCode: code, direction: direction, quantity: it.Quantity, reason: reason,
			sourceType: inventoryenums.MovementSourceTransfer, sourceRef: e.TransferNo,
			operatorID: strconv.FormatInt(operatorID, 10), operatorName: strings.TrimSpace(operatorName), attachmentIDs: attachmentIDs,
		}
		if sku := skus[code]; sku != nil {
			change.skuName, change.skuImage = sku.Name, sku.ImageURL
		}
		if direction == inventoryenums.DirectionOut {
			change.expectedStockID = it.StockID
		} else {
			change.cost = src.CostPrice
		}
		changes = append(changes, change)
	}
	_, err = s.applyStockChangesTx(ctx, tx, e.ProjectID, changes, nil, stockPolicyExplicit, true)
	return err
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
	if !transferActions(e.Status).CanReview {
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
		if !transferActions(e.Status).CanReview {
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

	if !transferActions(e.Status).CanCancel {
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
	pg := pagination.NewPage(total, page, size)
	page = pg.Page
	if total == 0 {
		return &inventorydto.TransferPageResp{
			Pagination: pg,
			List:       []*inventorydto.TransferRowResp{},
			Total:      0,
			Page:       1,
			Limit:      size,
		}, nil
	}
	scoped := *req
	scoped.Page, scoped.Size = page, size
	list, err := s.ListTransfers(ctx, &scoped)
	if err != nil {
		return nil, err
	}
	return &inventorydto.TransferPageResp{
		Pagination: pg,
		List:       list,
		Total:      total,
		Page:       page,
		Limit:      size,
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
		Actions: transferActions(e.Status),
		ID:      e.ID, TransferNo: e.TransferNo, Status: e.Status,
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

func (s *Service) resolveAttachmentIDs(ctx context.Context, ids []int64) ([]int64, error) {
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
		return nil, errors.New("库存凭证校验缺少媒体服务")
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

func transferActions(status string) inventorydto.TransferActions {
	return inventorydto.TransferActions{
		CanReview:  status == TransferStatusRequested,
		CanCancel:  status == TransferStatusRequested || status == TransferStatusPending,
		CanShip:    status == TransferStatusPending,
		CanReceive: status == TransferStatusInTransit,
	}
}

func toTransferRowResp(r *inventorymodel.TransferListRow) *inventorydto.TransferRowResp {
	if r == nil {
		return nil
	}
	out := &inventorydto.TransferRowResp{
		Actions: transferActions(r.Status),
		ID:      r.ID, TransferNo: r.TransferNo, Status: r.Status,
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
