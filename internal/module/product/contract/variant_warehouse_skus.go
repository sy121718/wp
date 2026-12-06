package productcontract

import "context"

// VariantWarehouseStockPort 是商品对库存/订单暴露的只读变体事实端口（阶段 D 起按 SKU 构成）。
// 变体只认 SKU 编码 × 数量，不再持有仓库库存行引用。
type VariantWarehouseStockPort interface {
	// VariantProductIDs 返回变体 → 商品 id。
	VariantProductIDs(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)

	// VariantSKUCodes 返回变体 → 主 SKU 编码（变体自身编码）。
	VariantSKUCodes(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)

	// VariantSKULines 返回变体 → SKU 构成（sku_code → 每件用量）。
	VariantSKULines(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]map[string]int, err error)

	// VariantIDsBySKUCode 返回引用该 SKU 编码的变体 id（按 sku_lines 反查）。
	VariantIDsBySKUCode(ctx context.Context, projectID, skuCode string) (variantIDs []string, err error)

	// VariantIDsBySKUCodes 批量反查多个 SKU 编码各自关联的变体 id（sku_code → variantIDs）。
	VariantIDsBySKUCodes(ctx context.Context, projectID string, skuCodes []string) (bySKU map[string][]string, err error)
}
