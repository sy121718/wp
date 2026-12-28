# imbot 模块 · 即时通信机器人

账号关联查[绑定](service/binding_service.go)，机器人启动、重载和停止查[运行管理](service/runtime_manager.go)，收到消息后查[入站分发](service/inbound_dispatcher.go)，报告查[报告服务](service/report_service.go)。

[HTTP 路由](inbound/http/imbot_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/imbot/) · [相关测试](../../../public/test/imbot/feature/)
