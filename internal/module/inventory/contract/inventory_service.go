package inventorycontract

import (
	"context"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
)

// InventoryService 为订单和采购提供出入库、预占及成本查询能力。
type InventoryService interface {
	ActiveSKUCodes(context.Context, string, []string) (map[string]bool, error)
	OutboundOperator
	ListWarehouses(ctx context.Context, req *inventorydto.ListWarehouseReq) (list []*inventorydto.WarehouseResp, err error)
	BareSKUsByVariant(ctx context.Context, projectID string) (map[string]string, error)
	ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error)
	ReleaseStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error)
	DeductStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductStockReq) (err error)
	ChangeStockTxWithBatch(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (batchID string, err error)
	ResolveWarehouse(ctx context.Context, projectID, warehouseID string) (ref *WarehouseRef, err error)
	LocateStockRow(ctx context.Context, projectID, variantID, warehouseID string) (string, error)
	StockFactsByVariants(ctx context.Context, projectID string, variantIDs []string) ([]*StockFact, error)
	EstimateCost(ctx context.Context, ref Ref, lines []SKULine) (map[string]float64, error)
	ListOutboundOrders(ctx context.Context, req *inventorydto.OutboundOrderQuery) (*inventorydto.OutboundOrderPageResp, error)
	GetOutboundOrder(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error)
}

type (
	ProductWarehouseStock = inventorydto.ProductWarehouseStock

	VariantWarehouseCostRef = inventorydto.VariantWarehouseCostRef

	ListWarehouseSKUReq = inventorydto.ListWarehouseSKUReq
	GetWarehouseSKUReq  = inventorydto.GetWarehouseSKUReq
	WarehouseSKUResp    = inventorydto.WarehouseSKUResp

	ListWarehouseReq   = inventorydto.ListWarehouseReq
	WarehouseResp      = inventorydto.WarehouseResp
	ReserveStockReq    = inventorydto.ReserveStockReq
	ReserveStockLine   = inventorydto.ReserveStockLine
	DeductStockReq     = inventorydto.DeductStockReq
	ChangeStockReq     = inventorydto.ChangeStockReq
	StockChangeLineReq = inventorydto.StockChangeLineReq
)

// InventorySettings 是库存设置事实的契约类型，字段真源在 dto。
type InventorySettings = inventorydto.InventorySettingsReq

// CostRevaluationReq 是成本重估单的输入（契约层）。
type CostRevaluationReq struct {
	ProjectID     string
	WarehouseID   string
	SKUCode       string
	AfterCost     float64
	Reason        string
	AttachmentIDs []int64
	OperatorID    string
	OperatorName  string
}
