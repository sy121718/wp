package productcontract

import json "go_wp/pkg/jsonx"

import "context"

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

	// 下单快照用：商品类型、图片、分类与品牌快照、冻结的 SKU 构成（sku_code × qty）。
	ProductType      string
	ImageURL         string
	CategorySnapshot json.RawMessage
	BrandSnapshot    string
	SKULines         []SKUVariantLine
	IsBundle         bool
}

// SKUVariantLine 是变量的 SKU 构成一项（下单冻结到订单行）。
type SKUVariantLine struct {
	SKUCode string
	Qty     int
}

type VariantSnapshotPort interface {
	VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*VariantSnapshot, err error)
}

type VariantSnapshotByWarehousePort interface {
	VariantSnapshotsInWarehouse(ctx context.Context, refs []VariantWarehouseRef, projectID string) (list []*VariantSnapshot, err error)
}

type VariantWarehouseRef struct {
	VariantID   string
	WarehouseID string
}
