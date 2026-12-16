# masterdata 模块

- 入口：`inbound/http/masterdata_router.go`（`NewMasterDataModule` 装配路由与任务）
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。

## 文件地图
- `contract/`：`masterdata_service.go`
- `dto/`：`masterdata_page_resp.go`、`masterdata_req.go`、`masterdata_resp.go`
- `enums/`：`masterdata_enums.go`、`permission_codes.go`
- `model/`：`masterdata_model.go`
- `service/`：`masterdata_query.go`、`masterdata_record.go`、`masterdata_service.go`
