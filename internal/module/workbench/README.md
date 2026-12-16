# workbench 模块

- 入口：`inbound/http/workbench_router.go`（`NewWorkbenchModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。
- 特例：workbench 是可视化编辑器应用侧装配聚合器，无自有表；编辑器本体在 `pkg/builder/editor`，模板片段输出在 `render/`，模板渲染在前端工具层或 `inbound/http`。

## 文件地图
- `dto/`：`article_search_req.go`、`article_search_resp.go`、`canvas_resp.go`、`dashboard_resp.go`、`diagnostics_req.go`、`draft_req.go` 等 12 个文件
- `enums/`：`preview_error.go`、`workbench_enums.go`、`workbench_ui_enums.go`
- `service/`：`block_preview.go`、`dashboard_trend.go`、`l10n_edit.go`、`workbench.go`、`workbench_service.go`
