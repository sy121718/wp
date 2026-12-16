# presentation 模块

- 入口：`inbound/http/presentation_router.go`（`NewPresentationModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`detail_template_mode.go`、`page_link.go`、`presentation_service.go`、`publish_attempt.go`、`publish_record.go`、`published_locator.go` 等 7 个文件
- `dto/`：`presentation_req.go`、`presentation_resp.go`、`site_form_req.go`
- `enums/`：`permission_codes.go`、`presentation_enums.go`
- `model/`：`presentation_gc_model.go`、`presentation_locator_model.go`、`presentation_mode_model.go`、`presentation_model.go`、`presentation_public_index.go`、`presentation_publication_model.go` 等 12 个文件
- `service/`：`detail_batch.go`、`detail_switch.go`、`l10n_provider.go`、`presentation_action.go`、`presentation_action_references.go`、`presentation_instance.go` 等 23 个文件
