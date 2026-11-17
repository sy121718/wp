package buildtasks

import (
	"context"

	buildservice "go_wp/internal/module/build/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出构建 worker 循环；启动与收尾由应用启动层负责。
func Tasks(svc *buildservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "build.workers", Start: func(ctx context.Context) func() {
			return svc.StartWorkers(ctx, 2)
		}},
	}
}
