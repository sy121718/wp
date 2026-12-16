# inventory 模块

- 入口：`inbound/http/inventory_router.go`（`NewInventoryModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`in_transit.go`、`inventory_service.go`、`outbound.go`、`overview_stats.go`、`product_stock.go`、`sku_stock.go` 等 8 个文件
- `dto/`：`inventory_cost_reval_req.go`、`inventory_import_req.go`、`inventory_outbound_req.go`、`inventory_page_resp.go`、`inventory_reason_form_req.go`、`inventory_req.go` 等 17 个文件
- `enums/`：`inventory_enums.go`、`inventory_text_keys.go`、`permission_codes.go`
- `model/`：`inventory_change_model.go`、`inventory_model.go`、`inventory_outbound_model.go`、`inventory_overview_model.go`、`inventory_reserve_model.go`、`inventory_return_inbound_model.go` 等 11 个文件
- `service/`：`inventory_alert.go`、`inventory_batch_import.go`、`inventory_change.go`、`inventory_cost_reval.go`、`inventory_deduct_priority.go`、`inventory_outbound.go` 等 18 个文件
