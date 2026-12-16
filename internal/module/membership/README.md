# membership 模块

- 入口：`inbound/http/membership_router.go`（`NewMembershipModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`membership_service.go`
- `dto/`：`membership_option_resp.go`、`membership_page_resp.go`、`membership_req.go`、`membership_resp.go`
- `enums/`：`membership_enums.go`、`permission_codes.go`
- `model/`：`membership_assignment_model.go`、`membership_entitlement_model.go`、`membership_model.go`、`membership_tier_model.go`
- `service/`：`membership.go`、`membership_service.go`、`membership_tier_crud.go`
