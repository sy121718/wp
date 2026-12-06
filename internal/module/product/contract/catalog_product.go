package productcontract

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
)

type CatalogProductQueries interface {
	QueryProducts(context.Context, *productdto.ListReq) (*productdto.ProductListResp, error)
	CatalogBrands(context.Context, string) ([]*productdto.BrandResp, error)
	CatalogTags(context.Context, string) ([]*productdto.TagResp, error)
	CatalogAttributes(context.Context, string) ([]*productdto.AttributeResp, error)
	CatalogWarehouses(context.Context, string) ([]productdto.WarehouseOptionResp, error)
	CatalogWarehouseSKUs(context.Context, string, []productdto.WarehouseOptionResp) ([]productdto.WarehouseSKUGroupResp, error)
	CatalogEntityTemplates(context.Context, string) (*productdto.EntityTemplateCatalogResp, error)
}

// ProductOverviewFact 是商品概览需要的最小商品事实（按商品 ID 回读）。
type ProductOverviewFact struct {
	ID             string
	Name           string
	AvailableTotal int
	// SKUUnconfigured 表示该商品有启用变体但未配置 SKU 构成（体检项）。
	SKUUnconfigured bool
}

// ProductOverviewFactsPort 按商品 ID 批量回读概览事实（可售聚合 + 未配置体检）。
type ProductOverviewFactsPort interface {
	BasicProductReader
	ProductOverviewFacts(ctx context.Context, projectID string, productIDs []string) (map[string]ProductOverviewFact, error)
	// ListProducts 列出商品（概览页枚举全量商品用）。
	ListProducts(ctx context.Context, req *productdto.ListReq) ([]*productdto.ProductResp, error)
}
