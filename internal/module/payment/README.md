# payment 模块

- 入口：`inbound/http/payment_router.go`（`NewPaymentModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`payment.go`
- `dto/`：`channel_req.go`、`payment_req.go`、`payment_resp.go`
- `enums/`：`payment_enums.go`
- `model/`：`payment_channel_model.go`、`payment_transaction_model.go`、`payment_webhook_log_model.go`、`setting_audit_log_model.go`
- `service/`：`admin.go`、`mock.go`、`payment.go`、`refund.go`、`return.go`、`transaction.go`
- `outbound/`：`action.go`、`currency.go`、`gateway.go`
