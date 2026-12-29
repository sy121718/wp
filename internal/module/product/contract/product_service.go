package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
)

type CatalogScope struct {
	PricingEnabled, BundleEnabled bool
	Projects                      []projectcontract.ProjectResp
	ProjectID                     string
}

type (
	CategoryResp         = productdto.CategoryResp
	ListVariantOptionReq = productdto.ListVariantOptionReq
	VariantOptionResp    = productdto.VariantOptionResp
)

type ListReq = productdto.ListReq

// ProductService 供订单和导航读取商品目录。
type ProductService interface {
	ByIDs(ctx context.Context, projectID string, ids []string) (map[string]*ProductBasic, error)
	List(ctx context.Context, req *productdto.ListReq) (list []*productdto.ProductResp, err error)
	ListVariantOptions(ctx context.Context, req *productdto.ListVariantOptionReq) (list []*productdto.VariantOptionResp, err error)
	VariantSnapshots(ctx context.Context, variantIDs []string, projectID string) (list []*VariantSnapshot, err error)
}
