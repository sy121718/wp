# subscription 模块 · 订阅与续期

在[订阅服务](service/subscription.go)中，`SavePlan` 维护方案，`Enroll` 与 `Control` 管理订阅，`NextCycle`、`RunDue` 和 `Renew` 分别处理周期、到期扫描与续期。

[HTTP 路由](inbound/http/subscription_router.go) · [后台模板](../../templates/admin/subscription/) · [相关测试](../../../public/test/cart/feature/subscription_funnel_round2_test.go)
