# purchase 模块

- 入口：`inbound/http/purchase_router.go`（`NewPurchaseModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`overview_stats.go`、`purchase_service.go`
- `dto/`：`page_resp.go`、`purchase_form_req.go`、`purchase_page_resp.go`、`purchase_req.go`、`purchase_resp.go`、`source_form_req.go` 等 8 个文件
- `enums/`：`purchase_enums.go`、`purchase_text_keys.go`
- `model/`：`purchase_bill_model.go`、`purchase_model.go`、`purchase_order_model.go`、`purchase_payment_model.go`、`purchase_receipt_model.go`、`purchase_return_model.go` 等 9 个文件
- `service/`：`purchase_finance.go`、`purchase_finance_stats.go`、`purchase_in_transit.go`、`purchase_order.go`、`purchase_overview.go`、`purchase_return.go` 等 8 个文件
