# livechat 模块 · 在线客服

[访客会话](service/visitor_service.go)接收访客请求，[分配](service/routing_service.go)处理路由，[坐席服务](service/agent_service.go)处理人工接管和交回智能助手。接待配置查[设置](service/settings_service.go)。

[HTTP 路由](inbound/http/livechat_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/livechat/) · [相关测试](../../../public/test/livechat/feature/)
