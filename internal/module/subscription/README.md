# subscription 模块 · 订阅与续期

在[订阅服务](service/subscription.go)中，`SavePlan` 维护方案，`Enroll` 与 `Control` 管理订阅，`NextCycle`、`RunDue` 和 `Renew` 分别处理周期、到期扫描与续期。

`SubscriptionDeps` 声明订单、商品、支付、工程与站点依赖，访客中间件由 `visitorWrites` 提供。依赖来源见[生成的接线](../../routers/wiring_gen.go)。

后台任务 `subscription.renewal` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/subscription_router.go) · [后台模板](../../templates/admin/subscription/) · [相关测试](../../../public/test/cart/feature/subscription_funnel_round2_test.go)
