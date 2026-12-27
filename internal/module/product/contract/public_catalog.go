package productcontract

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
)

type PublicCatalogReader interface {
	PublicCatalog(context.Context, *productdto.PublicCatalogReq) (*productdto.PublicCatalogResp, error)
}

type PreviewCatalogReq = productdto.PreviewCatalogReq

type PreviewCatalogReader interface {
	PreviewCatalog(context.Context, *PreviewCatalogReq) (*productdto.PublicCatalogResp, error)
}
