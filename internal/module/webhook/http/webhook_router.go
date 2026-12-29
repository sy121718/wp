package webhookhttp

import (
	webhookenums "go_wp/internal/module/webhook/enums"
	webhookservice "go_wp/internal/module/webhook/service"
	webhooktasks "go_wp/internal/module/webhook/tasks"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/platform"
)

// WebhookDeps 是 webhook 模块构造与挂载所需的依赖。
type WebhookDeps struct {
	Platform *platform.Platform
	Secret   string `wire:"secret"`
}

// WebhookModule 是 webhook 模块的装配结果。
type WebhookModule struct {
	Service *webhookservice.Service

	platform *platform.Platform
	secret   string
	tasks    []lifecycle.BackgroundTask
}

// NewWebhookModule 构造 webhook 服务。
func NewWebhookModule(d WebhookDeps) *WebhookModule {
	svc := webhookservice.NewService(d.Platform.DB, d.Secret)
	return &WebhookModule{
		Service:  svc,
		platform: d.Platform,
		secret:   d.Secret,
		tasks:    webhooktasks.Tasks(svc),
	}
}

// Setup 是 webhook 模块唯一入口：端点管理与事件派发的 API 在这里挂完。
func (m *WebhookModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	h := NewHandle(m.Service)
	group := m.platform.API.Group("/webhook").Scene("webhook").JSON()

	group.GET("/endpoint/list", h.EndpointList)
	group.POST("/endpoint/save", h.EndpointSave).OnSuccess(webhookenums.MsgSaveSuccess)
	group.POST("/endpoint/delete", h.EndpointDelete).OnSuccess(webhookenums.MsgDeleteSuccess)
	group.POST("/endpoint/status", h.EndpointStatus).OnSuccess(webhookenums.MsgStatusSuccess)

	group.GET("/delivery/list", h.DeliveryList)
	group.POST("/delivery/retry", h.DeliveryRetry).OnSuccess(webhookenums.MsgRetryQueued)
}

// RegisterTaskHandlers 登记 webhook 队列处理器。
func (m *WebhookModule) RegisterTaskHandlers() {
	m.Service.RegisterTaskHandler()
}

// Tasks 交出 webhook 的后台循环。
func (m *WebhookModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
