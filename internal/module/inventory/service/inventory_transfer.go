package inventoryservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/pkg/utils"
	"math"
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
	TransferStatusReturned  = "returned"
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
			ShippingCurrency: "CNY",
			CreateBy:         req.OperatorID, RequestID: requestID,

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

// transferReceiveOutcome 是调拨签收入库后的目标库存行与源单位成本映射。
type transferReceiveOutcome struct {
	targetStockBySKU map[string]string
	sourceCostBySKU  map[string]float64
}

// transferTxOps 抽象调拨发运/签收/在途退回的事务原语，便于单测注入内存状态验证原子性与批次联动。
type transferTxOps struct {
	resolveProjectID     func(ctx context.Context, projectID string) (string, error)
	requireVoucher       func(ctx context.Context, projectID string) (bool, error)
	resolveAttachments   func(ctx context.Context, ids []int64) ([]int64, error)
	resolveWarehouse     func(ctx context.Context, projectID, warehouseID string) (*inventorymodel.WarehouseEntity, error)
	runTx                func(ctx context.Context, fn func(tx *gorm.DB) error) error
	lockTransfer         func(ctx context.Context, tx *gorm.DB, projectID, id string) (*inventorymodel.TransferEntity, error)
	listItems            func(ctx context.Context, tx *gorm.DB, projectID, transferID string) ([]*inventorymodel.TransferItemEntity, error)
	updateItemReceipt    func(ctx context.Context, tx *gorm.DB, projectID string, itemID int64, receivedQty, discrepancyQty int, discrepancyReason string) error
	shipStock            func(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, attachmentIDs []int64, operatorName string) error
	receiveStock         func(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, receivedByItem map[int64]int, unitFreight float64, attachmentIDs []int64, operatorName string) (*transferReceiveOutcome, error)
	returnStock          func(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, reason, operatorName string) (map[string]float64, error)
	updateTransfer       func(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity) error
	createAttachments    func(ctx context.Context, tx *gorm.DB, projectID string, rows []*inventorymodel.TransferAttachmentEntity) error
	loadResp             func(ctx context.Context, projectID, id string) (*inventorydto.TransferResp, error)
	createInboundBatchTx func(ctx context.Context, tx *gorm.DB, req *inventorydto.CreateInboundBatchReq) (*inventorydto.InventoryBatchItemResp, error)
	deductBatchTx        func(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductBatchReq) (*inventorydto.DeductBatchResult, error)
	returnToBatchTx      func(ctx context.Context, tx *gorm.DB, req *inventorydto.ReturnToBatchReq) (*inventorydto.DeductBatchResult, error)
}

func (s *Service) defaultTransferOps() transferTxOps {
	return transferTxOps{
		createInboundBatchTx: s.CreateInboundBatchTx, deductBatchTx: s.DeductBatchTx, returnToBatchTx: s.ReturnToBatchTx,
		resolveProjectID: s.resolveProjectID,
		requireVoucher: func(ctx context.Context, projectID string) (bool, error) {
			settings, err := s.GetInventorySettings(ctx, projectID)
			if err != nil {
				return false, err
			}
			return settings.RequireTransferVoucher, nil
		},
		resolveAttachments: s.resolveAttachmentIDs,
		resolveWarehouse:   s.resolveWarehouse,
		runTx:              s.m.Transaction,
		lockTransfer:       s.m.LockTransferTx,
		listItems:          s.m.ListTransferItemsTx,
		updateItemReceipt:  s.m.UpdateTransferItemReceiptTx,
		shipStock: func(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, attachmentIDs []int64, operatorName string) error {
			return s.transferStockTx(ctx, tx, e, items, attachmentIDs, inventoryenums.DirectionOut, operatorName)
		},
		receiveStock:      s.transferReceiveStockTx,
		returnStock:       s.transferReturnStockTx,
		updateTransfer:    s.m.UpdateTransferTx,
		createAttachments: s.m.CreateTransferAttachmentsTx,
		loadResp:          s.transferResp,
	}

}

func parseTransferShippingCost(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, inventoryenums.Err(inventoryenums.ErrStockFreightInvalid)
	}
	return math.Round(v*100) / 100, nil
}

func normalizeTransferCurrency(raw string) string {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if c == "" {
		return "CNY"
	}
	return c
}

type transferReceiptPlan struct {
	receivedByItem map[int64]int
	discrepByItem  map[int64]int
	reasonByItem   map[int64]string
	totalReceived  int
}

func buildTransferReceiptPlan(items []*inventorymodel.TransferItemEntity, req *inventorydto.TransferReceiveReq) (*transferReceiptPlan, error) {
	plan := &transferReceiptPlan{
		receivedByItem: make(map[int64]int, len(items)),
		discrepByItem:  make(map[int64]int, len(items)),
		reasonByItem:   make(map[int64]string, len(items)),
	}
	rawQtyByItem := make(map[int64]string, len(items))
	rawReasonByItem := make(map[int64]string, len(items))
	if len(req.ItemIDs) > 0 {
		for i, id := range req.ItemIDs {
			if i < len(req.ReceivedQuantities) {
				rawQtyByItem[id] = req.ReceivedQuantities[i]
			}
			if i < len(req.DiscrepancyReasons) {
				rawReasonByItem[id] = req.DiscrepancyReasons[i]
			}
		}
	} else if len(req.ReceivedQuantities) > 0 || len(req.DiscrepancyReasons) > 0 {
		for i, it := range items {
			if i < len(req.ReceivedQuantities) {
				rawQtyByItem[it.ID] = req.ReceivedQuantities[i]
			}
			if i < len(req.DiscrepancyReasons) {
				rawReasonByItem[it.ID] = req.DiscrepancyReasons[i]
			}
		}
	}
	for _, it := range items {
		received := it.Quantity
		if raw, ok := rawQtyByItem[it.ID]; ok && strings.TrimSpace(raw) != "" {
			parsed, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || parsed < 0 || parsed > it.Quantity {
				return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
			}
			received = parsed
		}
		discrepancy := it.Quantity - received
		reason := strings.TrimSpace(rawReasonByItem[it.ID])
		if discrepancy > 0 && reason == "" {
			return nil, inventoryenums.Err(inventoryenums.ErrStockRemarkRequired)
		}
		if len([]rune(reason)) > maxTransferRejectReasonLen {
			return nil, inventoryenums.ErrDetail(inventoryenums.ErrTransferRejectReasonTooLong,
				"最多 "+strconv.Itoa(maxTransferRejectReasonLen)+" 个字符")
		}
		plan.receivedByItem[it.ID] = received
		plan.discrepByItem[it.ID] = discrepancy
		plan.reasonByItem[it.ID] = reason
		plan.totalReceived += received
	}
	return plan, nil
}

func (s *Service) ShipTransfer(ctx context.Context, req *inventorydto.TransferShipReq) (res *inventorydto.TransferResp, err error) {
	return s.shipTransferWithOps(ctx, req, s.defaultTransferOps())
}

func (s *Service) shipTransferWithOps(ctx context.Context, req *inventorydto.TransferShipReq, ops transferTxOps) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	shippingCost, ferr := parseTransferShippingCost(req.ShippingCost)
	if ferr != nil {
		return nil, ferr
	}
	shippingCurrency := normalizeTransferCurrency(req.ShippingCurrency)
	projectID, perr := ops.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	needVoucher, serr := ops.requireVoucher(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	ids, aerr := ops.resolveAttachments(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if needVoucher && len(ids) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	now := time.Now().UTC()
	err = ops.runTx(ctx, func(tx *gorm.DB) error {
		e, lerr := ops.lockTransfer(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if !transferActions(e.Status).CanShip {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		items, ierr := ops.listItems(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}

		e.ShippedBy = req.OperatorID
		e.ShippingCurrency = shippingCurrency
		e.ShippingCost = shippingCost
		if err := ops.shipStock(ctx, tx, e, items, ids, req.OperatorName); err != nil {
			return err
		}
		if ops.deductBatchTx != nil {
			for _, it := range items {
				code := strings.ToUpper(strings.TrimSpace(it.SKUCode))
				if _, berr := ops.deductBatchTx(ctx, tx, &inventorycontract.DeductBatchReq{
					ProjectID:    e.ProjectID,
					WarehouseID:  e.FromWarehouseID,
					SKUCode:      code,
					ActionType:   "transfer_out",
					RefType:      "transfer",
					RefID:        e.ID,
					RefItemID:    strconv.FormatInt(it.ID, 10),
					Quantity:     it.Quantity,
					Remark:       strings.TrimSpace(req.Remark),
					OperatorID:   strconv.FormatInt(req.OperatorID, 10),
					OperatorName: strings.TrimSpace(req.OperatorName),
				}); berr != nil {
					return berr
				}
			}
		}
		e.Status = TransferStatusInTransit
		e.ShippedAt = &now
		e.UpdateTime = now
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		if uerr := ops.updateTransfer(ctx, tx, e); uerr != nil {
			return uerr
		}

		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(ids))
		for i, att := range ids {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				TransferID: e.ID, AttachmentID: att,
				UsageType: TransferAttachmentShip, Sort: i, CreateTime: now,
			})
		}
		return ops.createAttachments(ctx, tx, projectID, atts)
	})
	if err != nil {
		return nil, err
	}
	return ops.loadResp(ctx, projectID, req.ID)
}

func (s *Service) ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (res *inventorydto.TransferResp, err error) {
	return s.receiveTransferWithOps(ctx, req, s.defaultTransferOps())
}

func (s *Service) receiveTransferWithOps(ctx context.Context, req *inventorydto.TransferReceiveReq, ops transferTxOps) (res *inventorydto.TransferResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, perr := ops.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	needVoucher, serr := ops.requireVoucher(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	ids, aerr := ops.resolveAttachments(ctx, req.AttachmentIDs)
	if aerr != nil {
		return nil, aerr
	}
	if needVoucher && len(ids) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrAttachmentRequired)
	}
	now := time.Now().UTC()
	err = ops.runTx(ctx, func(tx *gorm.DB) error {
		e, lerr := ops.lockTransfer(ctx, tx, projectID, strings.TrimSpace(req.ID))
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
		toWh, werr := ops.resolveWarehouse(ctx, projectID, toID)
		if werr != nil {
			return werr
		}
		if toWh.ID == e.FromWarehouseID {
			return inventoryenums.Err(inventoryenums.ErrTransferSameWarehouse)
		}
		e.ToWarehouseID = &toWh.ID
		items, ierr := ops.listItems(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}
		plan, perr := buildTransferReceiptPlan(items, req)
		if perr != nil {
			return perr
		}
		for _, it := range items {
			recQty := plan.receivedByItem[it.ID]
			discQty := plan.discrepByItem[it.ID]
			discReason := plan.reasonByItem[it.ID]
			it.ReceivedQuantity = recQty
			it.DiscrepancyQuantity = discQty
			it.DiscrepancyReason = discReason
			if uerr := ops.updateItemReceipt(ctx, tx, projectID, it.ID, recQty, discQty, discReason); uerr != nil {
				return uerr
			}
		}
		e.ReceivedBy = req.OperatorID
		unitFreight := 0.0
		if plan.totalReceived > 0 && e.ShippingCost > 0 {
			unitFreight = math.Round((e.ShippingCost/float64(plan.totalReceived))*10000) / 10000
		}
		if plan.totalReceived > 0 {
			outcome, rerr := ops.receiveStock(ctx, tx, e, items, plan.receivedByItem, unitFreight, ids, req.OperatorName)
			if rerr != nil {
				return rerr
			}
			if ops.createInboundBatchTx != nil {
				curr := normalizeTransferCurrency(e.ShippingCurrency)
				for _, it := range items {
					recQty := plan.receivedByItem[it.ID]
					if recQty <= 0 {
						continue
					}
					code := strings.ToUpper(strings.TrimSpace(it.SKUCode))
					var targetStockID string
					var unitCost float64
					if outcome != nil {
						targetStockID = outcome.targetStockBySKU[code]
						unitCost = outcome.sourceCostBySKU[code]
					}
					baseUnitCost := math.Round((unitCost+unitFreight)*10000) / 10000
					if _, berr := ops.createInboundBatchTx(ctx, tx, &inventorycontract.CreateInboundBatchReq{
						ProjectID:    e.ProjectID,
						WarehouseID:  toWh.ID,
						StockID:      targetStockID,
						SKUCode:      code,
						SourceType:   "transfer",
						SourceRef:    e.TransferNo,
						ReceivedAt:   now,
						Quantity:     recQty,
						Currency:     curr,
						UnitCost:     unitCost,
						UnitFreight:  unitFreight,
						BaseUnitCost: baseUnitCost,
						Remark:       strings.TrimSpace(req.Remark),
						OperatorID:   strconv.FormatInt(req.OperatorID, 10),
						OperatorName: strings.TrimSpace(req.OperatorName),
					}); berr != nil {
						return berr
					}
				}
			}
		}
		e.Status = TransferStatusCompleted
		e.ReceivedAt = &now
		e.UpdateTime = now
		if note := strings.TrimSpace(req.Remark); note != "" {
			e.Remark = orJoinRemark(e.Remark, note)
		}
		if uerr := ops.updateTransfer(ctx, tx, e); uerr != nil {
			return uerr
		}
		atts := make([]*inventorymodel.TransferAttachmentEntity, 0, len(ids))
		for i, att := range ids {
			atts = append(atts, &inventorymodel.TransferAttachmentEntity{
				TransferID: e.ID, AttachmentID: att,
				UsageType: TransferAttachmentReceive, Sort: i, CreateTime: now,
			})
		}
		return ops.createAttachments(ctx, tx, projectID, atts)
	})
	if err != nil {
		return nil, err
	}
	return ops.loadResp(ctx, projectID, req.ID)
}

// ReturnTransfer 允许在途调拨单异常退回源仓：全量加回源仓在库并还原源仓原批次余量。
func (s *Service) ReturnTransfer(ctx context.Context, req *inventorydto.TransferReturnReq) (*inventorydto.TransferResp, error) {
	return s.returnTransferWithOps(ctx, req, s.defaultTransferOps())
}

func (s *Service) returnTransferWithOps(ctx context.Context, req *inventorydto.TransferReturnReq, ops transferTxOps) (*inventorydto.TransferResp, error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, inventoryenums.Err(inventoryenums.ErrStockRemarkRequired)
	}
	if len([]rune(reason)) > maxTransferRejectReasonLen {
		return nil, inventoryenums.ErrDetail(inventoryenums.ErrTransferRejectReasonTooLong,
			"最多 "+strconv.Itoa(maxTransferRejectReasonLen)+" 个字符")
	}
	projectID, perr := ops.resolveProjectID(ctx, req.ProjectID)
	if perr != nil {
		return nil, perr
	}
	now := time.Now().UTC()
	err := ops.runTx(ctx, func(tx *gorm.DB) error {
		e, lerr := ops.lockTransfer(ctx, tx, projectID, strings.TrimSpace(req.ID))
		if lerr != nil {
			return mapTransferNotFound(lerr)
		}
		if e.Status != TransferStatusInTransit {
			return inventoryenums.Err(inventoryenums.ErrTransferStatusInvalid)
		}
		items, ierr := ops.listItems(ctx, tx, projectID, e.ID)
		if ierr != nil {
			return ierr
		}
		e.ReturnedBy = req.OperatorID
		e.ReturnedAt = &now
		e.ReturnedReason = reason
		srcCosts, rerr := ops.returnStock(ctx, tx, e, items, reason, req.OperatorName)
		if rerr != nil {
			return rerr
		}
		if ops.returnToBatchTx != nil {
			for _, it := range items {
				code := strings.ToUpper(strings.TrimSpace(it.SKUCode))
				if _, berr := ops.returnToBatchTx(ctx, tx, &inventorycontract.ReturnToBatchReq{
					ProjectID:    e.ProjectID,
					WarehouseID:  e.FromWarehouseID,
					StockID:      it.StockID,
					SKUCode:      code,
					SourceRef:    e.TransferNo,
					RefType:      "transfer",
					RefID:        e.ID,
					RefItemID:    strconv.FormatInt(it.ID, 10),
					Quantity:     it.Quantity,
					FallbackCost: srcCosts[code],
					Remark:       reason,
					OperatorID:   strconv.FormatInt(req.OperatorID, 10),
					OperatorName: strings.TrimSpace(req.OperatorName),
				}); berr != nil {
					return berr
				}
			}
		}
		e.Status = TransferStatusReturned
		e.UpdateTime = now
		return ops.updateTransfer(ctx, tx, e)
	})
	if err != nil {
		return nil, err
	}
	return ops.loadResp(ctx, projectID, req.ID)
}

// transferReceiveStockTx 按实际签收量向目标仓入库，并均摊调拨运费至目标仓成本。
func (s *Service) transferReceiveStockTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, receivedByItem map[int64]int, unitFreight float64,
	attachmentIDs []int64, operatorName string) (*transferReceiveOutcome, error) {
	ctx = database.WithTxCtx(ctx, tx, e.ProjectID)
	wh, err := s.resolveWarehouse(ctx, e.ProjectID, derefWarehouseID(e.ToWarehouseID))
	if err != nil {
		return nil, err
	}
	reason, err := s.resolveReason(ctx, e.ProjectID, "transfer_in", inventoryenums.DirectionIn)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	codes := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.StockID)
		codes = append(codes, strings.ToUpper(strings.TrimSpace(it.SKUCode)))
	}
	rows, err := s.m.TransferSourceStocksTx(ctx, tx, e.ProjectID, e.FromWarehouseID, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	skus, err := s.m.ListSKUsByCodes(ctx, e.ProjectID, codes)
	if err != nil {
		return nil, err
	}
	outcome := &transferReceiveOutcome{
		targetStockBySKU: make(map[string]string, len(items)),
		sourceCostBySKU:  make(map[string]float64, len(items)),
	}
	changes := make([]changeItem, 0, len(items))
	for i, it := range items {
		recQty := receivedByItem[it.ID]
		if recQty <= 0 {
			continue
		}
		src, code := byID[it.StockID], codes[i]
		if src == nil || code == "" || !strings.EqualFold(src.SKUCode, code) {
			return nil, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		var unitCost float64
		if src.CostPrice != nil {
			unitCost = *src.CostPrice
		}
		outcome.sourceCostBySKU[code] = unitCost
		landed := math.Round((unitCost+unitFreight)*10000) / 10000
		var costPtr *float64
		if src.CostPrice != nil || unitFreight > 0 {
			costPtr = &landed
		}
		change := changeItem{
			key: stockKey{warehouseID: wh.ID, skuCode: code}, warehouse: wh, projectID: e.ProjectID,
			productID: inventorymodel.PtrString(src.ProductID), variantID: inventorymodel.PtrString(src.VariantID),
			skuCode: code, direction: inventoryenums.DirectionIn, quantity: recQty, reason: reason,
			cost: costPtr, sourceType: inventoryenums.MovementSourceTransfer, sourceRef: e.TransferNo,
			operatorID: strconv.FormatInt(e.ReceivedBy, 10), operatorName: strings.TrimSpace(operatorName),
			attachmentIDs: attachmentIDs,
		}
		if sku := skus[code]; sku != nil {
			change.skuName, change.skuImage = sku.Name, sku.ImageURL
		}
		changes = append(changes, change)
	}
	if len(changes) == 0 {
		return outcome, nil
	}
	out, err := s.applyStockChangesTx(ctx, tx, e.ProjectID, changes, nil, stockPolicyExplicit, true)
	if err != nil {
		return nil, err
	}
	for _, m := range out.movements {
		if m != nil && m.StockID != nil {
			outcome.targetStockBySKU[strings.ToUpper(strings.TrimSpace(m.SKUCode))] = *m.StockID
		}
	}
	return outcome, nil
}

// transferReturnStockTx 将在途调拨单的全部数量加回源仓在库，并返回源库存单位成本映射。
func (s *Service) transferReturnStockTx(ctx context.Context, tx *gorm.DB, e *inventorymodel.TransferEntity,
	items []*inventorymodel.TransferItemEntity, returnReason, operatorName string) (map[string]float64, error) {
	ctx = database.WithTxCtx(ctx, tx, e.ProjectID)
	wh, err := s.resolveWarehouse(ctx, e.ProjectID, e.FromWarehouseID)
	if err != nil {
		return nil, err
	}
	reason, err := s.resolveReason(ctx, e.ProjectID, "transfer_in", inventoryenums.DirectionIn)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	codes := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.StockID)
		codes = append(codes, strings.ToUpper(strings.TrimSpace(it.SKUCode)))
	}
	rows, err := s.m.TransferSourceStocksTx(ctx, tx, e.ProjectID, e.FromWarehouseID, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*inventorymodel.StockEntity, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	skus, err := s.m.ListSKUsByCodes(ctx, e.ProjectID, codes)
	if err != nil {
		return nil, err
	}
	srcCosts := make(map[string]float64, len(items))
	changes := make([]changeItem, 0, len(items))
	for i, it := range items {
		src, code := byID[it.StockID], codes[i]
		if src == nil || code == "" || !strings.EqualFold(src.SKUCode, code) {
			return nil, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		if it.Quantity <= 0 {
			return nil, inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
		}
		if src.CostPrice != nil {
			srcCosts[code] = *src.CostPrice
		}
		change := changeItem{
			key: stockKey{warehouseID: wh.ID, skuCode: code}, warehouse: wh, projectID: e.ProjectID,
			productID: inventorymodel.PtrString(src.ProductID), variantID: inventorymodel.PtrString(src.VariantID),
			skuCode: code, direction: inventoryenums.DirectionIn, quantity: it.Quantity, reason: reason,
			cost: src.CostPrice, sourceType: inventoryenums.MovementSourceTransfer, sourceRef: e.TransferNo,
			remark: returnReason, operatorID: strconv.FormatInt(e.ReturnedBy, 10), operatorName: strings.TrimSpace(operatorName),
		}
		if sku := skus[code]; sku != nil {
			change.skuName, change.skuImage = sku.Name, sku.ImageURL
		}
		changes = append(changes, change)
	}
	if _, err := s.applyStockChangesTx(ctx, tx, e.ProjectID, changes, nil, stockPolicyRestore, false); err != nil {
		return nil, err
	}
	return srcCosts, nil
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
	skuMeta := s.skuMetaIndex(ctx, projectID)
	list = make([]*inventorydto.TransferStockOptionResp, 0, len(rows))
	for _, r := range rows {
		available := availableOf(r.Quantity, r.ReservedQuantity)
		if available <= 0 {
			continue
		}
		meta := skuMeta[r.SKUCode]
		productName, variantLabel := splitProductVariantName(meta.name, meta.specValue, r.SKUCode)
		if keyword != "" &&
			!strings.Contains(strings.ToLower(r.SKUCode), keyword) &&
			!strings.Contains(strings.ToLower(meta.name), keyword) &&
			!strings.Contains(strings.ToLower(productName), keyword) &&
			!strings.Contains(strings.ToLower(variantLabel), keyword) {
			continue
		}
		list = append(list, &inventorydto.TransferStockOptionResp{
			StockID:           r.ID,
			ProductID:         inventorymodel.PtrString(r.ProductID),
			ProductName:       productName,
			VariantLabel:      variantLabel,
			SKUCode:           r.SKUCode,
			VariantID:         inventorymodel.PtrString(r.VariantID),
			Name:              meta.name,
			Quantity:          r.Quantity,
			ReservedQuantity:  r.ReservedQuantity,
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

type skuMetaEntry struct {
	name      string
	specValue string
}

func (s *Service) skuMetaIndex(ctx context.Context, projectID string) map[string]skuMetaEntry {
	out := map[string]skuMetaEntry{}
	list, err := s.m.ListSKUs(ctx, inventorymodel.SKUFilter{ProjectID: projectID}, 2000, 0)
	if err != nil {
		return out
	}
	for _, k := range list {
		out[k.SKUCode] = skuMetaEntry{name: k.Name, specValue: k.SpecValue}
	}
	return out
}

// splitProductVariantName 从 SKU 主档名称与规格值提取用于调拨分组展示的商品名与规格标签。
func splitProductVariantName(skuName, specValue, skuCode string) (productName, variantLabel string) {
	name := strings.TrimSpace(skuName)
	spec := strings.TrimSpace(specValue)
	code := strings.TrimSpace(skuCode)
	if spec != "" {
		variantLabel = spec
		productName = stripSpecSuffix(name, spec)
		if productName == "" {
			productName = name
		}
		if productName == "" {
			productName = code
		}
		return productName, variantLabel
	}
	if name != "" {
		for _, sep := range []string{" / ", " · ", " - ", " — "} {
			if idx := strings.LastIndex(name, sep); idx > 0 {
				left := strings.TrimSpace(name[:idx])
				right := strings.TrimSpace(name[idx+len(sep):])
				if left != "" && right != "" {
					return left, right
				}
			}
		}
		return name, code
	}
	return code, code
}

func stripSpecSuffix(name, spec string) string {
	if name == "" || spec == "" {
		return name
	}
	for _, suffix := range []string{
		" / " + spec,
		" · " + spec,
		" - " + spec,
		" — " + spec,
		"（" + spec + "）",
		"(" + spec + ")",
		" " + spec,
	} {
		if strings.HasSuffix(name, suffix) {
			trimmed := strings.TrimSpace(strings.TrimSuffix(name, suffix))
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return name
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

func (s *Service) transferQuery(ctx context.Context, req *inventorydto.ListTransferReq) (inventorymodel.TransferListFilter, pagination.Paging, error) {
	if req == nil {
		return inventorymodel.TransferListFilter{}, pagination.Paging{}, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return inventorymodel.TransferListFilter{}, pagination.Paging{}, err
	}
	filter := inventorymodel.TransferListFilter{ProjectID: projectID, Status: strings.TrimSpace(req.Status), Statuses: utils.MergeTrimmed(req.Status, req.Statuses), Keyword: strings.TrimSpace(req.Keyword)}
	return filter, pagination.NormalizePaging(req.Page, req.Size, defaultPageSize, maxPageSize), nil
}

func (s *Service) ListTransfers(ctx context.Context, req *inventorydto.ListTransferReq) ([]*inventorydto.TransferRowResp, error) {
	filter, paging, err := s.transferQuery(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.transferRows(ctx, filter, paging.Size, paging.Offset)
}

func (s *Service) transferRows(ctx context.Context, filter inventorymodel.TransferListFilter, limit, offset int) ([]*inventorydto.TransferRowResp, error) {
	rows, err := s.m.ListTransfers(ctx, filter, limit, offset)
	if err != nil {
		return nil, err
	}
	list := make([]*inventorydto.TransferRowResp, 0, len(rows))
	for _, row := range rows {
		list = append(list, toTransferRowResp(row))
	}
	return list, nil
}

func (s *Service) ListTransfersPage(ctx context.Context, req *inventorydto.ListTransferReq) (*inventorydto.TransferPageResp, error) {
	filter, paging, err := s.transferQuery(ctx, req)
	if err != nil {
		return nil, err
	}
	total, err := s.m.CountTransfers(ctx, filter)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, paging.Page, paging.Size)
	result := &inventorydto.TransferPageResp{Pagination: pg, List: []*inventorydto.TransferRowResp{}, Total: total, Page: pg.Page, Limit: pg.Limit}
	if total > 0 {
		result.List, err = s.transferRows(ctx, filter, pg.Limit, pg.Start-1)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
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
		ShippingCurrency: normalizeTransferCurrency(e.ShippingCurrency),
		ShippingCost:     e.ShippingCost,
		ReturnedReason:   e.ReturnedReason,
		CreateTime:       e.CreateTime.Format(time.RFC3339),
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
	if e.ReturnedAt != nil {
		row.ReturnedAt = e.ReturnedAt.Format(time.RFC3339)
	}
	res = &inventorydto.TransferResp{
		TransferRowResp: *row,
		CreateBy:        e.CreateBy, ShippedBy: e.ShippedBy, ReceivedBy: e.ReceivedBy, ReturnedBy: e.ReturnedBy,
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
			ReceivedQuantity:    it.ReceivedQuantity,
			DiscrepancyQuantity: it.DiscrepancyQuantity,
			DiscrepancyReason:   it.DiscrepancyReason,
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
		if facing.KeyOf(err) == inventoryenums.ErrAttachmentNotFound {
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
	out.ShippingCurrency = r.ShippingCurrency
	out.ShippingCost = r.ShippingCost
	if r.ReturnedAt != nil {
		out.ReturnedAt = r.ReturnedAt.Format(time.RFC3339)
	}
	out.ReturnedReason = r.ReturnedReason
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

// TransferDestinations 按审批与签收共用的仓库约束筛选候选项，写入仍在事务中复核。
func TransferDestinations(tr *inventorydto.TransferResp, warehouses []inventorydto.WarehouseRowResp) []inventorydto.WarehouseRowResp {
	if tr == nil {
		return nil
	}
	out := make([]inventorydto.WarehouseRowResp, 0, len(warehouses))
	for _, w := range warehouses {
		if w.Status == inventoryenums.StatusActive && w.ID != tr.FromWarehouseID {
			out = append(out, w)
		}
	}
	return out
}
