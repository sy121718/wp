# content 模块

- 入口：`inbound/http/content_router.go`（`NewContentModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`article_option.go`、`content_service.go`、`data_source.go`、`public_search.go`、`search.go`
- `dto/`：`article_category_req.go`、`article_category_resp.go`、`article_form_req.go`、`article_page_resp.go`、`article_settings_resp.go`、`article_translations_resp.go` 等 10 个文件
- `enums/`：`content_admin_enums.go`、`content_enums.go`、`content_labels.go`、`permission_codes.go`
- `model/`：`content_model.go`、`content_settings_model.go`、`l10n_directory_model.go`
- `service/`：`content_article_option.go`、`content_public_search.go`、`content_registry.go`、`content_service.go`、`content_settings.go`、`content_source.go` 等 8 个文件
