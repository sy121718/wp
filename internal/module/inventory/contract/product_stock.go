package inventorycontract

import (
	"context"

	inventorydto "go_wp/internal/module/inventory/dto"
	"gorm.io/gorm"
)

// WarehouseRef 是仓库最小标识投影，供商品/采购等下游域引用。
type WarehouseRef struct {
	ID        string
	ProjectID string
	Code      string
	Name      string
}

// VariantWarehouseStockPort 是商品对库存/订单暴露的只读变体事实端口（阶段 D 起按 SKU 构成）。
// 变体只认 SKU 编码 × 数量，不再持有仓库库存行引用。
type VariantWarehouseStockPort interface {
	// VariantProductIDs 返回变体 → 商品 id。
	VariantProductIDs(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)

	// VariantSKUCodes 返回变体 → 主 SKU 编码（变体自身编码）。
	VariantSKUCodes(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)

	// VariantIDsBySKUCode 返回引用该 SKU 编码的变体 id（按 sku_lines 反查）。
	VariantIDsBySKUCode(ctx context.Context, projectID, skuCode string) (variantIDs []string, err error)

	// VariantIDsBySKUCodes 批量反查多个 SKU 编码各自关联的变体 id（sku_code → variantIDs）。
	VariantIDsBySKUCodes(ctx context.Context, projectID string, skuCodes []string) (bySKU map[string][]string, err error)
}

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

type ProductStockTarget struct {
	StockID     string
	WarehouseID string
	SKUCode     string
	Quantity    int
}

type ProductStockPort interface {
	VariantDeletionFactsTx(context.Context, *gorm.DB, string, []string, []string) (*VariantDeletionFacts, error)
	ResolveWarehouse(ctx context.Context, projectID, warehouseID string) (ref *WarehouseRef, err error)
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

	// ActiveSKUSpecs 按编码批量取启用 SKU 的规格，返回大写编码，空规格也保留。
	ActiveSKUSpecs(ctx context.Context, projectID string, skuCodes []string) (map[string]string, error)

	// ActiveSKUCodes 返回给定 SKU 编码中存在于 SKU 主档且为启用状态的那些（用于商品上架校验）。
	ActiveSKUCodes(ctx context.Context, projectID string, skuCodes []string) (map[string]bool, error)

	WarehouseStockIDBySKU(ctx context.Context, projectID, warehouseID, skuCode string) (stockID string, err error)
	NormalizeExternalSKU(raw string) (code string, err error)
	CheckExternalSKUProductScope(ctx context.Context, projectID, warehouseID, externalSKU, productID string) (err error)

	CalibrateVariantStocksTx(ctx context.Context, tx *gorm.DB, projectID, productID, variantID string, targets []ProductStockTarget) (err error)
}

type VariantDeletionFacts struct {
	Stocks             []*StockFact
	MovementVariantIDs []string
}
