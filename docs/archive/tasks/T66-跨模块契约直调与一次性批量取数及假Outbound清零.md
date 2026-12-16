# T66｜跨模块契约直调、一次性批量取数、标准基础读写与假 `outbound` 清零

> **前置依赖与定位**：
> - 建议在 `T65`（`pkg/web` 一体化、控制器与 Service 碎片收敛）完成后执行，避免与 `T65` 并发改同一批 `service` / `*_router.go` 文件。
> - **适用范围**：全仓所有业务模块（37 个模块、36 个 `outbound/` 文件、15 组循环 N+1 / 乒乓取数热点、10 个重复端口模块、6 组候选双向环），**一次性全仓扫清，一个不落**。

---

## 〇、核心架构与数据访问规范（轻重分离，全仓统一执行）

### 规范 1：同模块内正常 `JOIN`，跨模块严守契约边界（不跨模块 `JOIN`）、一次性批量取数
- **同模块内多表**：归属同一模块的表（如商品与变体/分类/标签、订单与明细/发货单）不存在循环依赖，**允许且鼓励直接在本模块 `model` 中用 SQL `JOIN` 或模型关联一条语句查完**；
- **跨模块边界**：**严禁跨模块直连或 `JOIN` 其他模块的表**（`AGENTS.md` 既有 2 处获批只读列表例外除外），跨模块一律通过对方 `contract` 拿结构化数据；
- **Fetch-First, Compute-Locally（先批量取齐、再本地匹配/计算）**：
  - 如果业务涉及对方 N 张表/实体，先想清楚自己到底需要哪些数据，按对方契约**每个所需表/维度最多批量调用一次**（按 `projectID` 或 `ids`/`skus []string` 一次 `IN (...)` 查齐）；
  - 拿回本模块后，用 Go 内存 `map` 做 `O(1)` 键匹配/拼接（例如：订单抽出 `skus` → 一次调商品契约拿 `map[sku]*ProductBasic` → 回来拼接）或把拿到的 `ids` 丢进本模块 `WHERE id IN (...)` 筛选；
  - **严禁**「拿一点 → 算一点 → 再去对方拿一点」的乒乓往返，**严禁**在 `for` 循环体内逐条调用跨模块端口（N+1）。

### 规范 2：基础写原语按语义分开写，Model 接 `tx`、Service 控事务回滚
- 严禁制造 `BaseRepository[T]` / `BaseCRUDService[T]` 泛型基类（遵守 `AGENTS.md`），但每个模块的基础写原语必须按语义**分开命名、不混成一个万能开关函数**：
  - **新增**：`CreateTx`（单条）、`CreateBatchTx`（批量，内部 `CreateInBatches`）；
  - **更新**：`PatchTx`（增量更新，显式 `map[string]any` 白名单字段，防 Go 零值误清空）、`ReplaceTx`（全量覆盖，带 `version` 乐观锁）、`UpdateBatchTx`（批量更新）；
  - **删除**：`DeleteTx`（单条）、`DeleteBatchTx`（批量，软删 `deleted_at`）。
- **事务与回滚边界**：
  - Model 层只接收 `tx *gorm.DB` 执行原子读写，**不自己开事务**；
  - Service 层在事务外先批量取齐只读数据并校验，再统一用 `rls.InProjectScopeTx` / `database.WithTx` 开启事务；事务内所有写操作（含本模块多表、审计 `RecordTx`、跨模块强一致 `*Tx` 契约、事务型持久化队列 `sys_jobs`）共用同一个 `tx`，**任何一步返回 `err` 整批自动回滚**；
  - 批量锁行/批量更新前先对 `ids` 排序（`slices.Sort`）防并发死锁；清缓存、发失效信号等非强一致副作用放在事务 `COMMIT` 成功后执行。

### 规范 3：核心模块沉淀统一轻量 `Basic` 投影 + 通用批量 / `All` 读口
- 核心业务模块（`product`、`order`、`user`、`inventory`、`content` 等）各自沉淀一份**统一轻量 `Basic` 投影结构体**，只 `SELECT` 高频基础字段（不拉富文本、SEO 长文、画布大 JSON）：
  - 例如：`ProductBasic`（`ID` / 名称 / `Slug` / `SKU` / 主图 / 基础变体 / 价格）、`OrderBasic`（`ID` / 单号 / 状态 / 币种 / 总额 / 客户 ID / 基础明细）、`CustomerBasic`（`ID` / 名称 / 邮箱 / 等级 / 状态）；
  - **一处定义，两处通用**：既直接给跨模块 `contract` 返回拿去匹配/计算，也直接给本模块下拉选项、卡片、前台列表复用，彻底消灭为不同消费方复制镜像 DTO 的行为。
- 统一提供极简通用读口（所有调用方复用同一套，不按调用方定制重复方法）：
  - `GetBasic(ctx, projectID, id)`；
  - `ByIDs(ctx, projectID, ids []string)` / `BySKUs(ctx, projectID, skus []string)`：内置**空切片早退（不发 SQL）+ 去重去空串 + 超大批次按 500 条分片**，返回 `map[string]*XxxBasic`；
  - `ListAllBasic(ctx, projectID, ...)`（不分页轻量全量）：供下拉选项、分类/品牌/标签/仓库清单、静态构建与前台无需分页的基础数据使用，彻底消灭 `Size: 9999` 假分页；大表（订单、客户）的 `ListAllBasic` 必须带范围条件（时间/状态）或安全上限防 OOM；
  - 动态字段裁剪查询只允许经模块内**列名白名单**校验后 `Select(cols)`，严禁将外部原始字段名直拼 SQL。

### 规范 4：重查询与统计聚合独立成专用方法，绝不硬套基础 CRUD
- 后台多条件筛选分页大列表（`COUNT` + 筛选 + 排序 + 夹页）；
- 统计分析与聚合报表（新老客户拆分、销售趋势按日/周/月分组、RFM 客户销售分级、库存周转、仪表盘汇总等）；
- 一律按业务场景单独编写专用聚合 SQL（充分利用 PG 的 `GROUP BY` / 窗口函数 / 索引一次算完），**绝不把大表拉进 Go 内存硬算，也不为了迁就基础 CRUD 把聚合查询拆碎**。

### 规范 5：单向依赖直调 `contract`，清零假 `outbound` 二传手与重复端口
- `outbound/` 仅保留**真实外部第三方系统驱动**与**无法单向化的真双向环/跨层断环**；
- 同一 `Service` / `LinkDeps` 对同一下游模块**只持有一个精简 `contract` 字段**，严禁把同一个下游服务拆成 3–5 个重复端口。

---

## 一、全仓 36 个 `outbound/` 文件逐一甄别清单（一个不落）

全仓共扫描出 **36 个非测试 `outbound/*.go` 文件（3747 行）**，按真实职责分为三类：

### A 类：合理保留（12 个文件——真实外部系统驱动 / 进程运行时采集）

| # | 文件 | 行数 | 保留理由 |
|---:|---|---:|---|
| 1 | `internal/module/fx/outbound/ecb/provider.go` | 118 | 外部欧洲央行汇率 HTTP 源 |
| 2 | `internal/module/payment/outbound/action.go` | 42 | 支付网关统一动作契约 |
| 3 | `internal/module/payment/outbound/currency.go` | 56 | 支付币种精度换算 |
| 4 | `internal/module/payment/outbound/gateway.go` | 128 | 外部支付网关统一接口 |
| 5 | `internal/module/payment/outbound/drivers/registry.go` | 20 | 支付渠道驱动注册表 |
| 6 | `internal/module/payment/outbound/drivers/externalapp/externalapp.go` | 215 | 外部支付网关驱动 |
| 7 | `internal/module/payment/outbound/drivers/offline/offline.go` | 75 | 线下支付渠道驱动 |
| 8 | `internal/module/payment/outbound/drivers/paypal/paypal.go` | 292 | PayPal 外部驱动 |
| 9 | `internal/module/payment/outbound/drivers/stripe/stripe.go` | 131 | Stripe 外部驱动 |
| 10 | `internal/module/payment/outbound/drivers/wintopay/keys.go` | 5 | WintoPay 密钥结构（建议顺手并入 `wintopay.go`） |
| 11 | `internal/module/payment/outbound/drivers/wintopay/wintopay.go` | 421 | WintoPay 外部驱动 |
| 12 | `internal/module/sysconfig/outbound/runstat/runstat.go` | 210 | 运行期系统诊断采集（外部 runtime/OS 指标） |

### B 类：合规跨层断环保留，但须瘦身核查（5 个文件——遵守 `AGENTS.md` 不变量 9）

| # | 文件 | 行数 | 留存依据与瘦身要点 |
|---:|---|---:|---|
| 13 | `internal/module/ai/outbound/l10ntranslator/translator.go` | 123 | `l10n` 属基础层不得 import `ai`，由组合根注入翻译端口（保留） |
| 14 | `internal/module/admin/outbound/aipermdirectory/ai_permdirectory.go` | 60 | `admin` 属基础层，为 `ai` 提供权限目录只读投影（核查是否可直接由 `ai` 消费 `admin/contract`；若可则删） |
| 15 | `internal/module/admin/outbound/assignables/assignables.go` | 83 | `admin` 实现 `pkg/assignment.Directory`（保留；**修复第 31/60 行分页循环拉全量**，改为单次轻量列表查询） |
| 16 | `internal/module/product/outbound/mailcard/card.go` | 66 | `mail` 消费商品卡片只读投影（核查：`mail` 与 `product` 无反向依赖，若单向则改由 `mail` 直调 `product/contract` 后删除） |
| 17 | `internal/module/product/outbound/publicsearch/adapter.go` | 46 | `workbench` 消费商品搜索（`workbench` 已直接 import `product/contract`，属假二传手，优先删除改直调） |

### C 类：假二传手 `outbound/`，全部删除改直调对方 `contract`（19 个文件，共 1559 行）

> 以下 19 个文件均不涉及外部第三方系统，也不存在无法用单向 `contract` 解决的循环依赖，核心逻辑只是「把对方 `contract` 的结构体逐字段拷贝成本模块同名 DTO」或「把单次调用套壳」：

| # | 待删除文件 | 行数 | 替代方案（直调对应 `contract`） |
|---:|---|---:|---|
| 18 | `internal/module/product/outbound/contenttemplate/entity_templates.go` | 57 | `product` 直接调 `contenttemplate/contract.List`（1 次调用同时拿列表与 `IsDefault`，砍掉二次 `ResolveTemplateScoped`） |
| 19 | `internal/module/product/outbound/detailtemplate/detail_template.go` | 152 | `product` 直接消费 `contenttemplate/contract` 与 `presentation/contract` |
| 20 | `internal/module/product/outbound/inventory/warehouse_options.go` | 89 | `product` 直接调 `inventory/contract` 批量接口（**彻底消除第 57 行按仓库循环 N+1 调 `ListWarehouseSKUs`**） |
| 21 | `internal/module/product/outbound/publishrecord/publish_record.go` | 53 | `product` 直接消费 `presentation/contract.PublishAttemptListResp`，删除 10 字段同名拷贝 |
| 22 | `internal/module/inventory/outbound/orderstock/operator.go` | 190 | `order → inventory` 纯单向，由 `order` 直调 `inventory/contract` 批量扣减/回补接口 |
| 23 | `internal/module/inventory/outbound/orderstock/ship_probe.go` | 107 | 同上；并消除第 76 行循环内 `ResolveWarehouse` |
| 24 | `internal/module/inventory/outbound/orderstock/warehouse_resolver.go` | 42 | 同上；42 行仅取 `ref.ID` 与判空 |
| 25 | `internal/module/inventory/outbound/orderstock/warehouse_source.go` | 40 | 同上 |
| 26 | `internal/module/inventory/outbound/purchasestock/catalog.go` | 46 | `purchase → inventory` 纯单向，直调 `inventory/contract` 与 `product/contract` |
| 27 | `internal/module/inventory/outbound/purchasestock/stock.go` | 94 | 同上 |
| 28 | `internal/module/inventory/outbound/batchsheet/resolver.go` | 65 | `media` 属基础层，`inventory` 直调 `media/contract` |
| 29 | `internal/module/inventory/outbound/mediaatt/resolver.go` | 79 | 同上，且升级为批量 `ResolveAttachments(ctx, projectID, ids)` |
| 30 | `internal/module/purchase/outbound/mediaatt/resolver.go` | 56 | `media` 属基础层，`purchase` 直调 `media/contract` 批量接口 |
| 31 | `internal/module/payment/outbound/orderrefund/orderrefund.go` | 45 | `order` 直接持 `payment/contract` 退款能力或由单向端口收口 |
| 32 | `internal/module/order/outbound/currencydict/adapter.go` | 53 | `sysconfig` 属基础层，`order` 直调 `sysconfig/contract` |
| 33 | `internal/module/sysconfig/outbound/checkoutcountries/source.go` | 63 | 消费方直调 `sysconfig/contract`（基础层可直接依赖） |
| 34 | `internal/module/sysconfig/outbound/i18nvalues/adapter.go` | 100 | 同上 |
| 35 | `internal/module/contenttemplate/outbound/ports/ports.go` | 109 | `project` 属基础层，`contenttemplate` 直调 `project/contract` |
| 36 | `internal/module/navigation/outbound/source/resolver.go` | 216 | 下沉为组合根登记或各源模块批量 `ResolveSources(ctx, projectID, ids)`，消除单条循环解析 |

---

## 二、全仓“循环 N+1 跨模块调用 & 乒乓多次取数”完整整改清单（一个不落）

以下全部为静态扫描命中的真实代码位置，按“先一次性批量取齐、再本地集中计算”原则逐项整改：

### 1. 明明已有批量接口却在循环里传单条切片（低级 N+1，立即可改）

| 位置 | 当前错误写法 | 整改目标 |
|---|---|---|
| `internal/module/inventory/service/inventory_change.go:364,509,515,518` | 循环内反复调 `s.refs.VariantProductIDs(ctx, pid, []string{variantID})` 与 `VariantIDsBySKUCode` | 先收集全部 `variantIDs` / `skuCodes`，循环外**各调一次**批量接口拿 map，再本地计算 |
| `internal/module/page/service/page_publish_maintenance.go:340,352,369,503` | 循环内逐条调 `CountOtherAvailableByHash`、`MarkPayloadState(ctx, []string{c.ID}, ...)`、`DetailByID` | 收集所有待处理 `artifactIDs` / `hashes`，循环外批量查一次、批量 `MarkPayloadState` 一次 |

### 2. 缺批量契约接口导致的循环逐条跨模块调用（补 1 个批量契约方法即可根治）

| 位置 | 当前错误写法 | 整改目标（对方 `contract` 补批量读/写方法） |
|---|---|---|
| `internal/module/product/outbound/inventory/warehouse_options.go:57` | 先查仓库列表，再循环逐仓库调 `ListWarehouseSKUs` | `inventory/contract` 提供 `ListWarehouseSKUsByProject(ctx, projectID, limitPerWarehouse)`，**1 次查齐**所有仓库 SKU 后本地按 `WarehouseID` 分组 |
| `internal/module/product/outbound/contenttemplate/entity_templates.go:28,45` | 调 `List` 拿模板列表后，再调 `ResolveTemplateScoped` 查默认模板 | `List` 结果已含 `IsDefault`，**1 次调用**同时产出列表与默认模板 ID |
| `internal/module/inventory/service/inventory_transfer.go:928,951` & `internal/module/purchase/service/purchase_order.go:1275` | 循环内逐条 `s.attachments.ResolveAttachment(ctx, projectID, id)` | `media/contract` 提供 `ResolveAttachments(ctx, projectID, ids []string)`，循环外**1 次批量查齐** |
| `internal/module/inventory/outbound/orderstock/ship_probe.go:76` & `internal/module/order/service/order.go:460` | 循环内逐订单行调 `ResolveWarehouse` / `ResolveShipWarehouse` | 订单创建/校验前**1 次拉取本工程仓库列表**（通常仅 1–20 个），本地 map 查找与默认仓回退 |
| `internal/module/order/service/aftersale.go:240`、`order_finish.go:126`、`order_fulfil.go:157` | 循环内逐包裹计划调 `s.outbound.OutboundFactsTx(ctx, tx, projectID, ref)` | `inventory/contract` 提供 `OutboundFactsByRefsTx(ctx, tx, projectID, refs []string)`，**1 次批量查齐** |
| `internal/module/navigation/service/navigation_service.go:287` | 循环内逐菜单项调 `s.sources.ResolveSource(ctx, projectID, sourceType, sourceID)` | 先按 `sourceType` 把菜单项 `sourceIDs` 分组，每种源类型**1 次批量 `ResolveBatch`** 拿回 `(title, url)` map，再本地回填 |
| `internal/module/project/service/project.go:418,467,492` | 循环内逐语种调 `i18n.CountByLang` / `RetireLocale` / `LocaleRetireImpact` | 提供 `CountByLangs(ctx, langs []string)` / `LocaleRetireImpacts(ctx, projectID, langs []string)` 批量一次查完 |
| `internal/module/page/service/page_bulk_delete.go:280,367`、`page_lang.go:712,726`、`page_redirect_bulk.go:62`、`page_document.go:129`、`page_document_conversion.go:80,113` | 批量操作循环内逐条调 `s.routes.ListActivePathsByPageTx` / `DeactivateTx` / `RouteOwnerTx` / `ReservePathTx`、`s.media.SyncReferences`、`templates.LockDraftTx` | 全部升级为批量切片入参，**1 次批量读/锁 + 1 次批量写** |
| `internal/module/product/service/product_invalidation.go:132` & `internal/module/content/service/content_service.go:54` | 循环内逐条调 `s.invalidator.Invalidate(ctx, kind, key)` | 升级为 `InvalidateBatch(ctx, keys []DependencyKey)`，**1 次提交** |
| `internal/module/presentation/service/presentation_stale.go:228` & `internal/module/page/service/page_publish_maintenance.go:188` | 循环内逐条 `EnqueuePresentationBuild` / `EnqueuePageBuild` | 升级为批量入队 `EnqueueBatch(ctx, items)` |
| `internal/module/l10n/service/center.go:268` | 循环内逐实体调 `provider.Slots(ctx, tx, projectID, id)` | 允许批量 `SlotsBatch(ctx, tx, projectID, ids []string)` 或在 `l10n.Provider` 上补可选批量接口 |
| `internal/module/admin/service/bulk_delete.go:134,211,283` | 循环内逐条调 `casbin.DeleteUserAllPoliciesTx` / `DeleteRoleAllPoliciesTx` / `HasPermissionPoliciesTx` | `pkg/casbin` 补批量 `DeleteUsersPoliciesTx` / `DeleteRolesPoliciesTx` / `HasPermissionsPoliciesTx` |
| `internal/module/admin/outbound/assignables/assignables.go:31,60` | 循环翻页调用 `AdminList` / `RoleList` | 提供单次轻量只读查询 `ListAssignableAdmins` / `ListAssignableRoles` |

---

## 三、全仓 10 个模块“同一下游拆多端口”收口清单（1 下游模块 = 1 依赖字段）

以下 10 个模块的 `Service` 结构体中，对同一下游模块重复声明了 2–7 个端口字段（底层全是同一个服务实例），统一收口为「1 个下游模块 = 1 个精简 `contract` 字段」：

| 模块 | 当前重复拆分的字段（实测） | 收口目标 |
|---|---|---|
| `product` | `inventorycontract` 2 个 + `productcontract` 包壳 2 个（共 4 个指向 `inventory`）；`presentationcontract` 2 个 + `productcontract` 包壳 2 个（共 4 个指向 `presentation`）；`contenttemplate` 2 个 | `inv inventorycontract.ProductPort`（1 个）、`pres presentationcontract.ProductPort`（1 个）、`templates contenttemplatecontract.ContentTemplateService`（1 个） |
| `order` | `ordercontract` 下 5 个库存相关壳子（`stock`/`warehouses`/`stockRowLocator`/`warehouseSource`/`stockProbe`）+ `productcontract` 2 个（`product`/`productFacts`） | `inv inventorycontract.OrderStockPort`（1 个）、`product productcontract.OrderProductReader`（1 个） |
| `navigation` | `navigationcontract` 下 7 个端口（`sources`/`menuPages`/`menuInstances`/`menuItems`/`menuItemInstances`/`menuQueue`/`staleMenu`） | 按真实下游模块收口为最多 3 个（`pages` / `presentations` / `buildQueue`） |
| `inventory` | `inventorycontract` 下 4 个（`attachments`/`sheetReader`/`inTransit`/`shippedListener`） | `media mediacontract.AttachmentReader`（1 个）+ 2 个回调/读口 |
| `cart` | `productcontract` 2 个（`product`/`availability`） | 合并为 1 个 `productcontract.CartProductReader` |
| `page` | `artifactcontract` 2 个（`artifacts`/`pageArtifacts`） | 合并为 1 个 `artifactcontract.ArtifactService` |
| `analytics` | `projectcontract` 2 个（`projects`/`retention`） | 合并为 1 个 `projectcontract.ProjectReader` |
| `workbench` | `productcontract` 2 个（`products`/`searchProducts`） | 合并为 1 个 `productcontract.WorkbenchProductPort` |
| `purchase` | `purchasecontract` 2 个（`stock`/`attachments`） | 直调 `inventory/contract` + `media/contract` |
| `presentation` | `presentationcontract` 2 个（`actionPages`/`buildQueue`） | 保留最小必要边界，去掉冗余壳 |

---

## 四、双向依赖核查与破环清单（6 组候选真环）

全仓扫描出 6 组模块间存在 `A/service ↔ B/contract` 双向引用，需在 T66 中逐组审查并尽量破环为单向：

1. `inventory <-> product`：商品查库存、库存查商品变体归属——明确依赖方向（建议 `inventory → product/contract` 为主，商品仅在页面/目录通过只读批量接口取库存，且不经 4 个壳子）。
2. `contenttemplate <-> product`：模板删前检查引用（应走不变量 9 的组合根登记口），商品查模板直调 `contenttemplate/contract`，**完全可破环为单向**。
3. `content <-> contenttemplate`：同上，模板删前引用检查走组合根登记，**可破环为单向**。
4. `block <-> page`、`block <-> project`：区块引用反查已走登记口，核查残留反向 import 并断开。
5. `order <-> user`：核查 `user` 为何反向依赖 `order/contract`（如客户消费汇总），改为清晰单向读口。

---

## 五、分阶段实施计划（`T66-A` ~ `T66-D`）

### T66-A｜核心模块落地统一 `Basic` 投影、标准批量/`All` 读口与分开的基础 `*Tx` 写原语，清零全仓 N+1 与乒乓调用
- **标准基础读口与 `Basic` 投影落地**（遵循规范 2 / 3 / 4）：
  - 为 `product`（`ProductBasic` / `ByIDs` / `BySKUs` / `ListAllBasic`）、`order`（`OrderBasic` / `ByIDs` / `ListAllBasic` 带范围上限）、`user`（`CustomerBasic` / `ByIDs` / `ListAllBasic` 带范围上限）、`inventory`（`ListWarehouses` / `ListWarehouseSKUsByProject` / `OutboundFactsByRefsTx`）、`media`（`ResolveAttachments`）、`publication`、`artifact`、`pkg/casbin`、`i18n` 补齐统一批量读口与轻量 `Basic` 投影；
  - 梳理核心模块 Model 基础写原语，按语义显式分离 `CreateTx`/`CreateBatchTx`、`PatchTx`/`ReplaceTx`/`UpdateBatchTx`、`DeleteTx`/`DeleteBatchTx`（Model 仅接 `tx` 不自开事务；批量加锁前 `slices.Sort(ids)` 防死锁；保留既有分页大列表与新老客户/销售趋势/RFM 分级等重聚合独立 SQL）；
  - 替换全仓 `Size: 9999` / `Size: 200` 等“假分页拉全量”调用为明确的 `ListAllBasic`。
- **逐一修复第二节全部 15 组循环内跨模块调用与乒乓调用**：
  - `inventory_change.go`、`page_publish_maintenance.go`、`warehouse_options.go`、`entity_templates.go`、`inventory_transfer.go`、`purchase_order.go`、`order.go`、`aftersale.go`/`order_finish.go`/`order_fulfil.go`、`navigation_service.go`、`project.go`、`page_bulk_delete.go`/`page_lang.go`/`page_redirect_bulk.go`、`product_invalidation.go`/`content_service.go`、`presentation_stale.go`、`center.go`、`bulk_delete.go`、`assignables.go`；
- 为核心读/批处理路径补 **SQL 计数断言单测**（确保 10 个仓库 / 20 条明细时跨模块查询次数为常量 `O(1)`，不随 N 线性增长）与**批量写部分失败整批回滚单测**。

### T66-B｜清理全部 19 个 C 类假 `outbound/` 二传手（+ 核查 B 类 2 个可直调项）
- 按第一节 C 类清单，逐批删除 19 个假 `outbound/` 文件，改为消费方直调对应 `contract`；
- 同步删除 `product/contract`、`order/contract`、`inventory/contract`、`purchase/contract` 中仅服务于假 `outbound/` 的重复镜像 DTO 与冗余单方法接口；
- 合并 `payment/outbound/drivers/wintopay/keys.go`（5 行）进 `wintopay.go`。

### T66-C｜收口 10 个模块重复 `LinkDeps` 端口 & 破除伪双向环
- 按第三节清单，将 `product`、`order`、`navigation`、`inventory`、`cart`、`page`、`analytics`、`workbench`、`purchase`、`presentation` 的重复下游端口收口为「1 下游模块 = 1 依赖字段」；
- 按第四节破除 `contenttemplate <-> product`、`content <-> contenttemplate` 等可单向化的伪环；
- 同步更新 `internal/routers/` 组合根接线，让 `install_*.go` 大幅瘦身。

### T66-D｜规范同步、脚手架更新与防回潮架构门禁
- 更新 `AGENTS.md`、`docs/guide/modules.md` 与 `.agents/skills/writing-gowp-modules/SKILL.md`（固化「Fetch-First, Compute-Locally 一次性批量取数」、「轻重分离：分开的基础 `*Tx` 原语 + 统一 `Basic` 投影/`All` 读口 + 重聚合独立 SQL」、「1 下游模块 = 1 依赖字段」）；
- 更新 `cmd/make-module/main.go` 脚手架模板，使新建模块默认按该规范生成分开的 `*Tx` 基础写原语与 `GetBasic`/`ByIDs`/`ListAllBasic` 读口骨架；
- 新增 `public/test/architecture/cross_module_outbound_test.go`：
  - 白名单锁定合法 `outbound/` 目录（仅外部驱动与已登记真环），禁止新增假二传手 `outbound/` 包；
  - 检测单模块 `Service` 对同一 `xxxcontract` 包声明超过 2 个字段时报错预警；
- 全量回归验收。

---

## 六、验收命令与提交规范

```bash
# 1. 全量构建、静态检查与竞态测试
go build ./...
go vet ./...
go test -race ./...
bash scripts/check-all.sh

# 2. 确认 19 个假 outbound 文件全部清零（应无输出）
ls internal/module/product/outbound/{contenttemplate,detailtemplate,inventory,publishrecord} \
   internal/module/inventory/outbound/{orderstock,purchasestock,batchsheet,mediaatt} \
   internal/module/purchase/outbound/mediaatt \
   internal/module/payment/outbound/orderrefund \
   internal/module/order/outbound/currencydict \
   internal/module/sysconfig/outbound/{checkoutcountries,i18nvalues} \
   internal/module/contenttemplate/outbound/ports \
   internal/module/navigation/outbound/source 2>&1 | grep -v "No such file" || true

# 3. 核验全仓剩余 outbound 文件数（应从 36 收敛至 ≤15，且全部为外部驱动或登记真环）
find internal/module/*/outbound -name '*.go' ! -name '*_test.go' | sort | wc -l
```

### 建议提交粒度（严禁 `git add -A`）
- `T66-A`：`perf(modules): 跨模块查询统一批量化取数，清零全仓循环 N+1 与乒乓往返（T66-A）`
- `T66-B`：`refactor(outbound): 删除全仓 19 个假二传手 outbound 适配包并改直调对方 contract（T66-B）`
- `T66-C`：`refactor(wiring): 收口 10 个模块重复下游端口并破除伪双向依赖环（T66-C）`
- `T66-D`：`docs(arch): 固化跨模块一次性批量取数规范与 outbound 防回潮门禁（T66-D）`
