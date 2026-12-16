# ai 模块

- 入口：`inbound/http/ai_router.go`（`NewAIModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`ai_service.go`
- `dto/`：`ai_action_resp.go`、`ai_embedding_req.go`、`ai_embedding_resp.go`、`ai_fab_form_req.go`、`ai_fab_resp.go`、`ai_page_resp.go` 等 14 个文件
- `enums/`：`ai_msg.go`、`ai_msg_presets.go`、`ai_msg_protocol.go`、`ai_session_enums.go`、`ai_session_msg.go`、`ai_status.go` 等 9 个文件
- `model/`：`ai_access_token_model.go`、`ai_call_log_model.go`、`ai_model.go`、`ai_pending_action_model.go`、`ai_session_model.go`、`ai_tool_call_log_model.go` 等 7 个文件
- `service/`：`ai_catalog.go`、`ai_catalog_presets.go`、`ai_catalog_presets_extra.go`、`ai_chat.go`、`ai_embedding.go`、`ai_openapi_tools.go` 等 16 个文件
- `prompt/`：`prompt.go`
