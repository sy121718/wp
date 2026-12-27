package inventorycontract

import (
	"context"

	inventorydto "go_wp/internal/module/inventory/dto"
	"gorm.io/gorm"
)

type CreateInboundBatchReq = inventorydto.CreateInboundBatchReq
type BatchAllocationPick = inventorydto.BatchAllocationPick
type DeductBatchReq = inventorydto.DeductBatchReq
type BatchAllocationFact = inventorydto.BatchAllocationFact
type DeductBatchResult = inventorydto.DeductBatchResult
type ReturnToBatchReq = inventorydto.ReturnToBatchReq
type InventoryBatchItemResp = inventorydto.InventoryBatchItemResp
type StockBatchSummary = inventorydto.StockBatchSummary
type BatchReconcileMismatchResp = inventorydto.BatchReconcileMismatchResp
type CostAdjustmentItemResp = inventorydto.CostAdjustmentItemResp
type ReverseOutboundReq = inventorydto.ReverseOutboundReq
type OrderCostAdjustReq = inventorydto.OrderCostAdjustReq

// BatchInventoryPort 是跨模块（purchase/order）消费批次库存、FIFO 扣减、冲销与显式成本调整的窄契约。
type BatchInventoryPort interface {
	CreateInboundBatchTx(ctx context.Context, tx *gorm.DB, req *CreateInboundBatchReq) (*InventoryBatchItemResp, error)
	DeductBatchTx(ctx context.Context, tx *gorm.DB, req *DeductBatchReq) (*DeductBatchResult, error)
	ReturnToBatchTx(ctx context.Context, tx *gorm.DB, req *ReturnToBatchReq) (*DeductBatchResult, error)
	ListActiveBatchesBySKU(ctx context.Context, projectID, warehouseID, skuCode string) ([]InventoryBatchItemResp, error)
	ReverseOutbound(ctx context.Context, req *ReverseOutboundReq) (*CostAdjustmentItemResp, error)
	CreateOrderCostAdjustment(ctx context.Context, req *OrderCostAdjustReq) (*CostAdjustmentItemResp, error)
	ListCostAdjustmentsByRef(ctx context.Context, projectID, refType, refID string) ([]CostAdjustmentItemResp, error)
}
