# correction 模块 · 业务更正与冻结

[更正服务](service/correction_service.go)通过 `Register` 接入具体业务，`IsFrozen` 查询冻结状态，`Correct` 与 `History` 处理更正和历史。具体执行见[库存](../inventory/service/inventory_correction.go)与[采购](../purchase/service/purchase_correction.go)。

[HTTP 路由](inbound/http/correction_router.go) · [模块契约](contract/) · [相关测试](../../../public/test/correction/feature/)
