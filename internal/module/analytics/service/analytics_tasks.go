package analyticsservice

import (
	"context"

	"go_wp/pkg/lifecycle"
)

func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "analytics.retention", Start: func(ctx context.Context) func() {
			return StartAnalyticsRetentionScheduler(ctx, svc)
		}},
		{Name: "analytics.rollup", Start: func(ctx context.Context) func() {
			return StartAnalyticsRollupScheduler(ctx, svc)
		}},
	}
}
