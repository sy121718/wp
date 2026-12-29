package productcontract

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
)

type CatalogTaxonomyQueries interface {
	CategoryNodes(context.Context, string) ([]*productdto.CategoryResp, error)
}
