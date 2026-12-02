package inventorycontract

import (
	"context"

	inventorydto "go_wp/internal/module/inventory/dto"
	productcontract "go_wp/internal/module/product/contract"
	"gorm.io/gorm"
)

// SKUCatalogEntry 是 SKU 主档目录项（商品合成变量用）。
type SKUCatalogEntry struct {
	SKUCode   string
	Name      string
	SpecValue string
	Available int
}

type StockFact struct {
	StockID       string
	VariantID     string
	WarehouseID   string
	WarehouseCode string
	WarehouseName string
	SKUCode       string

	Quantity         int
	ReservedQuantity int

	TrackQuantity bool

	CostPrice *float64

	Name     string
	ImageURL string
}

type ProductStockReader interface {
	VariantDeletionFactsTx(context.Context, *gorm.DB, string, []string, []string) (*VariantDeletionFacts, error)

	StockFactsByStockIDs(ctx context.Context, projectID string, stockIDs []string) (facts []*StockFact, err error)

	VariantHasStockMovement(ctx context.Context, projectID, variantID string) (exists bool, err error)
}

type ProductStockLookup interface {
	VariantDeletionFactsTx(context.Context, *gorm.DB, string, []string, []string) (*VariantDeletionFacts, error)
	ResolveWarehouse(ctx context.Context, projectID, warehouseID string) (ref *productcontract.WarehouseRef, err error)
	GetWarehouseSKU(ctx context.Context, req *inventorydto.GetWarehouseSKUReq) (res *inventorydto.WarehouseSKUResp, err error)

	StockFactsByStockIDs(ctx context.Context, projectID string, stockIDs []string) (facts []*StockFact, err error)

	WarehouseStocksByProducts(ctx context.Context, projectID string, productIDs []string) (out []inventorydto.ProductWarehouseStock, err error)

	ResolveVariantWarehouseCosts(ctx context.Context, projectID string, refs []inventorydto.VariantWarehouseCostRef) (out []inventorydto.VariantWarehouseCost, err error)
	VariantHasStockMovement(ctx context.Context, projectID, variantID string) (exists bool, err error)

	// CostBySKU 按 SKU 编码取当前主币种单位成本；商品定价工具用它替代已删除的变体成本列。
	CostBySKU(ctx context.Context, projectID string, skuCodes []string) (map[string]float64, error)

	// AvailableBySKU 按 SKU 编码取可售聚合；商品用 SKU 构成算变量/套装可售。
	AvailableBySKU(ctx context.Context, projectID string, skuCodes []string) ([]*SKUAvailability, error)

	// SKUCatalogEntries 取 SKU 主档目录项（编码/名称/规格值/合计可售），供商品合成变量选择。
	SKUCatalogEntries(ctx context.Context, projectID string) ([]*SKUCatalogEntry, error)

	// StockFactsByVariants 按变体取库存事实（库存行自带 variant_id 线索列），供发货探测按变体+仓判别可发。
	StockFactsByVariants(ctx context.Context, projectID string, variantIDs []string) ([]*StockFact, error)

	// ActiveSKUCodes 返回给定 SKU 编码中存在于 SKU 主档且为启用状态的那些（用于商品上架校验）。
	ActiveSKUCodes(ctx context.Context, projectID string, skuCodes []string) (map[string]bool, error)
}

type ProductStockWriter interface {
	WarehouseStockIDBySKU(ctx context.Context, projectID, warehouseID, skuCode string) (stockID string, err error)
	EnsureVariantStock(ctx context.Context, ref *productcontract.WarehouseRef, productID, variantID, skuCode string, quantity *int) (stockID string, err error)
	EnsureVariantStockTx(ctx context.Context, tx *gorm.DB, ref *productcontract.WarehouseRef, productID, variantID, skuCode string, quantity *int) (stockID string, err error)
	EnsureVariantStockWithExternalTx(ctx context.Context, tx *gorm.DB, ref *productcontract.WarehouseRef, productID, variantID, skuCode, externalSKU string, quantity *int) (stockID string, err error)
	NormalizeExternalSKU(raw string) (code string, err error)
	CheckExternalSKUProductScope(ctx context.Context, projectID, warehouseID, externalSKU, productID string) (err error)

	CalibrateVariantStocksTx(ctx context.Context, tx *gorm.DB, projectID, productID, variantID string, targets []ProductStockTarget) (err error)
}

type ProductStockTarget struct {
	StockID     string
	WarehouseID string
	SKUCode     string
	Quantity    int
}

type ProductStockPort interface {
	ProductStockLookup
	ProductStockWriter
}

type VariantDeletionFacts struct {
	Stocks             []*StockFact
	MovementVariantIDs []string
}
