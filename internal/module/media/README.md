# media 模块 · 媒体与衍生资源

[媒体管理](service/media.go)处理资源，[衍生版本](service/media_variant.go)与[优化](service/media_optimization.go)处理不同输出。资源与存储状态不一致时查[核对流程](service/media_reconcile.go)。

[HTTP 路由](inbound/http/media_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/media/) · [相关测试](../../../public/test/media/feature/)
