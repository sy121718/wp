# analytics 模块

- 入口：`inbound/http/analytics_router.go`（`NewAnalyticsModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`analytics_service.go`
- `dto/`：`analytics_page_resp.go`、`analytics_req.go`、`analytics_resp.go`
- `enums/`：`analytics_enums.go`、`permission_codes.go`
- `model/`：`analytics_dimension_model.go`、`analytics_model.go`、`analytics_rollup_model.go`
- `service/`：`analytics_buffer.go`、`analytics_collect.go`、`analytics_path_views.go`、`analytics_query.go`、`analytics_service.go`
