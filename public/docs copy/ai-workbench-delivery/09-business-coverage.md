# 工作台业务代办与跨模块分析

## 如何使用

在「我能做什么」查看当前账号的操作。库存、采购和折扣需要选择工程并取消站点限定。邮件活动属于全局，先取消工程和站点选择。订单和流量可以只看所选站点。

可以试问“查看当前工程库存预警，列出可用数量低的 SKU”“创建名为首单九折的折扣，仅限首单优惠 10%，保持停用”“对比最近 7 个完整日和此前 7 日的成交数、净销售额及浏览量，用表格展示趋势”。

新业务写入在完全权限下也会预演并要求确认。先核对目标、数量、金额、适用范围和状态，确认后再查列表。仅查询及无人值守任务不能写入。仅草稿模式限采购草稿、停用折扣和邮件草稿的创建与下列修改。建仓、仓库改名和提交调拨申请需要预演确认或完全权限模式。

## 实际操作目录

表内工作台地址统一省略 `/api/v1` 前缀。读取权限均为 GET，保存权限均为 POST，多项权限同时核验。当前账号还须保有聊天和相应工程、站点访问权限。新增代办路由不接受个人令牌或仅有外部 API 路径直授权的身份。

| 工作台操作 | 后台权限目标 | 范围与结果 |
| --- | --- | --- |
| GET /inventory/warehouses | /api/inventory/warehouse/list | 仓库编码、状态、默认仓和参与销售标记，排除第三方配置 |
| GET /inventory/stocks | /api/inventory/stock/list | 按仓库和 SKU 查询实物、预留、可用数量，每页 30 项 |
| GET /inventory/alerts | /api/inventory/stock/alert | 库存总数、缺货与低库存统计 |
| POST /inventory/warehouses | /api/inventory/warehouse/create | 创建启用的自营可售仓，首仓自动设为默认仓 |
| POST /inventory/warehouses/rename | 仓库列表及 /api/inventory/warehouse/update | 原名匹配才改名 |
| POST /inventory/transfers | 仓库列表、库存列表及 /api/inventory/transfer/create | 单库存项、指定源仓与目标仓，核验可用量后提交待审批申请，不扣库存 |
| GET /purchase/sources | /api/inventory/source/list | 来源编码、名称、类型与状态，每页 30 项，不交付联系方式或配置 |
| GET /purchase | /api/inventory/purchase/list | 单号、状态、进度及草稿备注，每页 30 项 |
| POST /purchase/drafts | 来源列表、仓库列表及 /api/inventory/purchase/create | 指定来源、仓库、单号、单 SKU、数量、十进制单价和三字母币种，保存草稿，不下单或入库 |
| POST /purchase/drafts/remark | 采购单列表及 /api/inventory/purchase/update | 核对原备注，只修改未冻结草稿 |
| GET /discounts | /admin/discounts | 折扣条件、动作和启用状态，enabled 为 false 表示停用 |
| POST /discounts/drafts | /admin/discounts/save | 新建不可叠加的停用折扣，减免 1 至 99 个百分点，可限首单 |
| POST /discounts/drafts/rename | 折扣列表及 /admin/discounts/save | 按 ID 和原名修改停用规则名称 |
| GET /mail/campaigns | /api/mail/campaign/list | 全局活动列表与发送计数，每页 20 项 |
| GET /mail/options | /api/mail/account/list、/api/mail/template/list、/api/mail/segment/list | 可用营销账号、非系统模板、活跃分群的 ID 与名称，分别给总数，每类每页 20 项 |
| POST /mail/drafts | 邮件候选项三项读取权限及 /api/mail/campaign/save | 核验账号、模板与指定分群后保存活动草稿，禁止发送或排期 |
| POST /mail/drafts/subject | 活动列表及 /api/mail/campaign/save | 核对原主题，只改未排期且未启用 A/B 测试的草稿 |
| GET /orders/metrics/daily | /admin/orders | 工程或订单来源站点的 UTC 逐日订单、成交数、净销售额 |

代办通过模块注册的真实路由执行，由工具按路由的请求类型筛选字段。预演到确认间的授权或数据变化可能令提交失败。确认操作绑定当前管理员，按操作编号抢占待确认记录并使用独立幂等键执行。成功或失败以实际业务回执为准。生产装配沿现有 OpenAPI 网关接入权限、审计和幂等中间件。重复点击同一张确认卡不会重放，重新提出请求会生成新的操作。

## 跨模块分析

`business_analysis` 默认取最近 7 个完整 UTC 自然日，可指定 `days` 为 1 到 31 和 `endDate` 为截止日期。结果包含本期、等长前期、本期每日数据与可比较的差额和增幅。基期非正数时不提供变化率。当日尚未结束时应注明数据未完结。

订单来自上述日聚合，成交范围沿用订单模块的成交状态，净销售额按主币分计，扣除退款。流量按本期和前期分别读取原有 `GET /api/v1/analytics/summary`，遵循该端点的授权。访客数区分窗口去重人数和访客人日，口径变化时省略访客差额和增幅。某域无权或读取失败时省略该域指标。没有可用域时调用失败。逐日数据可用首列日期、后续列数值的 Markdown 表格呈现。两域汇总不提供用户级归因。

## 定向验证

仅在项目隔离测试库执行以下命令。

```bash
go test ./public/test/ai/feature -run '^TestWorkbenchBusinessConfirmation$' -count=1
go test ./internal/module/ai/service -run '^TestBusinessAnalysis' -count=1
go test ./pkg/middleware -run '^TestOpenAPIActingAsPermissions$' -count=1
```

测试覆盖预演不写入、确认前撤权、重复确认、旧值冲突、四个业务域读回、调拨未扣库、邮件未排期、同工程不同站点的订单与流量、单域撤权后的分析。测试使用隔离业务样本，不调用外部模型或邮件供应商。
