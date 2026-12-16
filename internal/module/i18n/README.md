# i18n 模块

- 入口：无独立 HTTP 路由，供其他模块经 `contract` 调用。
- 主流程：`inbound/http` 绑定请求 → `service` 校验/事务/聚合 → `model` 读写本模块表；跨模块数据只经 `contract` 一次性批量获取。
- 不变量：service 不取词、不拼界面 HTML、不持有 `*gorm.DB`、不直接生成模板；事务边界与行锁归 service/model；批量写全成或全败；错误 key 与状态码在 `enums` 声明，文案由模板/JSON 出口取词。
- 特例：i18n 是横切查询通道，只有 dto/enums/inbound，无自有表；词条默认源在 `public/lang/`。

## 文件地图
- `dto/`：`i18n_req.go`、`i18n_resp.go`
- `enums/`：`i18n_enums.go`
