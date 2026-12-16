# contenttemplate 模块

- 入口：`inbound/http/contenttemplate_router.go`（`NewContentTemplateModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`contenttemplate_service.go`、`document_tx.go`、`template_impact.go`、`template_refs.go`
- `dto/`：`contenttemplate_impact_resp.go`、`contenttemplate_page_resp.go`、`contenttemplate_req.go`、`contenttemplate_resp.go`
- `enums/`：`contenttemplate_enums.go`、`contenttemplate_labels.go`、`permission_codes.go`
- `model/`：`contenttemplate_delete_tx.go`、`contenttemplate_model.go`、`contenttemplate_tx.go`
- `service/`：`contenttemplate.go`、`contenttemplate_action_references.go`、`contenttemplate_delete.go`、`contenttemplate_service.go`、`contenttemplate_tx.go`、`preset.go` 等 8 个文件
