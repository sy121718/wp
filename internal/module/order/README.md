# order 模块

- 入口：`inbound/http/order_router.go`（`NewOrderModule` 装配路由与任务）
- 后台任务：`inbound/tasks/`（由组合根统一启停）。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`basic.go`、`currency.go`、`data_source.go`、`order_service.go`、`order_shipment.go`、`order_write.go` 等 8 个文件
- `dto/`：`aftersale_req.go`、`currency_rate_resp.go`、`discount_rule_req.go`、`discount_rule_resp.go`、`order_address_req.go`、`order_admin_create_form_req.go` 等 47 个文件
- `enums/`：`order_enums.go`、`permission_codes.go`
- `model/`：`coupon_audit_model.go`、`coupon_model.go`、`currency_rate_model.go`、`discount_rule_model.go`、`order_basic_model.go`、`order_carrier_model.go` 等 29 个文件
- `service/`：`aftersale.go`、`aftersale_warehouse.go`、`coupon.go`、`coupon_bulk.go`、`currency_rate.go`、`discount_rule.go` 等 30 个文件
