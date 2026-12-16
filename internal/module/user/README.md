# user 模块

- 入口：`inbound/http/user_router.go`（`SetupVisitorSessionStore` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`customer_admin.go`、`user_roles.go`、`user_service.go`、`visitor_account.go`
- `dto/`：`customer_admin_req.go`、`customer_admin_resp.go`、`customer_basic_req.go`、`customer_basic_resp.go`、`customer_page_req.go`、`customer_page_resp.go` 等 11 个文件
- `enums/`：`permission_codes.go`、`user_enums.go`
- `model/`：`user_basic_model.go`、`user_model.go`、`user_preference_model.go`、`user_profile_model.go`
- `service/`：`customer_admin.go`、`customer_basic.go`、`user_account.go`、`user_service.go`、`user_session.go`、`user_site.go`
