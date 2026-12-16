# publication 模块

- 入口：`inbound/http/publication_router.go`（`NewPublicationModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`publication_service.go`
- `dto/`：`publication_req.go`、`publication_resp.go`
- `enums/`：`permission_codes.go`、`publication_enums.go`、`publication_receipt_enums.go`
- `model/`：`publication_model.go`、`publication_paths_tx.go`、`publication_route_move_model.go`、`publication_route_tx_model.go`
- `service/`：`publication_feed.go`、`publication_receipt.go`、`publication_route.go`、`publication_route_move.go`、`publication_route_tx.go`、`publication_service.go` 等 9 个文件
