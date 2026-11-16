package webhookhttp

import (
	webhookcontract "go_wp/internal/module/webhook/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是 webhook 模块的装配入口：构造服务、挂 API、交出端点与派发两份能力，
// 并登记投递重试循环。
//
// 端点管理与事件派发是同一个服务的两个面：订单等写链路按 Dispatcher 派发领域事件。
func Assemble(caps *wiring.Caps) {
	svc, tasks := SetupWebhookRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(webhookcontract.CapEndpointService, svc)
	caps.AddTasks(tasks...)

	dispatcher, ok := svc.(webhookcontract.Dispatcher)
	if !ok {
		panic("webhook 模块未实现 Dispatcher（事件派发契约），装配缺陷")
	}
	caps.Provide(webhookcontract.CapDispatcher, dispatcher)
}
