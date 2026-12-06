package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
)

type (
	ProductBasic = productdto.ProductBasic
	VariantBasic = productdto.VariantBasic
)

// BasicProductReader 是商品域对外及内部共用的统一轻量基础读口。
type BasicProductReader interface {
	GetBasic(ctx context.Context, projectID, id string) (*ProductBasic, error)
	ByIDs(ctx context.Context, projectID string, ids []string) (map[string]*ProductBasic, error)
	BySKUs(ctx context.Context, projectID string, skus []string) (map[string]*ProductBasic, error)
	ListAllBasic(ctx context.Context, projectID string) ([]*ProductBasic, error)
}
