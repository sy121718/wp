package projecttasks

import (
	"context"

	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// Tasks 交出启动期一次性的默认主题补齐；失败只记日志、不阻断启动。
func Tasks(svc *projectservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "project.default-themes",
		Start: func(ctx context.Context) func() {
			fixed, err := svc.EnsureDefaultThemes(ctx)
			if err != nil {
				logger.Scene("init").Error(err, "默认主题补齐失败（不阻断启动）")
			} else if fixed > 0 {
				logger.Scene("init").With("count", fixed).Info("已为无主题工程补默认主题（后台风格色值）")
			}
			return nil
		},
	}}
}
