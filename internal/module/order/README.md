# order 模块 · 订单与售后

[购物车定价](service/cart_pricing.go)和[结账报价](service/checkout_quote.go)给出交易结果。后台列表查[列表查询](service/order_list.go)与[生命周期事实](service/lifecycle_facts.go)。写入按[支付](service/order_payment.go)、[履约](service/order_fulfil.go)、[售后](service/aftersale.go)、[原路退款](service/order_original_refund.go)追踪。

[HTTP 路由](inbound/http/order_router.go) · [模块契约](contract/) · [后台任务](inbound/tasks/) · [后台模板](../../templates/admin/order/) · [相关测试](../../../public/test/order/feature/)
