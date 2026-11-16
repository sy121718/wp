package webhookhttp

import (
	"context"

	"go_wp/config"
	webhookcontract "go_wp/internal/module/webhook/contract"
	webhookmodel "go_wp/internal/module/webhook/model"
	webhookservice "go_wp/internal/module/webhook/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[webhookcontract.EndpointService](webhookcontract.CapEndpointService, SetupWebhookRoutes)
	// 端点管理与事件派发是同一个服务的两个面，派发能力复用端点实例，不重复构造。
	wiring.Alias[webhookcontract.Dispatcher](webhookcontract.CapDispatcher, webhookcontract.CapEndpointService)
}

// SetupWebhookRoutes 是 webhook 模块唯一入口：取依赖、构造服务、挂 API、登记投递重试
// 循环，交出端点能力（派发能力是同实例的另一个出口，见 init）。
func SetupWebhookRoutes(caps *wiring.Caps) webhookcontract.EndpointService {
	db := wiring.DB(caps)

	secret := ""
	if v, err := config.GetViper(); err == nil && v != nil {
		secret = v.GetString("app.secret")
	}

	svc := webhookservice.NewService(webhookmodel.NewWebhookModel(db))
	svc.SetCipherSecret(secret)
	var endpoint webhookcontract.EndpointService = svc

	webhookservice.RegisterWebhookTaskHandler(db, secret)

	h := NewHandle(svc)
	g := wiring.AuthorizedAPI(caps).Group("/webhook")

	g.GET("/endpoint/list", h.EndpointList)
	g.POST("/endpoint/save", h.EndpointSave)
	g.POST("/endpoint/delete", h.EndpointDelete)
	g.POST("/endpoint/status", h.EndpointStatus)

	g.GET("/delivery/list", h.DeliveryList)
	g.POST("/delivery/retry", h.DeliveryRetry)

	if _, ok := endpoint.(webhookcontract.Dispatcher); !ok {
		panic("webhook 模块未实现 Dispatcher（事件派发契约），装配缺陷")
	}

	caps.AddTasks(lifecycle.BackgroundTask{Name: "webhook.replay", Start: func(ctx context.Context) func() {
		return webhookservice.StartWebhookReplayScheduler(ctx, svc)
	}})

	caps.Provide(webhookcontract.CapEndpointService, endpoint)
	return endpoint
}
