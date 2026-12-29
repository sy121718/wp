package ordertasks

import (
	"context"
	"time"

	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

// Tasks 交出订单的后台循环。
func Tasks(svc *orderservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "order.pending_expiry", Start: func(ctx context.Context) func() {
			return orderservice.StartPendingOrderExpiryScheduler(ctx, svc)
		}},
		{Name: "order.auto_finish", Start: func(ctx context.Context) func() {
			return startAutoFinish(ctx, svc)
		}},
	}
}

func startAutoFinish(ctx context.Context, svc *orderservice.Service) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	return lifecycle.PeriodicTask{
		Interval: time.Hour,
		Timeout:  5 * time.Minute,
		Round: func(ctx context.Context) {
			if _, err := svc.AutoFinishOrders(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
				logger.Scene("order").Error(err, "自动完结扫描失败")
			}
		},
	}.Start(ctx)
}
