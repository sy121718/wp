# page 模块

- 入口：`inbound/http/page_router.go`（`NewPageModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`document_conversion.go`、`page_service.go`、`published_locator.go`、`template_refs.go`
- `dto/`：`page_admin_resp.go`、`page_bulk_delete_req.go`、`page_form_req.go`、`page_langs_resp.go`、`page_node_req.go`、`page_publish_req.go` 等 16 个文件
- `enums/`：`page_admin_enums.go`、`page_enums.go`、`page_err_detail.go`、`page_label_enums.go`、`permission_codes.go`
- `model/`：`l10n_directory_model.go`、`page_action_ref_tx.go`、`page_conversion_tx.go`、`page_delete_tx.go`、`page_dependency_lookup_model.go`、`page_dependency_model.go` 等 18 个文件
- `service/`：`diagnose_log.go`、`l10n_directory.go`、`l10n_provider.go`、`page_action.go`、`page_action_references.go`、`page_block_stale.go` 等 27 个文件
