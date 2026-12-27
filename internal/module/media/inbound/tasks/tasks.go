package mediatasks

import (
	"context"

	mediaservice "go_wp/internal/module/media/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出媒体巡检循环；启动与停止由应用启动层统一负责。
func Tasks(svc *mediaservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "media.optimization", Start: svc.StartOptimizationScheduler},
		{Name: "media.reconcile", Start: func(ctx context.Context) func() {
			return mediaservice.StartMediaReconcileScheduler(ctx, svc)
		}},
	}
}
