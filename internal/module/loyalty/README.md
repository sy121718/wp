# loyalty 模块 · 积分策略与兑换

[积分服务](service/loyalty_service.go)的 `SavePolicy` 维护策略，`ApplyOrder`、`SyncPending` 处理订单与待同步数据，`Redeem` 与 `ExpireDue` 分别处理兑换和到期。

[HTTP 路由](inbound/http/loyalty_router.go) · [后台模板](../../templates/admin/loyalty/) · [相关测试](../../../public/test/loyalty/feature/)
