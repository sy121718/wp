# purchase 模块 · 采购与收货

从[采购单](service/purchase_order.go)到[在途](service/purchase_in_transit.go)、[收货](service/purchase_receipt.go)和[退货](service/purchase_return.go)追踪实物流转。账单与统计见[财务](service/purchase_finance.go)和[财务统计](service/purchase_finance_stats.go)。

[HTTP 路由](inbound/http/purchase_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/purchase/) · [相关测试](../../../public/test/purchase/feature/)
