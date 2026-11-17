package webhooktasks

import (
	"context"

	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
)

// Tasks 交出投递重试循环；启动与停止由应用启动层统一负责。
func Tasks(svc *webhookservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "webhook.replay", Start: func(ctx context.Context) func() {
			return webhookservice.StartWebhookReplayScheduler(ctx, svc)
		}},
	}
}
