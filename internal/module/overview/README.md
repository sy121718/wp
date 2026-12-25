# overview 模块

- 定位：只读后台概览 BFF（无 `service`、无 `model`、无自有数据表、无事务）。
- 入口：`inbound/http/overview_router.go`（`NewOverviewModule` 装配路由，仅消费 `project` / `inventory` / `purchase` 三个模块的只读 `contract`）。
- 路由：
  - `GET /inventory/overview`（仓库概览整页）
  - `GET /inventory/purchases/overview`（采购概览整页）
  - `GET /inventory/purchases/overview/bills`（采购概览「未结与逾期账单」懒加载片段）
- 不变量：只做请求绑定、工程范围选择、缺省时间区间补全与跨模块只读统计结果编排；不写库、不取词、不拼 HTML。

## 文件地图
- `dto/overview_query_req.go`：查询参数 `OverviewQuery` 及三个页面/片段响应对象。
- `inbound/http/manifest.go`：模块自包含声明（无表、无独立词条分片）。
- `inbound/http/overview_router.go`：模块装配、路由注册与只读编排处理器。
- `inbound/http/overview_failure_test.go` / `overview_purchase_test.go` / `route_port_testmain_test.go`：处理器与路由测试。
