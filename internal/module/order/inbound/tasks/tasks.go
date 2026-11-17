package ordertasks

import (
	"context"

	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出订单的后台循环（待支付超时关闭）。
func Tasks(svc *orderservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "order.pending_expiry",
		Start: func(ctx context.Context) func() {
			return orderservice.StartPendingOrderExpiryScheduler(ctx, svc)
		},
	}}
}
