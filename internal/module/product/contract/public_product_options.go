package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
)

type PublicProductCatalogOptionsReader interface {
	PublicProductOptions(context.Context, *productdto.PublicProductOptionsReq) (*productdto.PublicProductOptionsResp, error)
}

type PublicProductOptionsReader interface {
	PublicProductCatalogOptionsReader
	PurchaseOptions(context.Context, *productdto.PurchaseOptionsReq) (*productdto.PurchaseOptionsResp, error)
}
