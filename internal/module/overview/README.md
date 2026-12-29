# overview 模块 · 库存与采购概览

[查询参数](dto/overview_query_req.go)与下方路由处理器直接组合[工程](../project/contract/)、[库存](../inventory/contract/)和[采购](../purchase/contract/)只读接口，无独立服务或数据表。仓库概览位于 `/admin/inventory/overview`，采购概览位于 `/admin/inventory/purchases/overview`，未结与逾期账单由其 `/bills` 子路径按需加载。

在[主路由](../../routers/modules.go)登记 `overviewhttp.Manifest()`。[生成的接线](../../routers/wiring_gen.go)按 `OverviewDeps` 注入工程、库存和采购的只读接口。

[HTTP 路由](http/overview_router.go) · [后台模板](../../templates/admin/overview/) · [相关测试](http/overview_purchase_test.go)
