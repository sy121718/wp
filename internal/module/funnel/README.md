# funnel 模块 · 加购活动与报价

在[活动服务](service/funnel.go)中从 `SaveCampaign` 查活动配置，从 `Quote`、`PostQuote` 查报价，从 `Confirm`、`Decline` 查用户选择，`Reconcile` 处理核对。

[HTTP 路由](inbound/http/funnel_router.go) · [后台模板](../../templates/admin/funnel/) · [相关测试](../../../public/test/cart/feature/subscription_funnel_round2_test.go)
