package webhookcontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapEndpointService wiring.Key = "webhook.EndpointService"

// CapDispatcher 是同一服务的事件派发面（order 等写链路按它派发领域事件）。
const CapDispatcher wiring.Key = "webhook.Dispatcher"
