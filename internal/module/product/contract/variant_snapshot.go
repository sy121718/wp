package productcontract

import (
	"context"

	"gorm.io/gorm"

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

type VariantSnapshotPort interface {
	VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*VariantSnapshot, err error)
	VariantSKUCodes(ctx context.Context, projectID string, variantIDs []string) (byVariant map[string]string, err error)
}

// CheckoutSnapshotPort 在结算事务内锁住商品和变体，返回仍可售的价格与 SKU 构成。
type CheckoutSnapshotPort interface {
	VariantSnapshotPort
	CheckoutSnapshotsTx(ctx context.Context, tx *gorm.DB, projectID string, ids []string) (map[string]*VariantSnapshot, error)
}

type VariantSnapshotByWarehousePort interface {
	VariantSnapshotsInWarehouse(ctx context.Context, refs []VariantWarehouseRef, projectID string) (list []*VariantSnapshot, err error)
}

type VariantWarehouseRef struct {
	VariantID   string
	WarehouseID string
}
