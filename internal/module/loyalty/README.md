# loyalty 模块 · 积分策略与兑换

[积分服务](service/loyalty_service.go)的 `SavePolicy` 维护策略，`ApplyOrder`、`SyncPending` 处理订单与待同步数据，`Redeem` 与 `ExpireDue` 分别处理兑换和到期。

`LoyaltyDeps.Orders` 通过[订单契约](../order/contract/benefit_facts.go)接收订单服务，`SyncPending` 调用 `PendingBenefitFacts` 和 `ConfirmBenefitFacts`。增减依赖时按[接入示例](../../../docs/guide/modules.md#需要额外依赖时)更新并核对[生成的接线](../../routers/wiring_gen.go)。

后台任务 `loyalty.orders` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/loyalty_router.go) · [后台模板](../../templates/admin/loyalty/) · [相关测试](../../../public/test/loyalty/feature/)
