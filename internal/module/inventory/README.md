# inventory 模块 · 仓库与库存

[仓库](service/inventory_warehouse.go)、[批次](service/inventory_batch.go)与[库存](service/inventory_stock.go)管理存量。订单占用查[预留](service/inventory_stock_reserve.go)，采购入库查[采购收货](../purchase/service/purchase_receipt.go)，发货与退回查[出库单](service/inventory_outbound.go)，仓间流转查[调拨](service/inventory_transfer.go)，差异查[批次核对](service/inventory_batch_reconcile.go)。

[HTTP 路由](inbound/http/inventory_router.go) · [模块契约](contract/) · [后台模板](../../templates/admin/inventory/) · [相关测试](../../../public/test/inventory/feature/)
