# fx 模块 · 汇率与本位币

从[汇率服务](service/fx_service.go)的 `BaseCurrency`、`RateAt` 查工程本位币和指定时间汇率，从 `SyncOnce`、`ResolvePending` 查同步与待处理记录。后台查询见[页面服务](service/fx_page.go)。

[HTTP 路由](inbound/http/fx_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [汇率设置模板](../../templates/admin/system/fx_settings.html) · [相关测试](../../../public/test/fx/feature/)
