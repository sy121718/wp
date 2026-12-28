# payment 模块 · 支付与退款

[支付服务](service/payment.go)与[交易记录](service/transaction.go)管理支付过程，回跳查[返回处理](service/return.go)，退款查[退款服务](service/refund.go)。订单状态联动见[订单支付](../order/service/order_payment.go)。

[HTTP 路由](inbound/http/payment_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/payment/) · [相关测试](../../../public/test/payment/feature/)
