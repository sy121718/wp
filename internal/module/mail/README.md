# mail 模块

- 入口：`inbound/http/mail_router.go`（`NewMailModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`mail_service.go`、`product_card_port.go`
- `dto/`：`mail_account_req.go`、`mail_account_resp.go`、`mail_automation_req.go`、`mail_automation_resp.go`、`mail_campaign_req.go`、`mail_campaign_resp.go` 等 17 个文件
- `enums/`：`mail_enums.go`、`mail_err_detail.go`、`mail_run_text.go`、`mail_status_labels.go`、`mail_ui_labels.go`、`permission_codes.go`
- `model/`：`mail_account_model.go`、`mail_automation_model.go`、`mail_marketing_model.go`、`mail_segment_model.go`
- `service/`：`automation_definition.go`、`mail_abtest.go`、`mail_account.go`、`mail_account_config.go`、`mail_automation.go`、`mail_automation_conditions.go` 等 36 个文件
