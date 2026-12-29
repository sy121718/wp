package pagetasks

import (
	"context"

	pageservice "go_wp/internal/module/page/service"
	"go_wp/pkg/builder"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
)

// Tasks 交出页面模块的后台循环（保留原有顺序），启动与停止归启动层。
func Tasks(svc *pageservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "page.retention", Start: func(ctx context.Context) func() {
			return pageservice.StartPageRetentionScheduler(ctx, svc)
		}},
		{Name: "page.receipt_convergence", Start: func(ctx context.Context) func() {
			return pageservice.StartPendingReceiptConvergenceScheduler(ctx, svc)
		}},
		// 启动期一次：比对组件注册版本，把受影响页面标记待重建并入队。
		{Name: "page.registry-version", Start: func(ctx context.Context) func() {
			if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
				logger.Scene("init").Error(err, "组件版本比对失败（不阻断启动）")
			} else if err := publish.RebuildBatch(ctx, svc, marked); err != nil {
				logger.Scene("init").With("count", len(marked)).Error(err, "组件变更后的重建入队失败")
			} else if len(marked) > 0 {
				logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
					Info("检测到组件已更新：相关页面已标记待重建并入队")
			}
			return nil
		}},
	}
}
