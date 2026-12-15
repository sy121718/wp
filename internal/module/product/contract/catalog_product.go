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

// ProductInventoryTotals 是「商品与库存」KPI 的实时事实。
type ProductInventoryTotals struct {
	// Active 是在售（published）商品数，Total 是商品总数。
	Active int64
	Total  int64
	// StockTotal 是全部商品的可售库存合计；OutOfStock 是在售但可售为 0 的商品数。
	StockTotal int64
	OutOfStock int64
}

// ProductInventoryPort 交出概览页的商品与库存汇总（枚举全量商品的口径留在商品侧）。
type ProductInventoryPort interface {
	ProductInventoryTotals(ctx context.Context, projectID string) (ProductInventoryTotals, error)
}

// ProductTagRef 是概览「标签维度」一行需要的标签事实（ID 供跳商品列表带 tagId 筛选）；契约=dto 类型别名。
type ProductTagRef = productdto.ProductTagRefResp

// ProductTagRefsPort 按商品 ID 回读标签（概览页标签维度用；一个商品可命中多个标签）。
type ProductTagRefsPort interface {
	ProductTagRefs(ctx context.Context, projectID string, productIDs []string) (map[string][]ProductTagRef, error)
}

// ProductNewBadge 是「新品标」口径：Days 取自商品设置（0 = 未启用），IDs 是命中的在售商品。
type ProductNewBadge struct {
	Days int
	IDs  map[string]bool
}

// ProductNewBadgePort 交出概览页「新品」口径（上架 N 天内的在售商品）。
type ProductNewBadgePort interface {
	NewProductBadge(ctx context.Context, projectID string) (ProductNewBadge, error)
}
