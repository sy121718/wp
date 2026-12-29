# affiliate 模块 · 推广与佣金

[推广服务](service/affiliate_service.go)中的 `SaveProgram`、`Join`、`SetMember` 管理计划和成员，`Track`、`ApplyOrder` 处理推广追踪和订单归属，`Settle` 处理结算。

`AffiliateDeps.Orders` 通过[订单契约](../order/contract/benefit_facts.go)取得权益消费接口，访客中间件由 `visitorWrites` 提供。依赖来源见[生成的接线](../../routers/wiring_gen.go)。

后台任务 `affiliate.orders` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/affiliate_router.go) · [后台模板](../../templates/admin/affiliate/) · [相关测试](../../../public/test/affiliate/feature/)
