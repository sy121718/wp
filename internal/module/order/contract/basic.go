package ordercontract

import (
	"context"

	orderdto "go_wp/internal/module/order/dto"
)

type (
	OrderBasic       = orderdto.OrderBasic
	OrderBasicFilter = orderdto.OrderBasicFilter
)

// BasicOrderReader 是订单域统一的轻量基础读口。
type BasicOrderReader interface {
	GetBasic(ctx context.Context, projectID string, id uint64) (*OrderBasic, error)
	ByIDs(ctx context.Context, projectID string, ids []uint64) (map[uint64]*OrderBasic, error)
	ListAllBasic(ctx context.Context, projectID string, filter OrderBasicFilter) ([]*OrderBasic, error)
}
