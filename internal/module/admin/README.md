# admin 模块

- 入口：`inbound/http/admin_router.go`（`SetupRoutes` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`admin_contract.go`
- `dto/`：`admin_drawer_resp.go`、`admin_req.go`、`admin_resp.go`、`datarule_req.go`、`datarule_resp.go`、`menu_req.go` 等 11 个文件
- `enums/`：`admin_enums.go`、`permission_codes.go`
- `model/`：`admin_model.go`、`datarule_domain.go`、`menu_model.go`、`permission_model.go`、`role_model.go`、`rule_assignment_model.go` 等 8 个文件
- `service/`：`admin.go`、`admin_profile.go`、`admin_service.go`、`bulk_delete.go`、`datarule.go`、`menu.go` 等 8 个文件
