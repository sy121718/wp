package inventoryservice

import (
	"context"
	"math"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	"go_wp/pkg/facing"
)

type fakeBatchInventoryPort struct {
	deductCalls  []*inventorycontract.DeductBatchReq
	inboundCalls []*inventorycontract.CreateInboundBatchReq
	returnCalls  []*inventorycontract.ReturnToBatchReq
	deductErr    error
	inboundErr   error
	returnErr    error
}

func (f *fakeBatchInventoryPort) CreateInboundBatchTx(_ context.Context, _ *gorm.DB, req *inventorycontract.CreateInboundBatchReq) (*inventorycontract.InventoryBatchItemResp, error) {
	cp := *req
	f.inboundCalls = append(f.inboundCalls, &cp)
	if f.inboundErr != nil {
		return nil, f.inboundErr
	}
	return &inventorycontract.InventoryBatchItemResp{ID: "batch-in-1", SKUCode: req.SKUCode, RemainingQuantity: req.Quantity}, nil
}

func (f *fakeBatchInventoryPort) DeductBatchTx(_ context.Context, _ *gorm.DB, req *inventorycontract.DeductBatchReq) (*inventorycontract.DeductBatchResult, error) {
	cp := *req
	f.deductCalls = append(f.deductCalls, &cp)
	if f.deductErr != nil {
		return nil, f.deductErr
	}
	return &inventorycontract.DeductBatchResult{TotalQuantity: req.Quantity, AvgBaseUnitCost: 10, TotalBaseCost: float64(req.Quantity) * 10}, nil
}

func (f *fakeBatchInventoryPort) ReturnToBatchTx(_ context.Context, _ *gorm.DB, req *inventorycontract.ReturnToBatchReq) (*inventorycontract.DeductBatchResult, error) {
	cp := *req
	f.returnCalls = append(f.returnCalls, &cp)
	if f.returnErr != nil {
		return nil, f.returnErr
	}
	return &inventorycontract.DeductBatchResult{TotalQuantity: req.Quantity}, nil
}

func (f *fakeBatchInventoryPort) ListActiveBatchesBySKU(context.Context, string, string, string) ([]inventorycontract.InventoryBatchItemResp, error) {
	return nil, nil
}

func (f *fakeBatchInventoryPort) ReverseOutbound(context.Context, *inventorycontract.ReverseOutboundReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}

func (f *fakeBatchInventoryPort) CreateOrderCostAdjustment(context.Context, *inventorycontract.OrderCostAdjustReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}

func (f *fakeBatchInventoryPort) ListCostAdjustmentsByRef(context.Context, string, string, string) ([]inventorycontract.CostAdjustmentItemResp, error) {
	return nil, nil
}

type memTransferState struct {
	transfer         inventorymodel.TransferEntity
	items            []*inventorymodel.TransferItemEntity
	warehouses       map[string]*inventorymodel.WarehouseEntity
	sourceStockQty   map[string]int
	targetStockQty   map[string]int
	sourceCostBySKU  map[string]float64
	lastUnitFreight  float64
	shipStockCalls   int
	returnStockCalls int
	attachments      []*inventorymodel.TransferAttachmentEntity
}

func (m *memTransferState) clone() *memTransferState {
	cp := &memTransferState{
		transfer:         m.transfer,
		warehouses:       m.warehouses,
		sourceStockQty:   make(map[string]int, len(m.sourceStockQty)),
		targetStockQty:   make(map[string]int, len(m.targetStockQty)),
		sourceCostBySKU:  make(map[string]float64, len(m.sourceCostBySKU)),
		lastUnitFreight:  m.lastUnitFreight,
		shipStockCalls:   m.shipStockCalls,
		returnStockCalls: m.returnStockCalls,
	}
	if m.transfer.ToWarehouseID != nil {
		v := *m.transfer.ToWarehouseID
		cp.transfer.ToWarehouseID = &v
	}
	for k, v := range m.sourceStockQty {
		cp.sourceStockQty[k] = v
	}
	for k, v := range m.targetStockQty {
		cp.targetStockQty[k] = v
	}
	for k, v := range m.sourceCostBySKU {
		cp.sourceCostBySKU[k] = v
	}
	for _, it := range m.items {
		itCopy := *it
		cp.items = append(cp.items, &itCopy)
	}
	cp.attachments = append([]*inventorymodel.TransferAttachmentEntity(nil), m.attachments...)
	return cp
}

func newMemTransferOps(state *memTransferState, bp inventorycontract.BatchInventoryPort) transferTxOps {
	var txState *memTransferState
	return transferTxOps{
		resolveProjectID: func(_ context.Context, projectID string) (string, error) {
			if projectID == "" {
				return "proj-1", nil
			}
			return projectID, nil
		},
		requireVoucher: func(context.Context, string) (bool, error) { return false, nil },
		resolveAttachments: func(_ context.Context, ids []int64) ([]int64, error) {
			return ids, nil
		},
		resolveWarehouse: func(_ context.Context, _, whID string) (*inventorymodel.WarehouseEntity, error) {
			if w, ok := state.warehouses[whID]; ok {
				return w, nil
			}
			return nil, inventoryenums.Err(inventoryenums.ErrWarehouseNotFound)
		},
		runTx: func(_ context.Context, fn func(tx *gorm.DB) error) error {
			txState = state.clone()
			if err := fn(nil); err != nil {
				txState = nil
				return err
			}
			*state = *txState
			txState = nil
			return nil
		},
		lockTransfer: func(_ context.Context, _ *gorm.DB, _, id string) (*inventorymodel.TransferEntity, error) {
			if txState.transfer.ID != id {
				return nil, gorm.ErrRecordNotFound
			}
			cp := txState.transfer
			if cp.ToWarehouseID != nil {
				v := *cp.ToWarehouseID
				cp.ToWarehouseID = &v
			}
			return &cp, nil
		},
		listItems: func(_ context.Context, _ *gorm.DB, _, _ string) ([]*inventorymodel.TransferItemEntity, error) {
			return txState.items, nil
		},
		updateItemReceipt: func(_ context.Context, _ *gorm.DB, _ string, itemID int64, receivedQty, discrepancyQty int, discrepancyReason string) error {
			for _, it := range txState.items {
				if it.ID == itemID {
					it.ReceivedQuantity = receivedQty
					it.DiscrepancyQuantity = discrepancyQty
					it.DiscrepancyReason = discrepancyReason
				}
			}
			return nil
		},
		shipStock: func(_ context.Context, _ *gorm.DB, _ *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, _ []int64, _ string) error {
			txState.shipStockCalls++
			for _, it := range items {
				txState.sourceStockQty[it.SKUCode] -= it.Quantity
			}
			return nil
		},
		receiveStock: func(_ context.Context, _ *gorm.DB, _ *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, receivedByItem map[int64]int, unitFreight float64, _ []int64, _ string) (*transferReceiveOutcome, error) {
			txState.lastUnitFreight = unitFreight
			out := &transferReceiveOutcome{
				targetStockBySKU: make(map[string]string, len(items)),
				sourceCostBySKU:  make(map[string]float64, len(items)),
			}
			for _, it := range items {
				qty := receivedByItem[it.ID]
				if qty <= 0 {
					continue
				}
				txState.targetStockQty[it.SKUCode] += qty
				out.targetStockBySKU[it.SKUCode] = "dst-stock-" + it.SKUCode
				out.sourceCostBySKU[it.SKUCode] = txState.sourceCostBySKU[it.SKUCode]
			}
			return out, nil
		},
		returnStock: func(_ context.Context, _ *gorm.DB, _ *inventorymodel.TransferEntity, items []*inventorymodel.TransferItemEntity, _, _ string) (map[string]float64, error) {
			txState.returnStockCalls++
			costs := make(map[string]float64, len(items))
			for _, it := range items {
				txState.sourceStockQty[it.SKUCode] += it.Quantity
				costs[it.SKUCode] = txState.sourceCostBySKU[it.SKUCode]
			}
			return costs, nil
		},
		updateTransfer: func(_ context.Context, _ *gorm.DB, e *inventorymodel.TransferEntity) error {
			txState.transfer = *e
			return nil
		},
		createAttachments: func(_ context.Context, _ *gorm.DB, _ string, rows []*inventorymodel.TransferAttachmentEntity) error {
			txState.attachments = append(txState.attachments, rows...)
			return nil
		},
		loadResp: func(_ context.Context, _, _ string) (*inventorydto.TransferResp, error) {
			e := state.transfer
			resp := &inventorydto.TransferResp{
				TransferRowResp: inventorydto.TransferRowResp{
					ID:               e.ID,
					TransferNo:       e.TransferNo,
					Status:           e.Status,
					ShippingCurrency: e.ShippingCurrency,
					ShippingCost:     e.ShippingCost,
					ReturnedReason:   e.ReturnedReason,
				},
				ReturnedBy: e.ReturnedBy,
			}
			if e.ReturnedAt != nil {
				resp.ReturnedAt = e.ReturnedAt.Format(time.RFC3339)
			}
			for _, it := range state.items {
				resp.Items = append(resp.Items, &inventorydto.TransferItemResp{
					ID:                  it.ID,
					StockID:             it.StockID,
					SKUCode:             it.SKUCode,
					Quantity:            it.Quantity,
					ReceivedQuantity:    it.ReceivedQuantity,
					DiscrepancyQuantity: it.DiscrepancyQuantity,
					DiscrepancyReason:   it.DiscrepancyReason,
				})
			}
			return resp, nil
		},
		batchPort: bp,
	}
}

func TestTransferShipWithFreightAndBatchDeduct(t *testing.T) {
	svc := &Service{}
	bp := &fakeBatchInventoryPort{}
	state := &memTransferState{
		transfer: inventorymodel.TransferEntity{
			ID:              "tr-1",
			ProjectID:       "proj-1",
			TransferNo:      "TRF20261226000001",
			FromWarehouseID: "wh-from",
			Status:          TransferStatusPending,
		},
		items: []*inventorymodel.TransferItemEntity{
			{ID: 11, TransferID: "tr-1", StockID: "stk-1", SKUCode: "SKU-A", Quantity: 6},
			{ID: 12, TransferID: "tr-1", StockID: "stk-2", SKUCode: "SKU-B", Quantity: 4},
		},
		warehouses: map[string]*inventorymodel.WarehouseEntity{
			"wh-from": {ID: "wh-from", Code: "SZ", Name: "苏州仓"},
		},
		sourceStockQty: map[string]int{"SKU-A": 10, "SKU-B": 8},
	}

	// 非法负运费必须拒绝。
	if _, err := svc.shipTransferWithOps(context.Background(), &inventorydto.TransferShipReq{
		ProjectID: "proj-1", ID: "tr-1", ShippingCost: "-5",
	}, newMemTransferOps(state, bp)); facing.KeyOf(err) != inventoryenums.ErrStockFreightInvalid {
		t.Fatalf("负运费应返回 %s，实际 %v", inventoryenums.ErrStockFreightInvalid, err)
	}

	res, err := svc.shipTransferWithOps(context.Background(), &inventorydto.TransferShipReq{
		ProjectID:        "proj-1",
		ID:               "tr-1",
		ShippingCurrency: "usd",
		ShippingCost:     "25.50",
		Remark:           "顺丰冷链发运",
		OperatorID:       99,
		OperatorName:     "alice",
	}, newMemTransferOps(state, bp))
	if err != nil {
		t.Fatalf("调拨发运失败: %v", err)
	}
	if res.Status != TransferStatusInTransit || res.ShippingCurrency != "USD" || math.Abs(res.ShippingCost-25.50) > 1e-9 {
		t.Fatalf("发运结果异常: %+v", res)
	}
	if state.sourceStockQty["SKU-A"] != 4 || state.sourceStockQty["SKU-B"] != 4 {
		t.Fatalf("源仓扣减后库存不对: %+v", state.sourceStockQty)
	}
	if len(bp.deductCalls) != 2 {
		t.Fatalf("应调用 2 次 DeductBatchTx，实际 %d", len(bp.deductCalls))
	}
	for i, c := range bp.deductCalls {
		if c.ActionType != "transfer_out" || c.RefType != "transfer" || c.RefID != "tr-1" || c.WarehouseID != "wh-from" {
			t.Fatalf("第 %d 次 DeductBatchTx 参数不对: %+v", i, c)
		}
	}
}

func TestTransferReceiveDiscrepancyAndTargetBatch(t *testing.T) {
	svc := &Service{}
	bp := &fakeBatchInventoryPort{}
	state := &memTransferState{
		transfer: inventorymodel.TransferEntity{
			ID:               "tr-2",
			ProjectID:        "proj-1",
			TransferNo:       "TRF20261226000002",
			FromWarehouseID:  "wh-from",
			Status:           TransferStatusInTransit,
			ShippingCurrency: "CNY",
			ShippingCost:     40.00,
		},
		items: []*inventorymodel.TransferItemEntity{
			{ID: 21, TransferID: "tr-2", StockID: "stk-1", SKUCode: "SKU-A", Quantity: 10},
			{ID: 22, TransferID: "tr-2", StockID: "stk-2", SKUCode: "SKU-B", Quantity: 5},
		},
		warehouses: map[string]*inventorymodel.WarehouseEntity{
			"wh-from": {ID: "wh-from", Code: "SZ", Name: "苏州仓"},
			"wh-to":   {ID: "wh-to", Code: "SH", Name: "上海仓"},
		},
		targetStockQty:  map[string]int{},
		sourceCostBySKU: map[string]float64{"SKU-A": 20.0, "SKU-B": 15.0},
	}

	// 存在差异但未填差异原因 -> 拒绝。
	_, err := svc.receiveTransferWithOps(context.Background(), &inventorydto.TransferReceiveReq{
		ProjectID:          "proj-1",
		ID:                 "tr-2",
		ToWarehouseID:      "wh-to",
		ItemIDs:            []int64{21, 22},
		ReceivedQuantities: []string{"8", "5"},
		DiscrepancyReasons: []string{"", ""},
	}, newMemTransferOps(state, bp))
	if facing.KeyOf(err) != inventoryenums.ErrStockRemarkRequired {
		t.Fatalf("差异缺原因应返回 %s，实际 %v", inventoryenums.ErrStockRemarkRequired, err)
	}

	// 实收大于应发 -> 拒绝。
	_, err = svc.receiveTransferWithOps(context.Background(), &inventorydto.TransferReceiveReq{
		ProjectID:          "proj-1",
		ID:                 "tr-2",
		ToWarehouseID:      "wh-to",
		ItemIDs:            []int64{21, 22},
		ReceivedQuantities: []string{"11", "5"},
		DiscrepancyReasons: []string{"", ""},
	}, newMemTransferOps(state, bp))
	if facing.KeyOf(err) != inventoryenums.ErrStockQuantityInvalid {
		t.Fatalf("实收超应发应返回 %s，实际 %v", inventoryenums.ErrStockQuantityInvalid, err)
	}

	// 合法差异签收：SKU-A 实收 6（差 4，原因“外箱破损”），SKU-B 实收 4（差 1，原因“少发1件”），合计实收 10 件，均摊运费 40/10 = 4.00。
	res, err := svc.receiveTransferWithOps(context.Background(), &inventorydto.TransferReceiveReq{
		ProjectID:          "proj-1",
		ID:                 "tr-2",
		ToWarehouseID:      "wh-to",
		ItemIDs:            []int64{21, 22},
		ReceivedQuantities: []string{"6", "4"},
		DiscrepancyReasons: []string{"外箱破损", "少发1件"},
		OperatorID:         88,
		OperatorName:       "bob",
	}, newMemTransferOps(state, bp))
	if err != nil {
		t.Fatalf("差异签收失败: %v", err)
	}
	if res.Status != TransferStatusCompleted {
		t.Fatalf("签收后状态应为 completed，实际 %s", res.Status)
	}
	if state.targetStockQty["SKU-A"] != 6 || state.targetStockQty["SKU-B"] != 4 {
		t.Fatalf("目标仓应按实际签收量入库，实际 %+v", state.targetStockQty)
	}
	if res.Items[0].ReceivedQuantity != 6 || res.Items[0].DiscrepancyQuantity != 4 || res.Items[0].DiscrepancyReason != "外箱破损" {
		t.Fatalf("第 1 行差异落库异常: %+v", res.Items[0])
	}
	if len(bp.inboundCalls) != 2 {
		t.Fatalf("应建 2 个目标仓批次，实际 %d", len(bp.inboundCalls))
	}
	if bp.inboundCalls[0].SourceType != "transfer" || bp.inboundCalls[0].SourceRef != "TRF20261226000002" ||
		bp.inboundCalls[0].WarehouseID != "wh-to" || bp.inboundCalls[0].Quantity != 6 ||
		math.Abs(bp.inboundCalls[0].UnitFreight-4.0) > 1e-9 || math.Abs(bp.inboundCalls[0].BaseUnitCost-24.0) > 1e-9 {
		t.Fatalf("第 1 批建批参数异常: %+v", bp.inboundCalls[0])
	}
	if bp.inboundCalls[1].Quantity != 4 || math.Abs(bp.inboundCalls[1].BaseUnitCost-19.0) > 1e-9 {
		t.Fatalf("第 2 批建批参数异常: %+v", bp.inboundCalls[1])
	}
}

func TestTransferReturnInTransitToSourceWarehouse(t *testing.T) {
	svc := &Service{}
	bp := &fakeBatchInventoryPort{}
	state := &memTransferState{
		transfer: inventorymodel.TransferEntity{
			ID:              "tr-3",
			ProjectID:       "proj-1",
			TransferNo:      "TRF20261226000003",
			FromWarehouseID: "wh-from",
			Status:          TransferStatusInTransit,
		},
		items: []*inventorymodel.TransferItemEntity{
			{ID: 31, TransferID: "tr-3", StockID: "stk-1", SKUCode: "SKU-A", Quantity: 7},
		},
		warehouses: map[string]*inventorymodel.WarehouseEntity{
			"wh-from": {ID: "wh-from", Code: "SZ", Name: "苏州仓"},
		},
		sourceStockQty:  map[string]int{"SKU-A": 3},
		sourceCostBySKU: map[string]float64{"SKU-A": 12.5},
	}

	// 缺少退回原因 -> 拒绝。
	if _, err := svc.returnTransferWithOps(context.Background(), &inventorydto.TransferReturnReq{
		ProjectID: "proj-1", ID: "tr-3", Reason: "   ",
	}, newMemTransferOps(state, bp)); facing.KeyOf(err) != inventoryenums.ErrStockRemarkRequired {
		t.Fatalf("缺退回原因应返回 %s，实际 %v", inventoryenums.ErrStockRemarkRequired, err)
	}

	// 正常退回源仓。
	res, err := svc.returnTransferWithOps(context.Background(), &inventorydto.TransferReturnReq{
		ProjectID:    "proj-1",
		ID:           "tr-3",
		Reason:       "物流破损全单退回源仓",
		OperatorID:   77,
		OperatorName: "carol",
	}, newMemTransferOps(state, bp))
	if err != nil {
		t.Fatalf("在途退回失败: %v", err)
	}
	if res.Status != TransferStatusReturned || res.ReturnedBy != 77 || res.ReturnedAt == "" || res.ReturnedReason != "物流破损全单退回源仓" {
		t.Fatalf("退回结果异常: %+v", res)
	}
	if state.sourceStockQty["SKU-A"] != 10 {
		t.Fatalf("源仓库存应恢复至 10，实际 %d", state.sourceStockQty["SKU-A"])
	}
	if len(bp.returnCalls) != 1 || bp.returnCalls[0].RefType != "transfer" || bp.returnCalls[0].RefID != "tr-3" || bp.returnCalls[0].Quantity != 7 {
		t.Fatalf("ReturnToBatchTx 参数异常: %+v", bp.returnCalls)
	}

	// 已退回状态再次退回 -> 拒绝状态流转。
	if _, err := svc.returnTransferWithOps(context.Background(), &inventorydto.TransferReturnReq{
		ProjectID: "proj-1", ID: "tr-3", Reason: "重复退回",
	}, newMemTransferOps(state, bp)); facing.KeyOf(err) != inventoryenums.ErrTransferStatusInvalid {
		t.Fatalf("非在途状态应返回 %s，实际 %v", inventoryenums.ErrTransferStatusInvalid, err)
	}
}
