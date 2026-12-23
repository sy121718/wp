---
name: writing-gowp-modules
description: 新增或扩展 go_wp 业务模块时使用：目录六件套、单一 Deps 装配、contract=dto 别名、组合根接线与权限登记。
---

# 编写 go_wp 模块

## 何时触发

- 要新增一个业务域（如 payment / shipping）或给现有模块加子域。
- 要新增模块路由、MCP 工具、后台页面或后台任务。
- 要调整模块依赖接线（`New` / `Link` / `Setup` / `Tasks`）。

## 先读

- [AGENTS.md](../../../AGENTS.md)：分层表、不变量 8/9、响应协议（唯一判据源）。
- [docs/guide/modules.md](../../../docs/guide/modules.md)：真实签名与模板。
- [internal/module/CLAUDE.md](../../../internal/module/CLAUDE.md)：目录局部约定与豁免。
- [internal/module/inventory/inbound/http/inventory_router.go](../../../internal/module/inventory/inbound/http/inventory_router.go)：`Deps`/`New`/`Link`/`Setup`/`Tasks` 实例。

## 操作清单

1. 建目录：`contract/ dto/ enums/ model/ service/ inbound/http/`，按需加 `inbound/mcp`、`inbound/tasks`、`outbound/`。
2. contract 只放接口 + dto 类型别名：
   ```go
   type WarehouseOption = purchasedto.ReceiptWarehouseOption
   ```
   禁止复制结构体、禁止 dto ⇄ contract 逐字段转换（门禁 `TestContractStructsAliasDTO`）。
3. 单一 `<Mod>Deps`：
   ```go
   type PaymentDeps struct {
       Platform *platform.Platform
       Projects projectcontract.ProjectReader
       Orders ordercontract.OrderReader
       Logger *logger.Logger
   }
   ```
   跨模块只声明对方 `contract` 的窄接口；不 import 别人的 model/service。
4. 入口四件套：
   - `New<Mod>Module(d)` 构造本模块 service；
   - `Link(d)` 接后构造模块/真环（晚接关键依赖缺失时须 fail-closed 报错拒绝，不静默降级）；
   - `Setup()` 挂路由、MCP、任务、页面；
   - `Tasks() []lifecycle.BackgroundTask` 返回后台循环。
5. 组合根 `internal/routers` 显式 `New`/`Link`/`Setup`，按依赖顺序；不反射、不全局单例。
6. 路由：API 如需覆盖鉴权对象用 `builtin.CasbinMiddlewareForPath`（也可经 `mw.CasbinMiddlewareForPath`）；页面用 `mw.PageAuthz` / `PageAuthzAs`；协议由路由链式声明：`.Page()` / `.Fragment()` / `.JSON()` / `.Stream()`（鉴权中间件照旧挂在注册链上）。跨页面复用的独立后台区块优先注册 `.Fragment()` 端点并用 `<x-widget>` 按需加载。
7. 数据库：`public/schema/tables/<mod>.sql`；系统词条唯一默认源放在 `public/lang/{zh-CN,en-US}/<module>.json`（`public/schema` 不承载 `sys_i18n` 数据，改动后执行 `go run ./cmd/lang-seed --accept --write`）。
   在 router 里声明 `Manifest() modulekit.Manifest`（表与 `I18nShards` 分组名；共享表不声明）与 `ModuleManifest()` 方法。
8. 权限：`sys_permission.sql` 与 `sys_casbin_rule.sql` 各补入口行；需要菜单补 `sys_menus.sql`。
9. 页面按 [docs/ui-components.md](../../../docs/ui-components.md) 标准部件写；写端点用 `binding.Form/JSON` + `func(c *web.Ctx) (web.Result, error)` 出口；同一模块只留一个主 Handle；列表流式导出复用 `pkg/utils/export` 并拆独立 `<subresource>_export_handle.go`（如 `order`/`product`/`user`/`content`/`comment`）。
10. 系统级运行态敏感配置（如 `sysconfig` 的 `cdn` 分组）使用 AES-256-GCM 加密落库、审计脱敏、页面仅下发布尔存在标记，并在 `sysconfig` 缓存失效后经 `onChanged` 回调触发热更新（如 `CloudflarePurger.Reconfigure`、`SiteCacheMiddlewareWithProvider`）。
11. 高并发公开写链路（访客下单自动建号发信、评论提交、表单提交、在线客服）须配齐 PG Sequence/路径锁防竞态、`pkg/crypto/password.go` bcrypt 并发限流与显式 429 速率限制。

## 套件与裁剪

- 可选模块放进组合根 `internal/routers` 的 `ModuleSuites()`；`ModulePlan(...)` 计算核心+已启用套件。
- `go run ./cmd/module-info -suite <name> -files` 输出表/词条分片裁剪清单。

## 边界红线

- service 不持有 `*gorm.DB`；事务句柄从 model 的 `…Tx` 下传。
- 控制器只做「绑定 → service → 出口」；取词、HTML、界面 URL 归 Jet。非标准 CRUD 动作（发布、重试、导出、设置等）拆独立 `<subresource>_handle.go`，不往单一控制器堆自定义动词。
- 涉及过期/定时的业务时间读取用 `clock.Now(ctx)`；同请求多处复用的只读查询用 `reqscope.Once` / `OnceFor`。
- 新模块单向依赖、严禁自建假 `outbound` 二传手（仅真实外部系统驱动/登记真环且受 `TestCrossModuleOutboundAllowlist` 白名单锁死）。
- 跨模块读写走下游 `contract` 一次性批量取数（`ByIDs`/`ListAllBasic`，Fetch-First, Compute-Locally）；同一 `Service` 对同一下游 `xxxcontract` 收口为单字段（`TestServiceDownstreamContractFieldCap` 上限 ≤ 2）。
- model 基础写原语按语义分开（`CreateTx`/`CreateBatchTx`/`PatchTx`/`DeleteTx`/`DeleteBatchTx`），统一轻量 `Basic` 投影与重分页/统计聚合分离。
- 黄金粒度 5k–20k 行；超过按职责拆子域。

## DTO 与 Service 类型收敛

- **同形状直接复用 `dto`**：`service → dto` 依赖方向合法（参考 `admin`/`order`）。请求参数、列表行、选项结构与 `dto` 字段同形状时，`service` 直接接收/返回 `<mod>dto.*`（如 `pagination.Result[<mod>dto.Row]`、`*<mod>dto.BatchSaveReq`），禁止在 `service` 复制镜像结构体并在 `inbound/http` 写 `toXxx` / `xxxViews` 逐字段搬运包装。
- **对外 JSON 载荷归 `dto`**：webhook 事件、外部回调等对外输出 JSON 对象定义在 `dto/*_resp.go`（如 `order/dto/order_event_resp.go`），`service` 构造 dto 后派发，不把对外 JSON 载荷留在 `service`。
- **切换后即删死类型**：改用 `dto` 后立即清理 `service` 侧零引用旧类型（如 `mail/service.DomainAuthResult`）。
- **明确不合并的例外（有真实语义/字段差异）**：
  - 同源但多角色职责与字段真实不同（如 `l10n.SlotView` 相对 `contract.EditorSlot` / `dto.EditorRow`）；
  - 转换含实质业务加工：操作人注入、时间解析、密钥掩码等（如 `purchase.BillReq/PaymentReq`、`payment.ChannelView`）；
  - 外部导入文本专用解码结构（tag/用途不同，如 `seo.indexURLInput`）；
  - 带领域行为方法的存储/图结构（如 `mail.AutomationNode`）；
  - 明确设计的动态 JSONB 业务字段 `map[string]any`（`content`/`project`/`skill`）；
  - 单流程业务中间态（`orderDraft`、`shipOnceArgs`、`couponTarget`）。
- **按模块分批收敛节奏**：每批内聚到同一模块，执行「模块代码一次改完 → 统一改测试 → `go build ./internal/module/<mod>/...` → 模块单测 → `feature -run` 定向 → 收尾该模块 feature 整包一次」，日常不跑全量 `go test ./...`。

## 验收

```bash
go build ./internal/module/<mod>/...   # 优先按模块构建，按需再全仓 go build ./...
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run <Case>
go test ./public/test/architecture -run 'TestContractStructsAliasDTO|TestModule|TestCrossModuleOutbound|TestServiceDownstreamContractFieldCap'
bash scripts/check-contract-deps.sh
bash scripts/check-permission-gaps.sh
go run ./cmd/assetbuild   # 若改了模板/前端资产
```
