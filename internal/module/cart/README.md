# cart 模块 · 购物车与结账

从[购物车](service/cart.go)查条目，从[结账报价](service/cart_checkout_quote.go)和[结账](service/cart_checkout.go)追踪订单交接。弃购另查[弃购判定](service/cart_abandoned.go)和[召回序列](service/cart_recovery_sequence.go)。

后台任务 `cart.abandoned_recovery` 由模块的 `Tasks()` 提供，随[主路由](../../routers/modules.go)登记，由组合根管理启停。

[HTTP 路由](http/cart_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/cart/) · [相关测试](../../../public/test/cart/feature/)
