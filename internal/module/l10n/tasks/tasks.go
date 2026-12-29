package l10ntasks

import (
	"context"

	l10nservice "go_wp/internal/module/l10n/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出 AI 预译循环；启动与收尾由应用启动层负责。
func Tasks(svc *l10nservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "l10n.ai-translate", Start: func(ctx context.Context) func() {
			return svc.StartWorkers(ctx)
		}},
		{Name: "l10n.retention", Start: func(ctx context.Context) func() {
			return l10nservice.StartL10nRetentionScheduler(ctx, svc)
		}},
	}
}
