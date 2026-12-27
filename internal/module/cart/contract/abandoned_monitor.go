package cartcontract

import (
	"context"

	cartdto "go_wp/internal/module/cart/dto"
)

type (
	AbandonedMonitorReq        = cartdto.AbandonedMonitorReq
	AbandonedMonitorItem       = cartdto.AbandonedMonitorItem
	AbandonedMonitorResp       = cartdto.AbandonedMonitorResp
	CustomerAbandonedCartsReq  = cartdto.CustomerAbandonedCartsReq
	CustomerAbandonedCartsResp = cartdto.CustomerAbandonedCartsResp
)

// AbandonedCartMonitorReader 提供只读弃购监控列表与单客户关联弃购记录查询（供 customer 等上游域消费）。
type AbandonedCartMonitorReader interface {
	MonitorAbandonedCarts(ctx context.Context, req *AbandonedMonitorReq) (*AbandonedMonitorResp, error)
	CustomerAbandonedCarts(ctx context.Context, req *CustomerAbandonedCartsReq) (*CustomerAbandonedCartsResp, error)
}
