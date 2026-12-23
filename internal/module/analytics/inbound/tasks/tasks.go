package analyticstasks

import (
	"context"

	analyticsservice "go_wp/internal/module/analytics/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出 analytics 的后台循环。
func Tasks(svc *analyticsservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "analytics.buffer", Start: func(ctx context.Context) func() {
			return analyticsservice.StartAnalyticsBufferFlusher(ctx, svc)
		}},
		{Name: "analytics.retention", Start: func(ctx context.Context) func() {
			return analyticsservice.StartAnalyticsRetentionScheduler(ctx, svc)
		}},
		{Name: "analytics.rollup", Start: func(ctx context.Context) func() {
			return analyticsservice.StartAnalyticsRollupScheduler(ctx, svc)
		}},
	}
}
