package productcontract

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
)

type PreviewCatalogReq = productdto.PreviewCatalogReq

type PreviewCatalogReader interface {
	PreviewCatalog(context.Context, *PreviewCatalogReq) (*productdto.PublicCatalogResp, error)
}
