# webhook 模块

- 入口：`inbound/http/webhook_router.go`（`NewWebhookModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`webhook_service.go`
- `dto/`：`webhook_req.go`、`webhook_resp.go`
- `enums/`：`permission_codes.go`、`webhook_delivery_err.go`、`webhook_enums.go`
- `model/`：`webhook_model.go`
- `service/`：`webhook_delivery.go`、`webhook_endpoint.go`、`webhook_service.go`
