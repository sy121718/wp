package webhookhttp

import (
	"context"

	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
)

// SetupWebhookRoutes 只挂端点：端点管理与事件派发是同一服务的两个面，
// 服务实例由应用启动层构造后传入。
func SetupWebhookRoutes(g *mw.RouteGroup, svc *webhookservice.Service) {
	if g == nil || svc == nil {
		return
	}
	h := NewHandle(svc)
	group := g.Group("/webhook")

	group.GET("/endpoint/list", h.EndpointList)
	group.POST("/endpoint/save", h.EndpointSave)
	group.POST("/endpoint/delete", h.EndpointDelete)
	group.POST("/endpoint/status", h.EndpointStatus)

	group.GET("/delivery/list", h.DeliveryList)
	group.POST("/delivery/retry", h.DeliveryRetry)
}

// BackgroundTasks 交出投递重试循环；启动与停止由应用启动层统一负责。
func BackgroundTasks(svc *webhookservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{Name: "webhook.replay", Start: func(ctx context.Context) func() {
			return webhookservice.StartWebhookReplayScheduler(ctx, svc)
		}},
	}
}
