package presentationtasks

import (
	"context"

	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/builder"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
)

// Tasks 交出实例模块的后台循环；启动与停止归启动层。
func Tasks(svc *presentationservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "presentation.form-notifications", Start: svc.StartFormNotificationDispatcher},
		{Name: "presentation.receipt_convergence", Start: func(ctx context.Context) func() {
			return presentationservice.StartPendingReceiptConvergenceScheduler(ctx, svc)
		}},
		// 启动期一次：比对组件注册版本，把受影响实例标记待重建并入队。
		{Name: "presentation.registry-version", Start: func(ctx context.Context) func() {
			if marked, err := svc.MarkStaleByRegistryVersion(ctx, builder.RegistryVersion()); err != nil {
				logger.Scene("init").Error(err, "自动发布实例组件版本比对失败（不阻断启动）")
			} else if err := publish.RebuildBatch(ctx, svc, marked); err != nil {
				logger.Scene("init").With("count", len(marked)).Error(err, "组件变更后的重建入队失败")
			} else if len(marked) > 0 {
				logger.Scene("init").With("count", len(marked)).With("registryVersion", builder.RegistryVersion()).
					Info("检测到组件已更新：相关自动发布实例已标记待重建并入队")
			}
			return nil
		}},
	}
}
