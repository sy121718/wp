package webhookhttp

import (
	"gorm.io/gorm"

	webhooktasks "go_wp/internal/module/webhook/inbound/tasks"
	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/platform"
)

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
		tasks:   webhooktasks.Tasks(svc),
	}
}

// Setup 是 webhook 模块唯一入口：端点管理与事件派发的 API 在这里挂完。
func (m *WebhookModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil || p.API == nil {
		return
	}
	h := NewHandle(m.Service)
	group := p.API.Group("/webhook")

	group.GET("/endpoint/list", h.EndpointList)
	group.POST("/endpoint/save", h.EndpointSave)
	group.POST("/endpoint/delete", h.EndpointDelete)
	group.POST("/endpoint/status", h.EndpointStatus)

	group.GET("/delivery/list", h.DeliveryList)
	group.POST("/delivery/retry", h.DeliveryRetry)
}

// RegisterTaskHandlers 登记 webhook 队列处理器。
func (m *WebhookModule) RegisterTaskHandlers(db *gorm.DB) {
	webhookservice.RegisterWebhookTaskHandler(db, m.secret)
}

// Tasks 交出 webhook 的后台循环。
func (m *WebhookModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
