package webhookhttp

import (
	"context"

	"gorm.io/gorm"

	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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

// WebhookConfig 是 webhook 模块构造自身所需的依赖。
type WebhookConfig struct {
	DB     *gorm.DB
	Secret string
}

// WebhookModule 是 webhook 模块的装配结果。
type WebhookModule struct {
	Service *webhookservice.Service

	secret string
	tasks  []lifecycle.BackgroundTask
}

// NewWebhookModule 构造 webhook 服务。
func NewWebhookModule(c WebhookConfig) *WebhookModule {
	svc := webhookservice.NewService(c.DB, c.Secret)
	return &WebhookModule{
		Service: svc,
		secret:  c.Secret,
		tasks:   BackgroundTasks(svc),
	}
}

// Setup 挂载 webhook 的 HTTP 入口。
func (m *WebhookModule) Setup(p *platform.Platform) {
	SetupWebhookRoutes(p.API, m.Service)
}

// RegisterTaskHandlers 登记 webhook 队列处理器。
func (m *WebhookModule) RegisterTaskHandlers(db *gorm.DB) {
	webhookservice.RegisterWebhookTaskHandler(db, m.secret)
}

// Tasks 交出 webhook 的后台循环。
func (m *WebhookModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
