package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"

	json "go_wp/pkg/jsonx"
)

type VariantSnapshot struct {
	VariantID    string
	ProductID    string
	ProjectID    string
	ProductName  string
	VariantLabel string
	SKU          string
	Price        int64

	CostPrice *int64
	Enabled   bool
	Published bool

	// 下单快照用：商品类型、图片、分类与品牌快照、冻结的 SKU 构成（sku_code × qty）。
	ProductType      string
	ImageURL         string
	CategorySnapshot json.RawMessage
	BrandSnapshot    string
	SKULines         []SKUVariantLine
	IsBundle         bool

	// OptionValues 是变体的选项值（属性 key → 属性值 key），概览的属性维度按它分组。
	OptionValues map[string]string
}

// SKUVariantLine 是变量的 SKU 构成一项（下单冻结到订单行）；契约=dto 类型别名，结构只保留一份。
type SKUVariantLine = productdto.SKULineReq

// VariantScopeReader 无站点时仅核对工程归属，指定站点时还要求启用且已在本站发布。
type VariantScopeReader interface {
	VariantInScope(ctx context.Context, projectID, siteID, variantID string) (bool, error)
}

type VariantSnapshotPort interface {
	VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*VariantSnapshot, err error)
	VariantSKUCodes(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)
}
