# project 模块

- 入口：`inbound/http/project_router.go`（`NewProjectModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`locale.go`、`project_service.go`、`shipping_policy.go`、`template_refs.go`、`url_patterns.go`
- `dto/`：`locale_req.go`、`locale_resp.go`、`project_fragment_resp.go`、`project_req.go`、`project_resp.go`、`shipping_policy_resp.go` 等 14 个文件
- `enums/`：`permission_codes.go`、`project_enums.go`、`site_scripts_keys.go`、`theme_settings_label_keys.go`
- `model/`：`locale_model.go`、`project_model.go`、`theme_model.go`、`theme_template_ref_tx.go`
- `service/`：`project.go`、`theme.go`、`theme_exchange.go`、`theme_form.go`、`theme_presets.go`、`theme_template_refs.go` 等 7 个文件
