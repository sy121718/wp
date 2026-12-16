# seo 模块

- 入口：`inbound/http/seo_router.go`（`NewSeoModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `dto/`：`seo_conn_test_resp.go`、`seo_job_req.go`、`seo_job_resp.go`、`seo_report_req.go`、`seo_report_resp.go`、`seo_req.go` 等 11 个文件
- `enums/`：`seo_enums.go`
- `model/`：`seo_approval_model.go`、`seo_budget_model.go`、`seo_crawl_model.go`、`seo_index_model.go`、`seo_job_model.go`、`seo_model.go` 等 10 个文件
- `service/`：`google_oauth.go`、`report_catalog.go`、`report_other.go`、`report_run.go`、`report_search.go`、`research_catalog.go` 等 22 个文件
