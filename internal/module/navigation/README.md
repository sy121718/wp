# navigation 模块

- 入口：`inbound/http/navigation_router.go`（`NewNavigationModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`navigation_service.go`、`navigation_translation.go`
- `dto/`：`navigation_page_resp.go`、`navigation_req.go`、`navigation_resp.go`、`navigation_update_req.go`
- `enums/`：`navigation_enums.go`、`navigation_enums_source.go`、`navigation_enums_translation_write.go`、`permission_codes.go`
- `model/`：`l10n_directory_model.go`、`navigation_errors.go`、`navigation_model.go`、`navigation_translation_tx.go`、`navigation_write_tx.go`
- `service/`：`l10n_directory.go`、`l10n_provider.go`、`navigation.go`、`navigation_add_sources.go`、`navigation_bulk_reject.go`、`navigation_ports.go` 等 10 个文件
