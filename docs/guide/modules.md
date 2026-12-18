# 模块结构与契约装配

本文给出 `internal/module/<mod>/` 的标准形状、单一 `Deps` 装配，以及模块拆分时的单向依赖与 contract 别名约定。判据见 [AGENTS.md](../../AGENTS.md) 分层表与不变量 8/9。

## 目录边界

```text
internal/module/<mod>/
  contract/      对外契约：接口 + 不可变 DTO（别模块只 import 这里）
  dto/           请求绑定与校验；JSON 响应对象（不含后端替界面拼的成品句）
  enums/         枚举常量与业务错误声明（key + 状态码；文案归词库）
  model/         本模块表访问：CRUD、聚合内原子组合、分页筛选
  service/       业务规则、校验、事务边界、聚合与查询（交业务事实）
  inbound/http/  <mod>_router.go 路由 + <domain>_handle.go 处理器
  inbound/tasks/ 后台循环：模块返回任务描述，启停归组合根
  outbound/      仅外部系统适配器
```

- 跨模块只经对方 `contract` 一次性批量取数再本地匹配/计算（Fetch-First, Compute-Locally）；**禁止**循环内 N+1 跨模块调用、**禁止** import 别人的 `model`/`service` 或直连/跨模块 `JOIN` 他表。
- **轻重分离与单下游单字段**：model 基础写原语按语义拆分（`CreateTx`/`CreateBatchTx`、`PatchTx`/`ReplaceTx`/`UpdateBatchTx`、`DeleteTx`/`DeleteBatchTx`），基础读口提供轻量 `Basic` 投影（`GetBasic`/`ByIDs`/`ListAllBasic`），重分页列表与统计聚合独立写专用 SQL；同模块 `Service` 对同一下游 `xxxcontract` 保持 `1 下游模块 = 1 依赖字段`（门禁 `TestServiceDownstreamContractFieldCap` 硬上限 ≤ 2）。
- service 不持有 `*gorm.DB`、不调 model 的 `DB(ctx)`；事务句柄由 service 下传 `…Tx` 方法。
- 控制器只做「绑定 → service → 出口」；取词、HTML、界面 URL 归模板。
- **子资源控制器拆法（对标 laravel/go）**：每个 `<domain>_handle.go` 聚焦核心 CRUD（列表/表单/新建/更新/删除）；遇到发布、重试、导出、重算、主题/全局设置等非标准动作，拆成独立的 `<subresource>_handle.go`（如 `published_handle.go`、`settings_handle.go`），不往单个控制器硬塞十几个自定义动词方法。
- **同请求防重复查库（`pkg/web/reqscope`）**：平台全局已挂 `reqscope.Middleware()`；同一请求或后台工作单元内多处读取同一只读事实（如工程列表、站点设置）可用 `reqscope.Once` / `reqscope.OnceFor` 包装，保证同请求只查一次且并发安全（无 scope 单测自动退化直调）。
- **可控业务时钟（`pkg/clock`）**：涉及过期、窗口与定时判定的业务优先调 `clock.Now(ctx)` / `clock.IsPast(ctx, t)`（未注入时回退 `time.Now()`），测试用 `clock.NewFake(start)` 拨快时间，告别 `time.Sleep`。

## contract = dto 类型别名

契约里需要与同模块 dto 同形的结构体时，**只写别名，不复制结构体、不写字段转换**：

```go
// internal/module/navigation/contract/navigation_service.go
type SourceCandidate = navigationdto.NavigationSourceItem
```

```go
// internal/module/inventory/contract/inventory_service.go
type InventorySettings = inventorydto.InventorySettingsReq
```

- 字段真源只有 dto 一份：改 dto 自动透传，outbound/inbound 不需要逐字段拷贝。
- 门禁：`go test ./public/test/architecture -run TestContractStructsAliasDTO`。
- 确实需要两套形状时，让字段产生真实差异（校验前后 / 视图裁剪），而不是复制一份再人工同步。

## 单一 `<Mod>Deps` 与入口

一个模块只有一个依赖结构体与三个入口方法；跨模块依赖用窄接口（`contract`）声明，组合根按顺序接线。

```go
// internal/module/inventory/inbound/http/inventory_router.go
type InventoryDeps struct {
	Platform               *platform.Platform
	Projects               projectcontract.ProjectReader
	CipherSecret           string
	Attachments            inventorycontract.AttachmentResolver
	Products               productcontract.VariantOptionsReader
	VariantWarehouseStocks productcontract.VariantWarehouseStockPort
	SheetReader            inventorycontract.SheetReader
}

type InventoryModule struct {
	Service  *inventoryservice.Service
	platform *platform.Platform
	projects projectcontract.ProjectReader
	// …晚接端口
}

func NewInventoryModule(d InventoryDeps) *InventoryModule {
	return &InventoryModule{
		Service:  inventoryservice.NewService(d.Platform.DB, d.Projects, d.CipherSecret, d.Attachments),
		platform: d.Platform,
		projects: d.Projects,
	}
}

func (m *InventoryModule) Link(d InventoryDeps) { /* 真环 / 晚接端口 */ }

func (m *InventoryModule) Setup() {
	p := m.platform
	setupInventoryRoutes(p.API, m.Service, m.projects)
	setupInventoryPages(p.AdminPages, m.Service, m.projects, m.Products)
	if p.Tools != nil {
		m.RegisterTools(p.Tools, p.Idem)
	}
}

func (m *InventoryModule) Tasks() []lifecycle.BackgroundTask {
	return inventorytasks.Tasks(m.Service)
}
```

- `New<Mod>Module` 只构造本模块 service 与句柄；**不**查找服务、不注册全局工厂。
- `Link(Deps)` 接「后构造模块」或真实环；`Config` 的必填回接函数由组合根显式赋值。
- `Setup()` 是唯一挂载出口：路由、后台任务、副作用都由模块自己完成。
- 组合根 `internal/routers` 按顺序调用 `New*Module`、`Link` 与 `Setup()`：

```go
// internal/routers/install_wiring.go（节选）
w.products.Setup()
w.inventory.Setup()
w.purchases.Setup()
w.orders.Setup()
```

## 路由注册

```go
func setupInventoryRoutes(api *mw.RouteGroup, svc inventorycontract.InventoryService, project projectcontract.ProjectLister) {
	g := api.Group("/inventory")
	g.POST("/reason/create", handle.CreateReason) // /api/inventory/reason/create
	g.POST("/reason/update", handle.UpdateReason)
}

func setupInventoryPages(pages *web.Router, svc inventorycontract.InventoryService, project projectcontract.ProjectLister) {
	pages.Page().GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), h.InventoryReasonsPage).
		Name("admin.inventory.reasons")
	pages.Fragment().POST("/inventory/reason/create",
		builtin.CasbinMiddlewareForPath("/api/inventory/reason/create"),
		h.InventoryReasonCreate).Name("admin.inventory.reasonCreate")
}
```

- 后台页面：`mw.PageAuthz(obj)` / `mw.PageAuthzAs(obj, act)`；API：`mw.CasbinMiddlewareForPath(obj)`。
- 协议由路由链式声明：`.Page()`（整页 HTML）/`.Fragment()`（局部 HTML）/`.JSON()`（数据消费者）/`.Stream()`；Handler 统一 `func(c *web.Ctx) (web.Result, error)`。
- **代码里不写权限码**：新入口在 `public/schema/tables/sys_permission.sql` 与 `sys_casbin_rule.sql` 各补一行。
- 门禁：`bash scripts/check-permission-gaps.sh`（需要本地库）。

### 后台路由命名与模板 `route()`

后台页面与写端点用 `.Name("admin.<mod>.<action>")` 声明反向路由名，模板里不再手写 `/admin/...`：

```go
pages.GET("/products", mw.PageAuthz("/api/product/list"), h.ProductsPage).Name("admin.product.index")
pages.GET("/products/detail", mw.PageAuthz("/api/product/list"), h.ProductDetailPage).Name("admin.product.detail")
```

```jet
<a href="{{ route("admin.product.index", "project", selectedProject) }}">列表</a>
<a href="{{ route("admin.product.detail", "project", selectedProject, "product", row.ID) }}">详情</a>
```

- 路径里的 `{name}` 段由对应 kv 填充并 `PathEscape`；未被路径消费的键进查询串（按键排序、值转义），所以 `?project=…&product=…` 就是 route 的第二、三对参数。
- `route()` 内部已走 `safeURL`，模板里不要再包 `safeURL(route(...))`；`safeURL((queryURL(...)))` 这类双括号套娃也已清理。
- 名字唯一：重名在装配期 panic，文案给出双方 METHOD 与 pattern。
- 开发模式（`server.mode = debug`）下无法反查的名字让渲染失败；生产期记告警并降级为 `#`，不让整页 500。
- 门禁：`go run ./cmd/jetcheck -url-only` 放行 `queryURL`/`pageBase`/`route` 并把模板里 `route("…")` 的名字与 `.Name(...)` 声明对账，拼错即报红。
- 同一路径上的页面 GET 与写 POST 不能同名：写端点加 `Save` 后缀（`admin.block.blocksEdit` / `admin.block.blocksEditSave`），否则装配期 panic。
- 测试：包级 `TestMain` 调 `testkit.InstallNamedRoutePortForPackage("/admin", "../../../*/inbound/http/*_router.go")` 装配真实反查表（支持 glob，跨模块是因为渲染测试常断言别的模块页面链接）；渲染测试断言的链接因此与生产同源，路由改名后自动跟随。`internal/templates` 用 `../module/*/inbound/http/*_router.go`。
- 写端点（`hx-post` / form `action`）保持静态字面量：字段门禁要靠 `METHOD+PATH` 对账；需要动态 query 的地方继续用 `queryURL` / `sprintf`（整段 `?%s` 的 `listQuery`/`FilterQuery` 不能当 route 参数）。

## 自包含协议（`pkg/modulekit`）

模块在 `inbound/http` 暴露一份声明，供组合根/套件裁剪在**显式清单**上核对归属（不反射、不全局单例）：

```go
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "inventory",
		Tables:     []string{"inventory_warehouses", "inventory_stocks"},
		I18nShards: []string{"inventory"},
	}
}

// 满足 modulekit.Provider；组合根按显式清单消费。
func (m *InventoryModule) ModuleManifest() modulekit.Manifest { return Manifest() }
```

- `Tables` 与 `I18nShards` 分别是**表文件名**与**词条分组名**（不含扩展名），分别对应
  `public/schema/tables/<name>.sql` 与 `public/lang/{zh-CN,en-US}/<name>.json`；
- 一张表 / 一个词条分片只能有一个属主模块；**共享表**（如 `setting_audit_logs`）不进入 Manifest；
- `EntityTypes` / `BuilderSources` 声明模块向 builder、评论与引用反查登记的扩展键；
- 一致性校验：`modulekit.Validate(manifests)`；架构门禁 `TestModuleManifestsAreValid`；
- 裁剪查看：`go run ./cmd/module-info [-files] [-module <name>]`。

组合根仍显式 `New`/`Link`/`Setup`；`SetupModule` / `TaskModule` 只是可选生命周期接口，不改变装配顺序。

## 套件化装配（Plan）

T38 阶段 3 用显式清单做「核心底座 + 可选业务套件」的装配/裁剪，不引入运行时开关或反射容器：

- **核心模块** = 不在任何 `modulekit.Suite` 里的模块，恒选中；
- 套件定义在组合根 `internal/routers`（业务语义不进 `pkg`）：
  `commerce`（product/inventory/order/cart/membership/purchase）、
  `mail`、`insight`（analytics/seo/knowledge/skill/ai）；
- `modulekit.BuildPlan(manifests, suites, enabled)` 输出选中模块、被跳过模块与聚合后的
  表/词条分片清单；模块不可同时属于两个套件，`Requires` 未选中即报错（不静默降级）；
- 裁剪查看：

```bash
go run ./cmd/module-info -list-suites
go run ./cmd/module-info -suite commerce            # 核心 + commerce 汇总
go run ./cmd/module-info -suite commerce -files     # 逐行文件清单（裁剪脚本）
go run ./cmd/module-info -check                     # 校验全部模块与套件
```

单仓现状：`Setup` 的显式调用顺序不变，Plan 用于裁剪清单与独立二进制装配；
按套件拆独立二进制时，以 `-files` 清单为准删减表/词条与组合根调用。

## 新建独立重域（payment / shipping 等）

- 单向依赖：新域只依赖 `contract`/`pkg` 与下层基础能力；不反向 import 业务模块的 `model`/`service`。
- **不自建假 outbound 二传手**：只有真实外部系统（支付网关、物流商、汇率源）或已登记真环才建 `outbound/<能力>/`，门禁 `TestCrossModuleOutboundAllowlist` 锁死白名单（≤ 15 个源文件）；消费方直接持下游 `contract` 字段。
- 模块黄金粒度 **5k–20k** 行：超过按职责拆子域，低于 5k 不单独成模块。
- 新域沿用 `contract = dto 别名 + 接口声明`；门禁 `TestContractStructsAliasDTO` 会拦住复制结构体。

## 缓存选型（三档，不要混用）

`pkg/cache` 提供三档原语，按**数据共享范围**选型，不按「性能高低」选：

| 档位 | 原语 | 适用 | 禁止 |
|---|---|---|---|
| 跨实例共享态 | `pkg/cache` 顶层函数 + Redis（`GetJSON`/`SetJSON`/`RememberJSON`） | 登录 Session、限流计数、分布式锁、跨实例一致的数据 | 放进 `LocalCache`（多实例各自为政） |
| 单机高频可变热点 | `cache.LocalCache[K, V]` | 可重建、容忍秒级不一致的热点读加速（如后台启用菜单） | 当作跨实例共享态；大对象长期常驻 |
| 全量常驻只读快照 | `atomic.Pointer` 不可变快照 | 小体量全量词库/配置（如 `pkg/i18n` 词库） | 塞进 LRU/SIEVE（全量都会命中，淘汰算法只是白付开销） |

### `cache.LocalCache[K, V]`

SIEVE 淘汰 + 分片 `sync.Mutex` + 独立负缓存池 + SWR + `CopyOnRead`/`CopyOnWrite` + `GetMany` 批量回源。

- `NewLocalCache(LocalOptions[K, V]{...})`：`Capacity` 按分片均分（`perShard = max(1, (Capacity+Shards-1)/Shards)`），**不是**每片都给总容量。
- 哈希用标准库 `hash/maphash`（`maphash.MakeSeed()` + `maphash.Comparable`），调用方不必自带 hasher。
- 负缓存与主缓存**共用同一把分片锁**：写正值顺带清负值、查主缓存未命中顺带查负缓存，全程不二次加锁。
- `Remember(ctx, key, loader)`：新鲜命中直返；stale 命中先返旧值再按 key 去重异步刷新（`context.WithoutCancel` + `RevalidateTimeout`）；并发未命中按 key 单飞合并，**防击穿**。
- `RevalidateErrorPolicy`：`DropOnError`（默认）刷新失败丢旧值；`KeepOnError` 续命旧值，上游抖动时不打空缓存。
- `CleanupInterval > 0` 才启后台 Janitor；`Close()` 幂等（`sync.Once`）且**同步等待**后台协程退出。
- **持锁期间禁止调用任何外部回调**：`OnEviction` / `CopyOnRead` / `CopyOnWrite` / `loader` / `batchLoader` 一律在释放分片锁之后调用（否则业务代码在缓存锁里回调会造成死锁）。
- 时间判定走 `pkg/clock.Now(ctx)`；单测用 `clock.NewFake` 推进，不要用 `time.Sleep` 赌 TTL。`UseClock(ctx)` 仅可在缓存共享给其他 goroutine **之前**调用。

### `cache.RememberJSONWithMissing` / `cache.RememberStaleJSON`

Redis 侧的两个补强原语：

- `RememberJSONWithMissing[T](ctx, key, ttl, missingTTL, jitter, loader) (T, bool, error)`：`loader` 返回 `cache.ErrNotFound` 时写短 TTL 的 `missingSentinel` 负缓存，后续请求直接得 `(zero, false, nil)` 不再回源（**防穿透**）。真值反序列化给 `(val, true, nil)`。
- `RememberStaleJSON[T](ctx, key, ttl, stale, jitter, keepOnError, loader) (T, error)`：Redis 物理 TTL 设为 `ttl+stale`，信封 `{FreshUntil, Data}` 标出新鲜期；过新鲜期后在 stale 窗口内**先返旧值**再后台刷新。刷新失败且 `keepOnError` 时保留旧键并续命一小段，避免刷新风暴。

## 新建模块清单

1. 运行 `go run ./cmd/make-module <name>` 生成六件套、后台列表/表单模板桩与 schema/词条分片；再按命令打印的接线与权限提示补齐组合根与 `sys_*` 数据。
2. `internal/routers` 显式 `New`/`Link`/`Setup` 接线（不反射、不全局单例）。
3. `public/schema/tables/<mod>.sql` 建表；`public/lang/{zh-CN,en-US}/<mod>.json` 维护系统词条默认源（改动后执行 `go run ./cmd/lang-seed --accept --write`）。
4. 权限：`sys_permission.sql` + `sys_casbin_rule.sql` 各补入口行；必要时补 `sys_menus.sql`。
5. 后台页面按 [docs/ui-components.md](../ui-components.md) 写；写端点用 `binding.Form/JSON` + `(web.Result, error)` 出口。
6. 验收：

```bash
go build ./...
go test ./internal/module/<mod>/... ./public/test/<mod>/...
go test ./public/test/architecture -run 'TestContractStructsAliasDTO|TestModule'
bash scripts/check-permission-gaps.sh
go test ./public/test/architecture -run TestContractPackagesDoNotReachForbiddenBuilderPackages
```

## `pkg/task` 速查（结构化并发与提交后异步）

`pkg/task` 只依赖标准库，不 import `internal/**`、`pkg/database`、`pkg/rls`、gin、gorm；也没有包级全局实例（`Runner` 由启动层构造后注入）。

### 结构化并发原语

```go
// 多路并行，任一失败取消兄弟并按 sync.Once 返回首个错误
err := task.Run(ctx, fa, fb, fc)

// 带返回值的两路 / 三路聚合
a, b, err := task.Both(ctx, fa, fb)
a, b, c, err := task.Triple(ctx, fa, fb, fc)

// 切片并发处理：严格按原下标保序；limit 限制并发（<=0 不限）
outs, err := task.Map(ctx, 8, ids, func(ctx context.Context, id string) (*Row, error) { ... })

// 无返回值版本
err = task.Each(ctx, 8, ids, func(ctx context.Context, id string) error { ... })

// 单函数超时上限（d <= 0 直接执行）
v, err := task.Timeout(ctx, 2*time.Second, fn)
```

- 所有入口自带 panic 恢复：子任务 panic 变成 `*task.PanicError`（带 `debug.Stack()`），绝不拖死进程。
- `Run` / `Both` / `Triple` / `Map` / `Each` 返回前**等所有子 goroutine 退出**，不留孤儿协程。
- `Run` 单函数走当前 goroutine（零额外开销）；`Map` 取信号量时同时监听取消，兄弟失败不会死等额度。
- **事务内不要用它并发查库**：PostgreSQL 单条 `*sql.Tx` 不支持多 goroutine 并发发 SQL。

### 提交后异步（`AfterCommit` + `Runner`）

```go
// 事务外：立即异步执行
runner.Go(ctx, func(ctx context.Context) error { return notify(ctx) })

// 事务内：挂起到最外层 COMMIT 之后才启动；事务回滚则彻底丢弃
_, err := database.WithTx(ctx, s.db, func(tx *gorm.DB) (struct{}, error) {
    runner.Go(tx.Statement.Context, func(ctx context.Context) error { return audit(ctx) })
    return struct{}{}, nil
})
```

- `task.EnterTxScope(ctx)` / `task.AfterCommit(ctx, fn)` 是纯 ctx 原语，不依赖 ORM；接入点在 `database.WithTx` 与 `rls.InProjectScopeTx` 各一处（嵌套只在最外层提交时触发一次）。
- `Runner.Go` 启动的 goroutine 用 `context.WithoutCancel` **继承 ctx 的值（用户/trace）但剥离请求取消信号**，并施加 `DefaultTimeout`。
- 任务错误与 `*PanicError` 统一交 `RunnerOptions.OnError`；停机后新投递得到 `ErrRunnerClosing`。
- `Runner.Wait(ctx)` 标记关闭并排空在途任务，超时返回 `ctx.Err()`。`cmd/main.go` 把它挂在停机链的 `waitAfterHTTP`：**HTTP 排空之后、关组件之前**，避免任务在库已关闭后执行。
- `pkg/task` **不持久化、不重试**：需要「必须成功、可重试、跨进程」的作业走 `pkg/queue`。
