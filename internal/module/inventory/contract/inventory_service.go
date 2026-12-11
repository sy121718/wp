package inventorycontract

import (
	"context"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	productcontract "go_wp/internal/module/product/contract"
)

type InventoryService interface {
	outboundServicePort
	OutboundOperator
	TransferService

	CreateWarehouse(ctx context.Context, req *inventorydto.CreateWarehouseReq) (res *inventorydto.WarehouseResp, err error)

	UpdateWarehouse(ctx context.Context, req *inventorydto.UpdateWarehouseReq) (res *inventorydto.WarehouseResp, err error)
	GetWarehouse(ctx context.Context, req *inventorydto.GetWarehouseReq) (res *inventorydto.WarehouseResp, err error)

	ListWarehouses(ctx context.Context, req *inventorydto.ListWarehouseReq) (list []*inventorydto.WarehouseResp, err error)

	// ListWarehouseStockSummaries 按仓汇总当前库存真源，供库存概览页使用。
	ListWarehouseStockSummaries(ctx context.Context, req *inventorydto.WarehouseStockSummaryReq) (list []*inventorydto.WarehouseStockSummaryResp, err error)

	DeleteWarehouse(ctx context.Context, req *inventorydto.DeleteWarehouseReq) (err error)

	// BulkDeleteWarehouses 在一个事务里删除多个仓库：任一失败整批回滚。
	BulkDeleteWarehouses(ctx context.Context, req *inventorydto.BulkDeleteWarehouseReq) error

	EnsureStock(ctx context.Context, req *inventorydto.EnsureStockReq) (res *inventorydto.StockResp, err error)

	GetStock(ctx context.Context, req *inventorydto.GetStockReq) (res *inventorydto.StockResp, err error)

	ListStocksBySKU(ctx context.Context, req *inventorydto.ListStockBySKUReq) (list []*inventorydto.StockResp, err error)

	ListStocks(ctx context.Context, req *inventorydto.ListStockReq) (list []*inventorydto.StockResp, err error)

	BareSKUsByVariant(ctx context.Context, projectID string) (map[string]string, error)

	// SKU 主档
	ListSKUs(ctx context.Context, req *inventorydto.ListSKUReq) (*inventorydto.SKUPageResp, error)
	GetSKU(ctx context.Context, projectID, skuCode string) (*inventorydto.SKUResp, error)
	CreateSKU(ctx context.Context, req *inventorydto.CreateSKUReq) (*inventorydto.SKUResp, error)
	UpdateSKU(ctx context.Context, req *inventorydto.UpdateSKUReq) (*inventorydto.SKUResp, error)
	DeleteSKU(ctx context.Context, projectID, skuCode string) error
	BulkDeleteSKUs(ctx context.Context, req *inventorydto.BulkDeleteSKUReq) (deleted, skipped int, err error)

	// 库存预警
	StockAlerts(ctx context.Context, projectID string) ([]*inventorydto.StockAlertRow, error)
	AlertsByLevel(ctx context.Context, projectID string) (out, low, over []*inventorydto.StockAlertRow, err error)
	GetInventorySettings(ctx context.Context, projectID string) (*InventorySettings, error)
	SaveInventorySettings(ctx context.Context, projectID string, in *InventorySettings, operatorID, operatorName string) error
	RevalueCost(ctx context.Context, req *CostRevaluationReq) (string, error)

	WarehouseStocksByProducts(ctx context.Context, projectID string, productIDs []string) (out []inventorydto.ProductWarehouseStock, err error)

	UpdateStockTracking(ctx context.Context, req *inventorydto.UpdateStockTrackingReq) (res *inventorydto.StockResp, err error)

	ListWarehouseSKUs(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (list []*inventorydto.WarehouseSKUResp, err error)

	// ListWarehouseSKUsByProject 一次查齐工程下全部仓库的 SKU 选项，按 WarehouseID 分组。
	ListWarehouseSKUsByProject(ctx context.Context, projectID string, limitPerWarehouse int) (map[string][]*inventorydto.WarehouseSKUResp, error)

	GetWarehouseSKU(ctx context.Context, req *inventorydto.GetWarehouseSKUReq) (res *inventorydto.WarehouseSKUResp, err error)

	CreateStock(ctx context.Context, req *inventorydto.CreateStockReq) (res *inventorydto.StockResp, err error)

	UpdateStock(ctx context.Context, req *inventorydto.UpdateStockReq) (res *inventorydto.StockResp, err error)

	UpdateStockStatus(ctx context.Context, req *inventorydto.UpdateStockStatusReq) (res *inventorydto.StockResp, err error)

	CountWarehouseSKUsByFilter(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (total int64, err error)

	ListStockSKURows(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (rows []inventorydto.StockSKURowResp, err error)

	ListStockSKURowsPage(ctx context.Context, req *inventorydto.ListWarehouseSKUReq) (res *inventorydto.StockSKUPageResult, err error)

	BindExternalSKU(ctx context.Context, req *inventorydto.BindExternalSKUReq) (res *inventorydto.StockResp, err error)

	ReserveStock(ctx context.Context, req *inventorydto.ReserveStockReq) (res *inventorydto.StockReserveResp, err error)

	ReleaseStock(ctx context.Context, req *inventorydto.ReserveStockReq) (res *inventorydto.StockReserveResp, err error)

	ReserveStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error)
	ReleaseStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ReserveStockReq) (err error)

	StockAlert(ctx context.Context, projectID string) (res *inventorydto.StockAlertResp, err error)

	ChangeStock(ctx context.Context, req *inventorydto.ChangeStockReq) (res *inventorydto.StockChangeResp, err error)

	DeductStock(ctx context.Context, req *inventorydto.DeductStockReq) (res *inventorydto.StockChangeResp, err error)

	ChangeStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (err error)
	DeductStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.DeductStockReq) (err error)
	RestockStock(ctx context.Context, req *inventorydto.ChangeStockReq) (res *inventorydto.StockChangeResp, err error)
	RestockStockTx(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (err error)
	ChangeStockTxWithBatch(ctx context.Context, tx *gorm.DB, req *inventorydto.ChangeStockReq) (batchID string, err error)
	ResolveWarehouse(ctx context.Context, projectID, warehouseID string) (ref *productcontract.WarehouseRef, err error)
	LocateStockRow(ctx context.Context, projectID, variantID, warehouseID string) (string, error)
	StockFactsByVariants(ctx context.Context, projectID string, variantIDs []string) ([]*StockFact, error)
	EstimateCost(ctx context.Context, ref Ref, lines []SKULine) (map[string]float64, error)

	ListMovements(ctx context.Context, req *inventorydto.ListMovementReq) (list []*inventorydto.MovementResp, err error)

	CountMovements(ctx context.Context, req *inventorydto.ListMovementReq) (n int64, err error)

	ListMovementsPage(ctx context.Context, req *inventorydto.ListMovementReq) (res *inventorydto.MovementPageResp, err error)

	ListReasons(ctx context.Context, req *inventorydto.ListReasonReq) (list []*inventorydto.ReasonResp, err error)
	CreateReason(ctx context.Context, req *inventorydto.CreateReasonReq) (res *inventorydto.ReasonResp, err error)
	UpdateReason(ctx context.Context, req *inventorydto.UpdateReasonReq) (res *inventorydto.ReasonResp, err error)

	// DeleteReason 删除自定义变动原因：内置或已被流水引用的由实现返回明确错误。
	DeleteReason(ctx context.Context, req *inventorydto.DeleteReasonReq) error

	// BulkUpdateReasonStatus 在一个事务里批量改原因启停：任一失败整批回滚。
	BulkUpdateReasonStatus(ctx context.Context, req *inventorydto.BulkReasonStatusReq) error

	// BulkDeleteReasons 批量删除变动原因（跳过系统内置与已被流水引用的原因）。
	BulkDeleteReasons(ctx context.Context, req *inventorydto.DeleteReasonsReq) (deleted, skipped int, err error)

	// BulkUpdateStockAlertThreshold 批量按选中库存行对应的 SKU 更新安全库存预警阈值。
	BulkUpdateStockAlertThreshold(ctx context.Context, req *inventorydto.BulkStockAlertThresholdReq) (int64, error)

	ResolveVariantWarehouseCosts(ctx context.Context, projectID string, refs []inventorydto.VariantWarehouseCostRef) (out []inventorydto.VariantWarehouseCost, err error)

	VariantHasStockMovement(ctx context.Context, projectID, variantID string) (exists bool, err error)

	// ParseStockImportAttachment 从媒体库读表格附件并匹配仓库 SKU，返回预览行。
	ParseStockImportAttachment(ctx context.Context, projectID, warehouseID string, attachmentID int64) (res *inventorydto.StockImportPreviewResp, err error)

	// ParseStockImportFile 直接解析表格内容（测试与内部复用），不经过媒体库。
	ParseStockImportFile(ctx context.Context, projectID, warehouseID, fileName string, content []byte) (res *inventorydto.StockImportPreviewResp, err error)

	// CommitStockImport 整批校准在库并写盘点流水：任一行失败整批回滚。
	CommitStockImport(ctx context.Context, req *inventorydto.StockImportCommitReq) (res *inventorydto.StockImportCommitResp, err error)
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

type StockReader interface {
	ListStocks(ctx context.Context, req *inventorydto.ListStockReq) (list []*inventorydto.StockResp, err error)

	ListWarehouses(ctx context.Context, req *inventorydto.ListWarehouseReq) (list []*inventorydto.WarehouseResp, err error)

	ListReasons(ctx context.Context, req *inventorydto.ListReasonReq) (list []*inventorydto.ReasonResp, err error)
}

type StockWriter interface {
	ChangeStock(ctx context.Context, req *inventorydto.ChangeStockReq) (res *inventorydto.StockChangeResp, err error)
}

type ReasonWriter interface {
	CreateReason(ctx context.Context, req *inventorydto.CreateReasonReq) (res *inventorydto.ReasonResp, err error)

	UpdateReason(ctx context.Context, req *inventorydto.UpdateReasonReq) (res *inventorydto.ReasonResp, err error)

	DeleteReason(ctx context.Context, req *inventorydto.DeleteReasonReq) error
}

type TransferService interface {
	CreateTransfer(ctx context.Context, req *inventorydto.CreateTransferReq) (res *inventorydto.TransferResp, err error)

	ApproveTransfer(ctx context.Context, req *inventorydto.TransferApproveReq) (res *inventorydto.TransferResp, err error)

	RejectTransfer(ctx context.Context, req *inventorydto.TransferRejectReq) (res *inventorydto.TransferResp, err error)

	ShipTransfer(ctx context.Context, req *inventorydto.TransferShipReq) (res *inventorydto.TransferResp, err error)

	ReceiveTransfer(ctx context.Context, req *inventorydto.TransferReceiveReq) (res *inventorydto.TransferResp, err error)

	CancelTransfer(ctx context.Context, req *inventorydto.TransferCancelReq) (res *inventorydto.TransferResp, err error)

	BulkApproveTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) (done, skipped int, err error)
	BulkCancelTransfers(ctx context.Context, req *inventorydto.TransferBulkReq) (done, skipped int, err error)

	ListTransferStockOptions(ctx context.Context, req *inventorydto.TransferStockOptionReq) (list []*inventorydto.TransferStockOptionResp, err error)

	ListTransfers(ctx context.Context, req *inventorydto.ListTransferReq) (list []*inventorydto.TransferRowResp, err error)

	CountTransfers(ctx context.Context, req *inventorydto.ListTransferReq) (n int64, err error)

	ListTransfersPage(ctx context.Context, req *inventorydto.ListTransferReq) (res *inventorydto.TransferPageResp, err error)

	GetTransfer(ctx context.Context, req *inventorydto.GetTransferReq) (res *inventorydto.TransferDetailResp, err error)
}

type StockAlertReader interface {
	StockAlert(ctx context.Context, projectID string) (res *inventorydto.StockAlertResp, err error)
}

// InventorySettings 是仓库设置的事实（契约层，避免 dto→service 依赖）。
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

// outboundServicePort 是出库单 / 退货入库单的页面与写入口能力。
type outboundServicePort interface {
	ListOutboundOrders(ctx context.Context, req *inventorydto.OutboundOrderQuery) (*inventorydto.OutboundOrderPageResp, error)
	ListReturnInboundOrders(ctx context.Context, req *inventorydto.OutboundOrderQuery) (*inventorydto.OutboundOrderPageResp, error)
	GetOutboundOrder(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error)
	GetReturnInboundOrder(ctx context.Context, req *inventorydto.OutboundOrderIDReq) (*inventorydto.OutboundOrderResp, error)
	ShipOutbound(ctx context.Context, req *inventorydto.ShipOutboundReq) (*inventorydto.OutboundOrderResp, error)
	ReceiveReturnInbound(ctx context.Context, req *inventorydto.ReceiveReturnInboundReq) (*inventorydto.OutboundOrderResp, error)
	CreateOutboundOrder(ctx context.Context, req *inventorydto.CreateOutboundReq) (*inventorydto.OutboundOrderResp, error)
}
