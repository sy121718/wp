# 订单模块工作台与统一售后重构任务书（一次性落地版）

> **前置条件**：在阶段 E 返工验收通过后的 `main` 基线上执行，一次性改完并交付验收。
> **遵循规则**：全仓唯一规则源 [AGENTS.md](../../AGENTS.md)；继续保持并行会话隔离红线（不碰 `pkg/builder/**`、`internal/builder/**`、`mail`、`contenttemplate`、`project_workbench`、`project_theme_settings`）。

---

## 一、重构目标

彻底终结「所有订单操作混在同一个详情页里」与「按状态混在同一个接口里无法分权」的问题：
1. 按真实电商岗位切出 **3 个独立工作台（独立菜单 + 独立路由 + 独立 Casbin 权限 + 服务端硬锁范围）**：
   - **阶段 1：待处理订单**（跟单 / 运营）—— 合并完全未发货、发货中、已发待完结；
   - **阶段 2：售后单**（客服）—— 统一承接「完结前转入」与「完结后发起」的全部退货退款、仅退款/补差价、换货、补发、赠送；
   - **阶段 3：已完结订单 + 订单概览**（老板 / 财务）—— 专注已冻结订单的利润、成本、毛利率、成本回报率、平均客单价、卖了什么货，支持按 **日 / 周 / 月** 聚合筛选。
2. **全部订单页**保留全量多维筛选，顶部新增 **3 张按权限显隐的快捷跳转卡**（带实时计数），直达三个工作台。
3. **订单详情页彻底瘦身**：按状态只露出当前阶段合法的极简操作（不再堆满 10+ 新旧按钮），利润/成本卡片受独立权限守卫，对客服与跟单完全隐藏。
4. **一次性清掉历史双轨与菜单重名**：删重复旧菜单、退役旧 `/admin/orders/pending-ship` 与旧整页 `/admin/orders/action` 双轨。

---

## 二、菜单、路由与权限最终格局（路径级 Casbin 分权）

### 2.1 订单一级目录（`parent_id = 96`）终态菜单

| 序号 | 菜单名 | 独立路径 | 权限码（四表严格一致） | 适用角色 | 服务端硬锁边界（防改参越权） |
|---|---|---|---|---|---|
| 0 | **订单概览** | `/admin/orders/overview` | `order:overview` | 老板 / 财务 | 已结算（冻结）与预估严格分组不相加；支持日/周/月聚合 |
| 1 | **全部订单** | `/admin/orders` | `order:list` | 老板 / 主管 | 全量检索 + 顶部 3 张按权限显隐的跳转卡 |
| 2 | **待处理订单** | `/admin/orders/pending` | `order:pending_list` | 跟单 / 运营 | 锁死 `status IN (pending, paid, ready_to_ship, partial_shipped, shipped, reshipping) AND frozen_at IS NULL`；**不下发成本与利润** |
| 3 | **售后单** | `/admin/returns` | `order:aftersale_list` | 客服 | 统一承接完结前 + 完结后售后单；**不下发成本与利润** |
| 4 | **已完结订单** | `/admin/orders/completed` | `order:completed_list` | 老板 / 财务 | 锁死 `status = completed AND frozen_at IS NOT NULL`；含成本/利润/毛利率 + 日/周/月聚合 |
| 5 | **订单设置** | `/admin/orders/settings` | `order:settings_view` | 管理员 | 超时取消/提醒天数/退货窗口/单号前缀，内含承运商与优惠码入口 |

> **安全红线**：
> - 三个工作台**绝不共用 `/admin/orders` 同一接口**；各入口在服务端强制覆盖查询范围（客户端传 `?status=completed` 访问 `/admin/orders/pending` 一律忽略）。
> - 新增独立权限/按钮 **`order:profit_view`**（登记到 `sys_menus` 按钮项 `order.profit_view`、`sys_permission`、`sys_casbin_rule`）：无此权限时，订单详情页**后端不返回成本/利润值、前端不渲染利润卡片**。

### 2.2 必须清理的历史双轨与重复项（[sys_menus.sql](../public/schema/tables/sys_menus.sql) + 路由 + 模板）

1. **删除重复旧菜单 134**（`销售概览`），只保留唯一 `订单概览`（`/admin/orders/overview`）；清掉旧 `sales_handle.go` / `sales_overview.html` 双轨代码。
2. **退役旧菜单 265**（`order:pending_ship` / `/admin/orders/pending-ship`）及 `order_pending_ship.html`、`PendingShipPage`。
3. **升级菜单 108**：名称从「退货入库」改为 **「售后单」**，彻底消除与库存下「退货入库」重名。
4. **退役旧整页 `order_action.html`（`/admin/orders/action`）**：取消/付款/备注/售后全部收口到各工作台与详情页抽屉。
5. 四表同步对齐：[sys_menus.sql](../public/schema/tables/sys_menus.sql)、[sys_menu_permission.sql](../public/schema/tables/sys_menu_permission.sql)、[sys_permission.sql](../public/schema/tables/sys_permission.sql)、[sys_casbin_rule.sql](../public/schema/tables/sys_casbin_rule.sql) 及各自序列水位。

---

## 三、四大工作台与详情页精确规格

### 3.1 全部订单页（`/admin/orders`）

- **顶部新增 3 张工作台快捷入口卡（整卡点击跳转，按账号权限显隐）**：
  1. **待处理订单**（有 `order:pending_list` 才展示）：待处理总数，副标「未发货 X 单 · 已发待完结 Y 单」→ 跳 `/admin/orders/pending?project={{selectedProject}}`。
  2. **售后单**（有 `order:aftersale_list` 才展示）：进行中售后总数，副标「待仓库处理 X · 待退款 Y」→ 跳 `/admin/returns?project={{selectedProject}}`。
  3. **已完结订单**（有 `order:completed_list` 才展示）：本月完结单数 + 本月完结净实收 → 跳 `/admin/orders/completed?project={{selectedProject}}`。
- 卡片计数与三个工作台共用同一 Service 筛选常量，严禁数字不一致。
- 下方保留全量筛选条与列表。

---

### 3.2 阶段 1：待处理订单工作台（`/admin/orders/pending`）

- **页面内快速筛（全部在未完结锁死集合内）**：
  `全部待处理` ｜ `待付款 (pending)` ｜ `未发货 / 待分包 (paid)` ｜ `发货中 (ready_to_ship / partial_shipped / reshipping)` ｜ `已发待完结 (shipped)`（超过 `order_settings.pending_remind_days` 天未完结标橙色「超期可完结」徽标）。
- **列表字段**（面向跟单，不含进价成本与利润）：订单号、下单时间、客户/收件人、商品摘要与件数、实付金额（原币）、状态与包裹进度（如 `1/2 包已发`）、**当前操作**。
- **行内精准操作（全部走右侧抽屉，提交后原地刷新）**：
  - `pending`：`确认付款`、`取消订单`
  - `paid`（完全未发货）：主按钮 **`分包推仓`** ｜ 次操作：`改收货地址`、`凭证换品`、`转售后`、`取消订单`
  - `ready_to_ship / partial_shipped / reshipping`：`继续分包`（有未分包行时）、**`转售后`**
  - `shipped`（全包已发且无进行中售后）：主按钮 **`确认完结`** ｜ 次按钮：**`转售后`**（货送到了但客户投诉退/换/补/退款 → 直接推去阶段 2 售后单！）
  - 存在进行中售后的订单：行内标醒目「售后中」徽标并可直达售后单，同时禁止点击「确认完结」。
- **批量确认完结（集成公共 `bulk_bar`）**：
  - 在待处理列表（尤其「已发待完结」筛选视图下）提供行勾选与公共 `bulk_bar` 批量操作条，支持一键点击 **「批量确认完结」**（独立写端点 `POST /admin/orders/bulk-finish`，补齐权限登记与 `csrfField`）；
  - 服务端按订单号逐笔复用单笔人工完结的 `FinishOrder` 事务（严禁跳过「必须全包已发 + 无进行中售后 + 未冻结」校验）；单笔失败不回滚已成功订单，结果区明确回执「成功 N 笔、跳过/失败 M 笔（附逐笔原因，如存在进行中售后 / 未全包发货）」。

---

### 3.3 阶段 2：统一售后单工作台（`/admin/returns`）

#### 1) Schema 升级（直接修改表文件，不写迁移链）

- 修改 [order_returns.sql](../public/schema/tables/order_returns.sql) 增加列与约束：
  - `service_type varchar(24) NOT NULL DEFAULT 'return_refund'`，CHECK IN `('return_refund', 'refund_only', 'exchange', 'reship', 'gift')`
  - `order_stage varchar(20) NOT NULL DEFAULT 'pre_complete'`，CHECK IN `('pre_complete', 'post_complete')`（建单时由原订单 `frozen_at IS NOT NULL` 自动判定固化）
  - `voucher_attachments jsonb NOT NULL DEFAULT '[]'::jsonb`（凭证附件 IDs）
  - `outbound_source_ref varchar(80) NOT NULL DEFAULT ''`（补发/赠送/换货推仓库出库单引用号 `AS-{return_no}`）
  - `return_inbound_ref varchar(80) NOT NULL DEFAULT ''`（退货/换货推仓库退货入库单引用号 `RET-{return_no}`）
  - `post_adjustment_id uuid`（完结后落账关联的调整单 ID，防重复记账）
  - `adjust_day varchar(10) NOT NULL DEFAULT ''`（完结后售后的独立记账日 `YYYY-MM-DD`）
  - `reship_items jsonb NOT NULL DEFAULT '[]'::jsonb`（补发/赠送/换货商品与 `sku_lines` 快照）
  - 索引：`idx_order_returns_project_stage (project_id, order_stage, service_type)`
- 修改 [order_post_adjustments.sql](../public/schema/tables/order_post_adjustments.sql)：`kind` 的 CHECK 约束允许 `('refund', 'fee', 'after_sale_cost', 'other')`。

#### 2) 五种售后类型 × 完结前/后统一闭环规则（**后台建单免审核、提交即生效**）

> **免审核直通原则**：后台客服核实客诉后提交新建售后单即直接生效，**不设独立审核菜单或二道审核动作**（仅若未来前台访客自助申请时才留一次待确认步骤）；防误操作靠「必填原因 + 凭证 + 不可改财务流水 + 退货先仓库验货后打款 + 仓库未发包/未验货前可作废」兜底。

| 售后类型 | 仓库自动联动（经 `inventory/contract`） | 完结前 (`pre_complete`) 落账 | 完结后 (`post_complete`) 落账（**绝不解冻原订单**） |
|---|---|---|---|
| `return_refund`（退货退款） | 后台提交即生效 → 进入 `approved`（待仓库验货）并自动调 `CreateReturnInbound`（`RET-{return_no}`）→ 仓库验货（良品按原出库成本回库 / 报废不回库）→ 推进 `received`（待退款）→ 客服点「确认已退款」→ `completed` | 退款记 `order_fees(refund)`；良品回库原成本在原单完结时扣减净出库成本 | 退款记 `order_post_adjustments(kind='refund', adjust_day)`；良品回库按原成本回库并记负向成本调整 |
| `refund_only`（仅退款 / 补差价） | 不动库存；**提交即完成（`completed`）并自动记账**（0 步后续操作） | 记 `order_fees(refund)` | 记 `order_post_adjustments(kind='refund', adjust_day)` |
| `reship`（补发） | 后台提交即生效 → 进入 `approved`（待仓库处理）并自动调 `CreateOutbound`（`AS-{return_no}`，展开 `sku_lines`，应收 0）→ 仓库发包后自动推进 `completed` | 补发出库成本与运费纳入原单完结利润 | 仓库发包冻结出库成本与运费后，记 `order_post_adjustments(kind='after_sale_cost', adjust_day)` |
| `gift`（赠送 / 补寄） | 同 `reship`（实扣库存并冻结成本，防止库存账不平） | 同 `reship` | 仓库发包后将出库成本与运费记 `order_post_adjustments(kind='after_sale_cost', adjust_day)` |
| `exchange`（换货） | 后台提交即生效 → 进入 `approved`（待仓库处理）并自动建退货入库单（`RET-{return_no}`）+ 换发出库单（`AS-{return_no}`）→ 仓库双向完成后自动推进 `completed` | 退/换净成本并入原单完结利润 | 净成本与差价记 `order_post_adjustments` 按 `adjust_day` 入账 |

#### 3) 售后工作台交互与专属模糊查单接口
- **专属只读脱敏模糊查单接口（`GET /admin/returns/order-lookup`）**：
  - 挂在客服 `order:aftersale_list` 权限下（**绝不复用全量 `/api/order/list`**，确保纯客服也能搜索订单下拉选中）；
  - 入参 `project` + `q`（要求至少 2 个字符才查询，最多返回前 15 条，防止空串拖全库）；
  - 模糊匹配全工程下所有订单（含未完结与已完结冻结）的订单号、客户姓名、邮箱、手机号；
  - **严格脱敏返回**：仅返回 `order_id`、`order_no`、`status`、`frozen`、客户/收件摘要、实付总额、币种及订单商品明细（供下拉选中并带出商品行），**严禁返回任何进价成本、出库成本、运费成本与利润字段**。
- **统一发起宽抽屉（三处入口共用）**：待处理页「转售后」、已完结页/详情页「发起完结后售后」、售后页右上角「+ 新建售后单（输入关键字模糊下拉选中全库任意订单，自动判定 `pre_complete` / `post_complete`）」。
- **筛选**：状态快捷徽标（`全部` / `待仓库处理 (approved)` / `已验货待退款 (received)` / `已完成 (completed)` / `已作废 (cancelled)`；仅当存在访客自助待确认申请时再显示 `待确认 (requested)`，不设独立审核菜单）+ 售后类型筛选 + 来源阶段筛选（完结前 / 完结后）+ 关键词搜索。
- **客服脱敏**：整个售后列表、查单下拉、抽屉与详情页**不展示原订单出库成本与利润**。

---

### 3.4 阶段 3：已完结订单（`/admin/orders/completed`）+ 订单概览（`/admin/orders/overview`）

#### 1) 已完结订单工作台（`/admin/orders/completed`）
- **硬锁范围**：`status = 'completed' AND frozen_at IS NOT NULL`，时间窗口默认按 `completed_at`（与订单概览共享口径常量）。
- **周期粒度切换**：日期范围 + **`按日 (day)` ｜ `按周 (week)` ｜ `按月 (month)`**；SQL 桶键统一使用 `date_trunc(<granularity>, completed_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`（严禁 `::date`）。
- **顶部老板 KPI 条（6 项）**：
  1. 完结单数 & 净销售额（主币种）
  2. **平均客单价（AOV）** = 净销售额 ÷ 完结单数
  3. 总成本（净出库成本 + 实际运费 + 手续费）
  4. **完结订单利润 & 毛利率 & 成本回报率（利润 ÷ 总成本）**
  5. 当期完结后售后调整（按 `adjust_day` 落在本时间窗内的退款/补差价 + 补发/赠送成本）
  6. **扣售后后真实净利** = 完结订单利润 − 当期完结后售后调整
- **三块内容**：
  - **区块 A：按日 / 周 / 月聚合汇总表**（周期、单数、净销售额、平均客单价、净出库成本、实际运费、手续费、订单利润、完结后售后调整、真实净利、毛利率）；
  - **区块 B：卖了什么货（本窗口已完结商品排行 TOP 20）**（按冻结订单行快照聚合，套装按本体统计；附链接跳 `/admin/products/overview`）；
  - **区块 C：已完结订单明细分页表**（订单号、完结时间、客户、商品摘要、订单总额、出库成本、运费、利润、毛利率；操作：`查看详情` / `发起完结后售后` / `更正`）。

#### 2) 订单概览（`/admin/orders/overview`）同步升级
- 支持 **`按日 / 按周 / 按月`** 同粒度切换；
- 已结算区补齐 **平均客单价、毛利率、成本回报率、当期完结后售后调整、扣售后后真实净利**；
- 死守规则：**已结算与预估左右分组、绝不相加**；利润瀑布终点严格等于已结算利润。

---

### 3.5 瘦身后的订单详情页（`/admin/orders/detail`）

- **顶栏按状态只给极简合法动作**（彻底清掉旧版杂乱按钮）：
  - `pending`：`确认付款`（主）/ `取消订单` / `后台备注`
  - `paid`：`分包推仓`（主）/ `改收货地址` / `凭证换品` / `转售后` / `取消订单`
  - `ready_to_ship / partial_shipped / reshipping`：`继续分包` / `转售后` / `后台备注`
  - `shipped`：`确认完结`（主）/ `转售后` / `后台备注`
  - `completed`（已冻结）：**`发起完结后售后`**（主）/ **`白名单更正`** / `补记通道费`（财务权限）—— **严禁出现流转、取消、旧退款、解冻按钮**。
- **权限脱敏**：仅拥有 `order:profit_view` 时才返回并渲染「出库成本与利润」卡片。
- **上下文返回**：支持 `from=pending` / `from=completed`，从哪个工作台进来点返回就回到哪个工作台。

---

### 3.6 订单设置扩展与到期自动完结任务（`/admin/orders/settings`）

- **Schema 扩展（直接修改 [order_settings.sql](../public/schema/tables/order_settings.sql)）**：
  - 新增 `auto_finish_enabled boolean NOT NULL DEFAULT false`（默认关闭，由站点按需开启）；
  - 新增 `auto_finish_days integer NOT NULL DEFAULT 14`，并加约束 `CONSTRAINT order_settings_auto_finish_days_check CHECK ((auto_finish_days >= 1 AND auto_finish_days <= 365))`。
- **订单设置页交互（`/admin/orders/settings`）**：
  - 表单新增 **「发货后无售后自动完结」开关**（`autoFinishEnabled`）与 **「自动完结天数（1–365 天）」**（`autoFinishDays`），保存时照常写入 `setting_audit_logs`；
  - 页面明确提示：仅对 `shipped`（全包已发）、超过设置天数且**无任何进行中售后单**的订单生效，完结后即不可逆冻结，后续售后走完结后售后单。
- **后台定时任务（[internal/module/order/inbound/tasks](../internal/module/order/inbound/tasks)）**：
  - 挂入 `OrderModule.Tasks()` 并确认接入组合根 `a.tasks`（确保通过 `TestAllModuleBackgroundTasksAreWired`）；
  - 定时扫描所有开启了 `auto_finish_enabled = true` 的工程，筛选 `status = 'shipped' AND frozen_at IS NULL AND shipped_at IS NOT NULL AND shipped_at <= now() - (auto_finish_days || ' days')::interval` 且无进行中售后的订单；
  - 逐笔调用同一 `FinishOrder` 事务冻结结算利润（`OperatorType = system`，状态流转日志备注「发货满 N 天无售后自动完结并冻结」）；单笔失败记录日志并跳过，继续处理其余订单，保证幂等与单笔隔离。

---

## 四、架构与门禁硬要求

1. 所有新增/修改 Handler 遵守 [控制器分层判据](../../AGENTS.md#分层判据)，结构体一律进 `dto/`，**零 `gin.H`**（通过 `TestPageViewDTOGate` 及全部 `public/test/architecture`）。
2. 所有新建/修改写表单必带 `{{csrfField(.["csrf_token"])}}`，走 `pkg/binding` + `write-base.js`；批量完结与订单设置保存等写契约同步更新 `write-contracts.json`。
3. 新增 UI 词条一律 **1–15 位扁平 ASCII 字母数字**，中英成对写入 [order.sql](../public/schema/tables/sys_i18n/order.sql) 并更新序列水位。
4. 同步补全 [manifest.go](../internal/module/order/inbound/http/manifest.go) 表清单。
5. 保持三域解耦：订单不直查库存表，仓库交互一律经 `inventory/contract`。
6. 新增自动完结后台任务必须接入组合根 `a.tasks`，确保通过 `TestAllModuleBackgroundTasksAreWired`。

---

## 五、交付验收真库测试（必测 7 项，全绿提交）

1. **Casbin 路径分权、脱敏查单与硬锁**：仅授权 `order:pending_list` 访问 `/admin/orders/pending?status=completed` 只返回未完结单且访问 `/admin/orders`、`/admin/orders/completed` 返回 403；仅授权 `order:aftersale_list` 访问 `/admin/returns` 成功且调用 `GET /admin/returns/order-lookup?q=...` 可模糊搜出未完结与已完结订单且响应零成本/利润字段（传空串或 1 字符拒绝/返回空集不拖全表，访问 `/api/order/list` 仍返回 403）；无 `order:profit_view` 访问 `/admin/orders/detail` 不渲染且不下发利润数据。
2. **全部订单顶部跳转卡**：有全权时 3 卡均显示且计数与子工作台一致；去掉 `order:completed_list` 后对应卡片自动隐藏。
3. **阶段 1 待处理全链路**：`paid` 分包推仓 → 仓库发包自动推进 `shipped` → 待处理页完结冻结 → 订单离开 `/admin/orders/pending` 进入 `/admin/orders/completed`。
4. **批量完结与到期自动完结真库测试**：
   - 勾选 2 笔已发无售后订单 + 1 笔存在进行中售后订单（或未全包发货订单）执行「批量确认完结」→ 断言前 2 笔完结冻结且利润精确、第 3 笔被拒绝并保持未冻结、回执准确给出成功/失败明细；
   - 开启 `auto_finish_enabled = true, auto_finish_days = 7` 后执行自动完结扫描 → 断言「已发满 8 天无售后」订单自动完结冻结（日志 `OperatorType = system`），而「已发满 8 天但有进行中售后」「已发仅 3 天未到期」「另一工程开关关闭」三类订单均保持未完结原样。
5. **阶段 2 完结前售后闭环**：待处理单发起 `return_refund`（`pre_complete`）→ **后台提交即生效、免审核自动建仓库退货入库单** → 仓库良品回库 → 确认退款完成 → 原单完结准确扣减退款与良品回库原成本。
6. **阶段 2 完结后售后闭环（零漂移）**：已冻结订单通过售后页模糊查单发起 `refund_only`（补差价）与 `gift`（赠送）→ 原单保持冻结、`profit_amount` 纹丝不动；`refund_only` 提交即完成并自动记账，`gift` 免审核自动建仓库出库单、发包实扣库存并自动写 `order_post_adjustments(after_sale_cost)`；老板视图准确扣除当期完结后售后调整得出真实净利。
7. **阶段 3 日/周/月聚合 & 客单价 & 商品排行**：跨月造多笔完结单，断言 `day`/`week`/`month` 三粒度总额与单数之和一致、AOV 与毛利率精确、商品排行仅含冻结快照且套装按本体统计；所有我方测试与静态门禁（含 `TestPageViewDTOGate`、`check-write-fields.sh`、`check-permission-gaps.sh`、`check-menu-page-binding.sh`、`check-i18n-keys-seeded.sh`）全绿。
