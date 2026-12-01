package webhookhttp

import (
	"gorm.io/gorm"

	"go_wp/internal/appcore"
	webhooktasks "go_wp/internal/module/webhook/inbound/tasks"
	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
)

// WebhookDeps 是 webhook 模块构造与挂载所需的依赖。
type WebhookDeps struct {
	Core   *appcore.Core
	Secret string
}

// WebhookModule 是 webhook 模块的装配结果。
type WebhookModule struct {
	Service *webhookservice.Service

	core   *appcore.Core
	secret string
	tasks  []lifecycle.BackgroundTask
}

// NewWebhookModule 构造 webhook 服务。
func NewWebhookModule(d WebhookDeps) *WebhookModule {
	svc := webhookservice.NewService(d.Core.DB, d.Secret)
	return &WebhookModule{
		Service: svc,
		core:    d.Core,
		secret:  d.Secret,
		tasks:   webhooktasks.Tasks(svc),
	}
}

// Setup 是 webhook 模块唯一入口：端点管理与事件派发的 API 在这里挂完。
func (m *WebhookModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil || m.core.API == nil {
		return
	}
	h := NewHandle(m.Service)
	group := m.core.API.Group("/webhook")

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
