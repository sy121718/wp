# l10n 模块

- 入口：无独立 HTTP 路由，供其他模块经 `contract` 调用。
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`contract.go`
- `dto/`：`l10n_req.go`、`l10n_resp.go`
- `enums/`：`l10n_enums.go`
- `model/`：`job_model.go`、`l10n_model.go`、`setting_model.go`、`source_model.go`
- `service/`：`ai_actions.go`、`ai_enqueue.go`、`ai_progress.go`、`ai_retention.go`、`ai_settings.go`、`ai_worker.go` 等 14 个文件
