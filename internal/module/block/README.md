# block 模块

- 入口：`inbound/http/block_router.go`（`NewBlockModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`block_service.go`、`block_usage.go`、`preset.go`
- `dto/`：`block_req.go`、`block_resp.go`
- `enums/`：`block_enums.go`、`permission_codes.go`
- `model/`：`block_model.go`、`l10n_directory_model.go`
- `service/`：`block.go`、`block_action_references.go`、`block_reference_usage.go`、`block_service.go`、`component_interface.go`、`l10n_directory.go` 等 8 个文件
