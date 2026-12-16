# media 模块

- 入口：`inbound/http/media_router.go`（`NewMediaModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`media_service.go`
- `dto/`：`media_page_resp.go`、`media_req.go`、`media_resp.go`
- `enums/`：`media_enums.go`、`permission_codes.go`
- `model/`：`attachment_model.go`、`file_category_model.go`、`media_ref_model.go`、`media_variant_model.go`
- `service/`：`media.go`、`media_export_text.go`、`media_reconcile.go`、`media_service.go`、`media_variant.go`
