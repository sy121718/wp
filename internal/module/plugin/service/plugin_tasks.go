package pluginservice

import (
	"context"

	"go_wp/pkg/lifecycle"
)

// BackgroundTasks 交出插件巡检循环，由启动层统一启停。
func BackgroundTasks(svc *Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{Name: "plugin.patrol", Start: func(ctx context.Context) func() {
		return StartPluginPatrolScheduler(ctx, svc)
	}}}
}
