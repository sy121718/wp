# funnel 模块 · 加购活动与报价

在[活动服务](service/funnel.go)中从 `SaveCampaign` 查活动配置，从 `Quote`、`PostQuote` 查报价，从 `Confirm`、`Decline` 查用户选择，`Reconcile` 处理核对。

`FunnelDeps` 声明订单、商品、支付、工程与站点依赖，访客中间件由 `visitorWrites` 提供。依赖来源见[生成的接线](../../routers/wiring_gen.go)。

后台任务 `funnel.conversions` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/funnel_router.go) · [后台模板](../../templates/admin/funnel/) · [相关测试](../../../public/test/cart/feature/subscription_funnel_round2_test.go)
