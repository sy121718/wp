# Stage F：经营总览驾驶舱 & 全域五概览零漂移终验 施工任务书

> 历史方案。下文保留当时的任务范围和文件名。现行资源与授权见[资源表](../public/schema/tables/sys_resource.sql)和[鉴权指南](guide/auth-and-site-face.md)。

> **前置状态**：R0、Stage A–E、订单工作台、支付模块、模型层结构治理、后台模板三分层迁移均已签收并合入本地 `main`（`HEAD = 6b03a3e90`），全仓模板与架构门禁已全绿。
> **架构总则**：严格遵守 [AGENTS.md](../AGENTS.md) 与 [internal/templates/CLAUDE.md](../internal/templates/CLAUDE.md)。不保留兼容层/双轨实现，不放宽任何门禁。
> **并行隔离红线**：严禁改动 `pkg/builder/**`、`internal/builder/**`、`internal/module/workbench/**`（含 `/admin` 仪表盘与 `admin/dashboard.html`）、`re`、`sys` 及其他无关未提交文件；最终按精确文件清单逐个 `git add` 提交。

---

## 一、核心目标与模块边界

本阶段交付电商主线的收官里程碑，完成三件事：
1. **新建经营总览驾驶舱（`GET /admin/overview`）**：在 `internal/module/overview` 内建立只读聚合服务与页面，汇总订单、商品、仓库、采购四大域与站点主币种事实，提供时间窗与上期环比、四张核心 KPI 卡、全域七项待办条及四域经营速览。
2. **修齐既有四类子概览的 5 处现存口径缺口**：消除仓库概览各仓出库恒为 0、采购概览权限错配与吞错、订单概览缺环比与更正记录清单、商品概览菜单词条重名与未配置计数截断、五概览默认时间窗分裂等问题。
3. **五概览跨域零漂移终验**：以同一组固定真库测试数据集（含已完结/未完结、部分退货/报废、带支付渠道手续费的外币订单、外币采购与汇兑差异、多仓出库、动态库存预警、套装订单、更正版本、改基础数据验证）逐项断言经营总览、四类子概览与下钻明细页 **100% 零漂移**。

### 铁律边界
- **`overview` 模块纯只读**：不拥有数据库表、不建 `model/`、不写任何 SQL、不跨模块直查表；只允许在 `internal/module/overview/service/` 聚合消费各域 `contract`（经 `internal/routers/install_commerce.go` 显式注入）。
- **冻结数据口径**：所有历史金额与利润均取单据**当前版本冻结主币种字段**，已结算订单按**原完结日期**归期；基础数据（SKU 名称、商品名/分类、仓库成本、汇率表新增）变更**不得回溯**改变历史概览数字。
- **已结算与预估绝不相加**：订单概览与经营总览严守「已结算（已完结冻结）」与「预估（未完结）」完全隔离；经营总览 KPI 卡全部采用**已结算口径**，库存预警为唯一实时指标且页面明确标注「实时」。
- **时间区间与分桶铁律**：全仓五概览统一采用 **UTC 左闭右开 `[fromAt, toAt)`**；SQL 时间分桶一律 `AT TIME ZONE 'UTC'`，不得受会话时区漂移。
- **后台模板三分层**：`internal/templates/admin/overview/` 顶层只放继承 `../layout.html` 的完整页（`business_overview.html`、`warehouse_overview.html`、`purchase_overview.html`），复用筛选条/KPI/待办/SVG 片段统一归入 `internal/templates/admin/overview/components/`，引用全局部件用 `../../partials/...`。
- **控制器与词条红线**：新增/修改控制器遵守 [控制器分层判据](../AGENTS.md#分层判据)；所有新增 UI / 错误词条 key 必须为 **1–15 位扁平 ASCII 字母数字（首字符字母，无点号无下划线）**，中英文成对入库。

---

## 二、统一时间窗与上期环比契约（五概览共用）

在 `internal/module/overview/service/range.go`（或适合各域复用的公共无业务依赖时间工具，不得让 `pkg` import `internal`）统一时间窗解析规则，并同步对齐五类概览的 `from`/`to` 口径：

| 参数 | 说明 |
|---|---|
| `project` | 工程 ID；空则通过 `projectcontract.PickSelected` 自动选默认工程 |
| `preset` | 快捷时间窗：`today`（UTC 当日）/ `7d`（含今天共 7 自然日）/ `30d`（含今天共 30 自然日，**经营总览默认**）/ `month`（UTC 本月 1 日至今天）/ `custom`（使用显式 `from`/`to`） |
| `from` / `to` | `YYYY-MM-DD`（闭区间语义，内部转为 UTC `[from 00:00:00, to+1d 00:00:00)`） |
| 上期环比区间 | 设本期自然日天数为 `D = days(from, to)`，上期为 `[from - D days, from)`（严格等长、无重叠） |

- **环比计算**：`DeltaPct = (Current - Previous) / |Previous| * 100`；当 `Previous == 0` 时返回 `HasPrev = false`（模板显示「—」或「新增」，不出现 `NaN`/`Inf`）。
- **下钻透传铁律**：从经营总览点击任何 KPI 卡、子概览入口或列表下钻链接，必须原样透传 `project`、`from`、`to`（及适用时的 `preset` / 状态参数），保证点进去的行数与口径与卡片一致。

---

## 三、既有四类子概览缺口收口（必须与经营总览一并交付）

摸底已核实以下 5 处现存缺口，必须同步修复：

### 3.1 仓库概览（`inventory` + `overview`）
1. **修复各仓周期出库恒为 0**：[inventory_overview_model.go](../internal/module/inventory/model/inventory_overview_model.go) 的 `WarehouseStockOverviewRows` 当前未接收 `from, to` 也未聚合出库流水，导致 `WarehouseOutStats.PeriodOut`、`OutSharePct`、`PeriodOutQty` 恒为 0。改为接收 `(ctx, projectID, fromAt, toAt)`，按 `inventory_stock_movements`（`direction = 'out'`, `create_time >= from AND create_time < to`）统计各仓真实出库件数，使各仓 `OutSharePct` 之和恒等于 `100%`（有出库时）。
2. **补齐库存损耗（冻结金额）**：在 `inventorycontract.WarehouseOverviewStats` 补充 `LossAmount float64`（主币种）与 `LossQty int`，按 `[fromAt, toAt)` 汇总报废/盘亏出库流水的冻结成本金额（只读已冻结流水字段，不反查当前 SKU 成本）。
3. **补齐仓库待办计数**：在 `WarehouseOverviewStats`（或同契约新增只读方法 `WarehouseTodos(ctx, projectID)`）补充三项实时待办计数：
   - `PendingOutboundCount`（待出库包裹数，对应 `/admin/inventory/outbound`）
   - `PendingReturnInboundCount`（待退货入库单数，对应 `/admin/inventory/return-inbound`）
   - `PendingTransferReceiveCount`（待签收调拨单数，对应 `/admin/inventory/transfers`）
4. **模板补齐**：[warehouse_overview.html](../internal/templates/admin/overview/warehouse_overview.html) 接入统一时间窗筛选条（回显 `from`/`to`/`preset`）、展示「库存损耗」卡片、为实时预警保留明确「实时」标记并补齐下钻链接（预警清单、待出库、待退货入库、库存调拨）及各仓出库占比服务端 SVG 条形图。

### 3.2 采购概览（`purchase` + `overview`）
1. **修复权限错配与吞错**：
   - 在 `sys_permission.sql`、`sys_casbin_rule.sql`、`sys_menu_permission.sql` 补齐 `inventory:purchase_overview`（`GET /admin/inventory/purchases/overview`），将 [overview_router.go](../internal/module/overview/inbound/http/overview_router.go) 第 58 行改为 `mw.PageAuthz("/admin/inventory/purchases/overview")`；
   - `PurchaseOverviewPage` 不再忽略 `h.purchase.PurchaseOverview` 的 error，返回错误走 `pageview.FailStatus`（或 `FailScene`），并将 `From`/`To`/`Preset` 传入 `PurchaseOverviewPageResp`。
2. **口径修正与待办计数**：
   - [purchase_overview.go](../internal/module/purchase/service/purchase_overview.go) 中 `FXDiffTotal` 改为按 `[fromAt, toAt)` 过滤付款日期（不再无条件扫 5000 条全量历史），且 `parsePurchaseRange` 与统一 UTC 整日左闭右开规则对齐；
   - `purchasecontract.PurchaseOverviewStats` 补充 `DueSoonCount int`、`OverdueCount int`（与 `PayableAging` 同源的即将到期/已逾期账单条数），供经营总览待办条与采购概览展示；
   - 修正 [purchase_overview.html](../internal/templates/admin/overview/purchase_overview.html) 补齐工程切换与时间窗筛选条、将错误复用的空态文案 `ovNoOut`（「本周期还没有出库记录」）替换为采购专用空态词条，并补齐应付账龄（`/admin/inventory/payables`）下钻链接。

### 3.3 订单概览与更正记录（`order` + `correction`）
1. **更正框架范围读口**：在 [correction_service.go](../internal/module/correction/contract/correction_service.go) 的 `Service` 接口新增只读方法：
   ```go
   ListByRange(ctx context.Context, projectID, docType string, from, to time.Time, limit int) ([]*Version, error)
   ```
   按工程 + 单据类型（如订单更正类型）+ 时间窗 `[from, to)` 倒序返回更正版本列表（包含 `DocID`、`Version`、`Before`、`After`、`Diff`、`Reason`、`OperatorName`、`CreateTime`）。
2. **订单概览补齐上期环比、更正记录与待完结跳转**：
   - `OrderOverview` 计算同长度上期已结算汇总并输出环比（净利润、销售额、订单数、毛利率）；
   - 通过 `s.corrections.ListByRange(...)` 加载周期内已完结订单更正记录（展示单据标识、版本号、变更前后差额、原因、操作人与时间），在 [order_overview.html](../internal/templates/admin/order/order_overview.html) 单列「更正记录」卡片；
   - 保留已结算 vs 预估完全隔离展示，补充待完结订单快捷入口。
3. **对外暴露只读统计契约**：新建 `internal/module/order/contract/overview_stats.go`（`OverviewStatsReader`），由 `order/service` 实现并在 `install_commerce.go` 注入 `overview` 模块，返回：
   - 本期与上期**已结算**指标（订单数、净销售额、冻结利润、独立售后调整额、真实净利、毛利率、客单价、环比）与日粒度趋势点；
   - 本期**畅销榜首商品**（`TopProduct`：商品 ID、名称、销量、销售额、冻结毛利，与 `ProductOverview` 同源且套装按套装本身统计）；
   - **订单待办计数**：`PendingProcessCount`（待分包/待处理订单数，对应 `/admin/orders/pending`）、`PendingFinishCount`（已全部发货、无进行中售后且待人工完结订单数）。

### 3.4 商品概览（`order` + `product` + `sys_menus`）
1. **修复菜单词条重名**：`sys_menus.sql` 菜单 `id = 295`（「商品概览」）的 `i18n_key` 当前误写为 `poOvTitle`（采购概览 key），改为独立扁平 key `pdOvTitle`（中「商品概览」/ 英 `Product Overview`），同步修复 [order_overview.html](../internal/templates/admin/order/order_overview.html#L25) 按钮词条。
2. **未配置 SKU 精确总数**：在 `product/contract` 新增或扩展只读方法 `CountUnconfiguredSKU(ctx context.Context, projectID string) (int, error)`（与 `ProductOverviewFacts` 同判定口径：存在启用变体但缺 SKU 构成，不受列表分页 200/20 截断影响），同时供商品概览与经营总览待办条消费，保证零漂移。
3. **时间窗统一**：商品概览 [product_overview.html](../internal/templates/admin/product/product_overview.html) 补齐统一 `preset`/`from`/`to` 筛选透传，确认按销量/销售额/毛利切换排序、套装按套装本身统计、滞销榜与未配置 SKU 列表均正常工作。

---

## 四、经营总览驾驶舱（`GET /admin/overview`）详细设计

### 4.1 后端装配与分层
- **模块目录**（`internal/module/overview/`）：
  - `service/range.go`：统一 UTC 时间窗与上期区间计算、环比 helper。
  - `service/business_overview.go`：只读编排 `ordercontract.OverviewStatsReader`、`productcontract`（未配置 SKU 计数）、`inventorycontract.OverviewStatsReader`、`purchasecontract.OverviewStatsReader`、`fxcontract`（站点主币种只读口）；无工程时返回明确空态 `NoProject: true`。
  - `dto/overview_query_req.go` + `dto/business_overview_resp.go`：请求参数（`Project`, `Preset`, `From`, `To`）与页面响应结构体（禁止 `gin.H`，禁止预翻译文本）。
  - `inbound/http/overview_router.go`：注册 `GET /admin/overview`（`mw.PageAuthz("/admin/overview")`），保留 `/admin/inventory/overview` 与 `/admin/inventory/purchases/overview`；控制器遵守 [分层判据](../AGENTS.md#分层判据)。
- **组合根接线**（[install_commerce.go](../internal/routers/install_commerce.go)）：
  - `OverviewDeps` 注入 `Core`、`Orders`（`w.orders.Service`）、`Products`（`products`）、`Stock`（`inventories`）、`Purchase`（`w.purchases.Service`）、`FX`（`w.fx.Service`）。

### 4.2 页面布局与交互（`internal/templates/admin/overview/business_overview.html`）
严格纯只读，复用 `internal/templates/admin/overview/components/` 片段（如 `range_filter.html`、`delta_badge.html`、`todo_strip.html`），遵守后台三分层目录与公共样式类（无裸表单控件、无未定义 CSS 类、无内联 `<script>`）：

1. **页头与统一时间窗栏**
   - 标题「经营总览」+ 站点主币种徽标；
   - 工程选择器（多工程时显示）+ 预设时间窗按钮组（今天 / 近 7 天 / 近 30 天 / 本月）+ 自定义起止日期 `from`/`to` GET 表单。
2. **四张核心 KPI 卡片（均带同口径跳转与上期环比）**
   - **已结算净利润与毛利率**：展示 `NetProfit`（主币种冻结利润 − 独立售后调整）、毛利率 `Margin%`、上期环比徽标 → 跳转 `/admin/orders/overview?project=...&from=...&to=...`
   - **成交单量与客单价**：展示已结算订单数 `SettledOrders`、客单价 `AOV`、上期环比徽标 → 跳转 `/admin/orders/completed?project=...&from=...&to=...`
   - **畅销榜首商品**：展示本期榜首商品名（套装按套装本身）、销量与销售额（无数据时显示空态）→ 跳转 `/admin/products/overview?project=...&from=...&to=...`
   - **实时库存预警**：明确标注「实时」徽标，展示预警总数与「缺货 / 低库存 / 积压」三档细分计数 → 跳转 `/admin/inventory/alerts?project=...`
3. **全域待办条（7 项真实计数，全部可点击直达）**
   - 待分包/待处理订单 → `/admin/orders/pending?project=...`
   - 待出库包裹 → `/admin/inventory/outbound?project=...`
   - 待退货入库 → `/admin/inventory/return-inbound?project=...`
   - 待完结订单 → `/admin/orders/pending?project=...`
   - 待签收调拨 → `/admin/inventory/transfers?project=...`
   - 应付即将到期 / 已逾期（显示条数与金额）→ `/admin/inventory/payables?project=...`
   - 未配置 SKU 的商品 → `/admin/products/overview?project=...#unconfigured`（或 `/admin/products?project=...`）
4. **四域经营速览区（服务端 SVG + 子概览直达）**
   - **订单利润趋势**（服务端 SVG 共轴趋势图，已结算主币种，带「订单概览」直达按钮）；
   - **仓库与损耗速览**（库存总货值、周期出库件数、库存损耗金额、各仓出库占比条，带「仓库概览」直达按钮）；
   - **采购与应付速览**（本期采购额、应付余额、逾期金额、汇兑差异，带「采购概览」直达按钮）；
   - **商品速览入口**（榜首与未配置 SKU 提示，带「商品概览」直达按钮）。
5. **无工程空态**：使用全局 `emptyState` 引导先创建工程，不渲染全 0 数据卡片。

---

## 五、Schema、菜单、权限与词条台账（基于 `HEAD = 6b03a3e90` 实查 ID）

> 执行前请再次确认各文件末尾最大 ID；以下均按 `HEAD = 6b03a3e90` 顺延，并更新每个表末尾的 `setval`。

| 文件 | 变更内容 |
|---|---|
| `public/schema/tables/sys_menus.sql` | 1) 新增 `id = 310`：`overview:business`、「经营总览」、`parent_id = 0`、`type = 2`、`path = '/admin/overview'`、`icon = 'chart-bar'`、`sort = 1`（紧随仪表盘 `115`）、`i18n_key = 'ovBizTitle'`；<br>2) 修正 `id = 295`（商品概览）`i18n_key`：`poOvTitle` → `pdOvTitle`；<br>3) 保留并校验 `setval`。 |
| `public/schema/tables/sys_permission.sql` | 新增 `id = 747`（`overview:business`, `GET /admin/overview`, category `'overview'`）与 `id = 748`（`inventory:purchase_overview`, `GET /admin/inventory/purchases/overview`, category `'inventory'`）；更新 `setval`。 |
| `public/schema/tables/sys_casbin_rule.sql` | 新增 `id = 8422`（`'p', '1', '/admin/overview', 'GET', 'overview:business'`）与 `id = 8423`（`'p', '1', '/admin/inventory/purchases/overview', 'GET', 'inventory:purchase_overview'`）；更新 `setval`。 |
| `public/schema/tables/sys_menu_permission.sql` | 新增 `id = 286`（`menu_id = 310`, `'overview:business'`）与 `id = 287`（`menu_id = 273`, `'inventory:purchase_overview'`）；更新 `setval`。 |
| `public/schema/tables/sys_i18n/overview.sql` | 新建词条文件（`sys_i18n` 目录自动加载，无需改 `order.txt`），ID 从 `17492` 起顺延（当前全库最大 `17491` 在 `mail.sql`）；所有新增 key 严格 **1–15 位扁平 ASCII 字母数字**，zh-CN 与 en-US 成对补齐（含 `ovBizTitle`、`pdOvTitle` 及本阶段所有新增标签与空态文案）。 |

---

## 六、终验测试矩阵（PostgreSQL 真库 + 零漂移断言 + 浏览器走查）

在 `public/test/overview/feature/` 下建立真库集成测试，构造**同一份固定测试数据集**，覆盖以下全部验收项：

1. **固定数据集手工口径核对**：
   - 包含：已完结外币订单（含支付渠道手续费 + 客户运费 + 优惠）、未完结已付款订单（验证预估不混入已结算）、部分退货（良品回库 + 坏品报废损耗）、套装订单（验证商品概览与榜首按套装本身统计，仓库出库流水天然含套装展开 SKU）、外币采购单 + 收货 + 账单 + 不同汇率付款（产生汇兑差异与应付账龄：未到期/即将到期/逾期）、多仓出库（验证各仓出库占比总和 = `100%`）、触发动态预警的 SKU（缺货/低库存/积压）、未配置 SKU 的商品、待出库/待退货入库/待签收调拨。
2. **五概览零漂移断言**：
   - 经营总览 4 张 KPI 卡数值 === 订单概览（已结算净利/毛利率/单量/客单价）、商品概览（榜首商品）、仓库概览（实时三级预警总数）对应数值；
   - 经营总览 7 项待办计数 === 对应明细页/接口真实记录数；
   - 经营总览上期环比 === 按等长前周期手工计算值；
   - 仓库概览 `PeriodOutQty` === 各仓 `PeriodOut` 之和，且各仓 `OutSharePct` 之和 === `100.0`（误差 `< 0.1`）。
3. **基础数据不回溯断言**：
   - 在汇率表追加新汇率、修改 SKU 名称、修改商品名称与分类、执行一次成本重估单后，重新请求五个概览接口，**所有历史已冻结数字（已结算净利、历史出库成本、采购汇兑差异、历史损耗）100% 不变**。
4. **更正版本联动与可追溯断言**：
   - 通过更正框架授权更正一张已完结订单的成交单价后：
     - 订单概览与经营总览的已结算利润同步按新版本变化且两者仍保持零漂移；
     - 订单概览「更正记录」卡片出现该次更正记录及差额；
     - 仓库出库单与历史库存流水不受影响。
5. **权限与空态测试**：
   - 无 `overview:business` 权限访问 `GET /admin/overview` 返回 `403`；
   - 无 `inventory:purchase_overview` 权限访问 `GET /admin/inventory/purchases/overview` 返回 `403`；
   - 无工程时渲染引导空态，不展示虚假全 0 数据。
6. **多视口渲染走查（Chromium 或真实 HTML 渲染断言）**：
   - 验证 `/admin/overview`、`warehouse_overview`、`purchase_overview`、`order_overview`、`product_overview` 在 1440 / 768 / 375 视口无 JS 报错、无溢出坏版、所有下钻链接均带 `project`/`from`/`to` 参数且可正常打开。

---

## 七、必过门禁与交付要求

交付前必须全部通过并附上日志路径：
1. `go build ./internal/... ./cmd`
2. `go test -race ./internal/module/overview/... ./internal/module/order/... ./internal/module/inventory/... ./internal/module/purchase/... ./internal/module/correction/... ./internal/module/product/...`
3. `go test -race ./public/test/overview/feature ./public/test/order/feature ./public/test/inventory/feature ./public/test/purchase/feature ./public/test/product/feature ./public/test/payment/feature`
4. `go test ./internal/templates/...`（含 `TestAdminModuleTemplateLayout`、`TestAdminTemplateReferencesResolve`、`TestAdminFormControlBaseCoverageAllMigrated`、`TestCSSClassesUsedButUndefined` 等全包通过）
5. `go test ./public/test/architecture`（全包通过，确认 `overview` 无 model/SQL、控制器符合分层判据）
6. 关键静态门禁脚本：
   - `bash scripts/check-permission-gaps.sh`
   - `bash scripts/check-i18n-keys-seeded.sh`（确认本阶段新增 key 零报错；若仓库存在既有并行轨道 video/timeline 报错，请在报告中明确区分）
   - `bash scripts/check-write-fields.sh`
   - `bash scripts/check-write-attributes.sh`
   - `bash scripts/check-template-presentation.sh`
   - `go test ./public/test/architecture -run TestServiceDBBoundaryGate`
7. **提交规范**：
   - 仅在全量验证通过后，按职责拆分为清晰的本地提交（例如：1. 各域只读概览契约与既有四概览缺口修复；2. 经营总览服务、路由、模板与权限/词条；3. 五概览零漂移真库终验测试）；
   - 严禁 `git add -A`，逐文件暂存，确保不带入任何并行会话改动。
