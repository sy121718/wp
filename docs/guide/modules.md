# 模块结构与契约装配

从[模块索引](../../internal/module/CLAUDE.md)和模块 README 确认职责与依赖。开发步骤见[编写模块技能](../../.agents/skills/writing-gowp-modules/SKILL.md)，本文给出装配与契约示例。

## 新建后台模块

以公告模块为例，在仓库根目录运行以下命令。

```bash
go run ./cmd/wp make:module -display 公告 notice
```

脚手架把表名和词条分片写入 `http/manifest.go`，把路由、权限和响应协议写入 `http/notice_router.go`。列表与表单由控制器绑定输入并直接调用本模块的 `*noticeservice.Service`。只有跨模块协作才需要契约，按调用方实际需要暴露方法，避免复制整套增删改查接口。需要独立后台任务时，在 `internal/module/notice/` 下创建与 `http/` 同级的 `tasks/`。已有模块增加端点时，直接在本模块注册路由即可。

**接入组合根只改[主路由](../../internal/routers/modules.go)一处。** 在 import 块加入模块包。

```go
noticehttp "go_wp/internal/module/notice/http"
```

在 `ModuleManifests()` 返回的列表里增加一项。

```go
noticehttp.Manifest(),
```

**启动开发服务。** 首次克隆或修改前端源后，先运行 `go run ./cmd/assetbuild`。按本地环境准备好数据和权限后，选择一种启动方式。

- 已安装 Air 时，用 `bash scripts/dev.sh` 启动。[Air 配置](../../.air.toml)会在保存 Go 源文件后自动重新生成接线、编译并重启。
- 单次启动用 `go run ./cmd/wp serve`。它先生成接线再运行主程序。

直接用 `go build`、`go test` 或 IDE 默认的 Go 配置运行时，先执行 `go run ./cmd/wp wire`。以下命令可在仓库根目录单独验证模块。

```bash
go run ./cmd/wp wire
go run ./cmd/wp check
go run ./cmd/wp check:module notice
go test ./internal/module/notice/...
```

[脚手架](../../cmd/make-module/main.go)在 `http/notice_router.go` 生成 `NoticeDeps` 和 `NewNoticeModule(d NoticeDeps) *NoticeModule`。构造时使用 `d.Platform.DB` 和 `d.Projects` 建立服务。每个由生成器接线的 HTTP 包只保留一个 `New*Module` 构造函数。构造可能失败时可以返回 `(*NoticeModule, error)`，错误会中止启动。

`Manifest()` 直接返回 `modulekit.Manifest` 字面量，`ModuleManifest()` 复用包内 `Manifest()`。模块使用 `Setup()` 或 `Setup() error` 挂载路由。需要队列处理器或后台循环时，再提供 `RegisterTaskHandlers()` 或 `Tasks()`。这些步骤使用同一个模块实例。

**提交时包含[生成的接线](../../internal/routers/wiring_gen.go)。** 变更模块登记、构造参数或依赖来源时，修改声明后再生成。已有模块只增加路由时，无需在主路由重复登记。

**准备数据和授权。** 在模块 README 和[模块索引](../../internal/module/CLAUDE.md)补充入口。核对[表结构](database.md)、[系统词条](../i18n-l10n-upgrade.md)、[资源与授权](auth-and-site-face.md)。生成接线不会升级已有库或授予角色访问权。在隔离环境完成结构与权限配置，确认有权角色能访问 `/admin/notice`，无权角色直接请求受保护端点时收到拒绝。

## 需要额外依赖时

以[积分模块](../../internal/module/loyalty/http/loyalty_router.go)为例。主路由始终只有 `loyaltyhttp.Manifest(),` 这一项。开发者在模块内声明需要的[订单契约](../../internal/module/order/contract/benefit_facts.go)，再由构造函数把 `d.Orders` 传给[积分服务](../../internal/module/loyalty/service/loyalty_service.go)。`SyncPending` 通过该接口读取待处理订单，应用积分规则后确认已处理版本。

```go
type LoyaltyDeps struct {
    Platform         *platform.Platform
    Orders           ordercontract.RewardOrderPort
    Projects         loyaltyservice.ProjectPort
    Sites            projectcontract.SiteReader
    PublicMiddleware []web.Middleware `wire:"visitorWrites"`
}
```

[生成器](../../internal/tools/modulewire/)按 Go 类型的可赋值性匹配来源。以 `Orders` 为例，`w.orders.Service` 满足 `ordercontract.RewardOrderPort`，启动时直接传入该实例。把 `Orders` 改名为 `Rewards` 并同步构造函数里的引用，来源仍是同一个订单服务。

依赖使用导出的具名字段，避免嵌入字段和空接口。跨模块调用只导入对方的 `contract` 包。要为其他模块提供实现，在本模块结构体上公开 `Service` 指针并由构造函数初始化，调用方只声明自己所需的窄接口。

| 来源 | 用法 |
|---|---|
| 平台、工程站点与翻译服务 | 按类型匹配 `w.platform`、`w.projects.Sites` 或 `w.l10n` |
| 已登记模块公开的 `Service` 指针 | 按类型匹配。需要指定来源时，有[组合根实例字段](../../internal/routers/providers.go)的模块用字段名，例如 `orders.Service`。其余用模块目录名，例如 `loyalty.Service` |
| 多个实现满足同一契约 | [词条模块](../../internal/module/i18n/README.md)的 `Pages` 可接收页面或展示实例服务，用 `wire:"page.Service"` 明确选择页面服务。仍会检查类型 |
| 访客中间件 | [访客身份](../../internal/routers/providers_foundation.go)用 `wire:"visitorIdentity"` 取得 Host 归属与访客身份。需要访客 CSRF 校验时用 `wire:"visitorWrites"` |
| 配置与共享资源 | 显式指定 `wire:"secret"`、`wire:"appName"`、`wire:"debug"`、`wire:"hub"` 或 `wire:"assignables"`，分别取应用密钥、应用名称、调试标志、实时广播中心或可指派人员目录 |
| 可选依赖 | 缺失有明确处理方式时才声明 `wire:",optional"`，例如[区块引用统计](../../internal/module/block/README.md)。未指定来源且无匹配时保持零值。多个实现仍需明确选择，显式指定的来源必须存在且类型匹配 |

[客户模块](../../internal/module/customer/README.md)也只在主路由登记一次。`CustomerDeps.Orders` 和 `CustomerDeps.ChurnMonitor` 分别声明分析与流失监测所需的接口，生成器将订单服务传给两个字段。购物车模块无需在 `moduleWiring` 增加字段，在生成的 `wireCustomer(modCart)` 中可以看到 `d.AbandonedCarts = modCart.Service`。

## 特殊依赖与初始化

普通模块写完 `Deps` 并在主路由登记后就能生成。只有特殊适配、初始化或晚接时，才需要在组合根补充以下代码。所有模块都由[生成代码](../../internal/routers/wiring_gen.go)调用构造函数，禁止在组合根另写 `New*Module` 调用。构造顺序由依赖关系决定，挂载顺序由主路由决定。

**提供特殊参数。** 在 `*moduleWiring` 上定义 `provideXxx() xxxhttp.XxxDeps` 或 `provideXxx() (xxxhttp.XxxDeps, error)`。`Xxx` 取模块目录名，仅将首字母大写，例如 `ai` 对应 `provideAi`。函数直接返回具名字段的 `Deps` 字面量，只填需要特殊适配的部分。以[商品模块](../../internal/routers/providers_commerce.go)为例，公开查询只需按 Host 确定站点。

```go
func (w *moduleWiring) provideProduct() producthttp.ProductDeps {
    return producthttp.ProductDeps{PublicMiddleware: []web.Middleware{w.a.hostScopeMiddleware()}}
}
```

其余依赖仍按类型匹配。只保留一个成功返回分支。适配可能失败时参照[后台模块](../../internal/routers/providers_foundation.go)，错误分支返回空的 `Deps{}` 和原错误。不要用变量中转返回的结构体。

**初始化刚创建的实例。** 需复用的模块指针保留在 [moduleWiring](../../internal/routers/providers.go)。生成器赋值后调用可选的 `readyXxx() error`。例如[采购](../../internal/routers/providers_commerce.go)在构造时接收汇率、媒体和更正服务。`readyPurchase` 只负责库存回接与更正注册。支付依赖订单，故在 `readyPayment` 才能回接退款。适配、构造或初始化失败会中止启动。

**声明先后关系。** 生成器从 `Deps` 和上述方法中直接读取的实例字段识别依赖。某项共享资源由初始化方法准备时，在 `moduleWiring` 的该资源字段上注明来源，例如 `visitorWrites` 的 `after:"user"`。闭包内部读取不会形成构造顺序约束，使用回调时须核对实际调用时机。

**处理真环和晚接。** 例如[内容模块](../../internal/module/content/README.md)通过 `w.content.Link(contenthttp.ContentDeps{Translator: w.l10n})` 在翻译槽位登记后补接翻译服务。检查器按模块、字段名和类型识别晚接依赖。一个字段只能有一个明确来源，避免 `provideXxx`、`Link` 和指定来源的 `wire` 标签重复赋值。

## 查询模块依赖

在仓库根目录执行。命令读取当前代码，复用生成器的依赖分析，不需要启动应用或连接业务库。

```bash
go run ./cmd/wp deps customer
go run ./cmd/wp deps order --used-by
```

第一条列出构造顺序、构造函数、适配方法、初始化方法和每个依赖的文件位置。输出使用模块目录名。例如 `customer` 的 `Orders` 和 `ChurnMonitor` 都指向 `order.Service`，`AbandonedCarts` 指向 `cart.Service`。标签仍按上文的实际来源键填写。

第二条按主路由顺序列出直接使用方。同一个模块使用多个字段时，模块只计一次，每条关系单独保留。可根据最后一列的文件名和行号跳回声明或接线处。

| 阶段 | 排查方式 |
|---|---|
| 构造、可选 | 查 `Deps` 字段与服务契约。未匹配的可选字段保留零值。 |
| 适配、前置 | 查 `provideXxx` 提供的特殊参数，以及 `provideXxx` 和 `readyXxx` 直接依赖的模块。 |
| 回接 | 查 `Link` 一类方法的调用。例如支付先依赖订单，订单再通过 `LinkRefund` 接入支付。回接不计入构造环。 |

生成文件缺失或过期时，命令提示差异并继续展示源码分析结果，不会自动修复。源码本身无法完成装配分析时，命令返回错误。反查按静态类型识别可以确定来源的回接，不追踪任意闭包、动态分派或传递依赖。检查变更影响时还需回读实际调用方。

## 更新接线和排错

| 场景 | 命令 |
|---|---|
| 更新生成文件 | `go run ./cmd/wp wire`、`go generate ./internal/routers` 或 `go run ./cmd/module-wire` |
| 仅检查接线是否最新 | `go run ./cmd/wp wire -check` 或 `go run ./cmd/module-wire -check` |
| 检查接线、清单和路由相关门禁 | `go run ./cmd/wp check` |
| 检查单个模块的文件、登记、声明词库与授权提示 | `go run ./cmd/wp check:module notice` |
| 开发启动或构建主程序 | `go run ./cmd/wp serve` 或 `go run ./cmd/wp build -o app`，两者均先更新接线 |

`go build` 和 `go test` 不会触发生成。核验已提交版本时，先运行只读检查，以免覆盖需要排查的差异。[CI](../../.github/workflows/go-test.yml)在构建前检查生成文件。

- **依赖缺失或类型不符**。从报错的模块、文件和字段查 `Deps`、提供方契约和实现。核对特殊适配或晚接是否传了 `nil`。只靠编译无法发现所有结构体字段漏传。
- **存在多个候选**。核对业务语义、工程和站点范围，再用来源标签消除歧义。
- **出现依赖环**。沿报出的链路检查职责方向。可拆分窄契约，真正需要晚接的端口交给组合根显式处理。
- **生成文件过期**。先确认源声明变更符合预期，再运行 `go run ./cmd/wp wire`，检查 `git diff -- internal/routers/wiring_gen.go` 并复跑检查。不要手改生成文件。
- **路由重复**。启动挂载后，[组合根](../../internal/routers/module_registration.go)检查同一 HTTP 方法下的路径。比如 `GET /orders/{id}` 和 `GET /orders/:code` 会匹配同一位置，错误会列出两个路径与处理器。仅修改参数名无法消除冲突。
- **启动失败**。沿报错字段回到提供方的构造和接线，检查实例是否为空。构造或挂载返回错误时，按错误链定位原始失败。类型检查不能证明数据库连接可用或当前请求已授权。

## 沿模块入口查装配

以库存为例，先打开[路由与模块声明](../../internal/module/inventory/http/inventory_router.go)，再按下列顺序回查。

1. 从[启动入口](../../internal/routers/routes.go)的 `installModules` 进入[生成代码](../../internal/routers/wiring_gen.go)，查 `wireInventory` 如何填充 `InventoryDeps` 并调用 `NewInventoryModule`。例如 `CipherSecret` 在模块内用 `wire:"secret"` 显式选择来源。
2. 在[交易域](../../internal/routers/providers_commerce.go)的 `readyPurchase` 看在途库存与出库回调，再查[跨模块接线](../../internal/routers/links.go)和[主路由](../../internal/routers/modules.go)的挂载顺序。[开放 API 网关](auth-and-site-face.md#第三方开放-api)先建组，模块 Setup 注册路由，最后收集发现信息。[后台任务](../../internal/routers/background_tasks.go)由组合根管理生命周期。
3. 对照[请求与出口](http-and-writes.md)和[资源与授权](auth-and-site-face.md)核对消费者。库存原因提供列表页、带筛选的 JSON 查询、新建抽屉和表单提交。控制器按子域组织，无须为同一动作的每种出口建立独立 Handle。
4. 模板要按名字反查 URL 时，用路由实际声明的 `.Name(...)`，如 `route("admin.inventory.reasons")`。名字不得重复，路径参数和查询参数的编码见[命名路由测试](../../pkg/web/named_route_test.go)。模板也可以直接声明路径，例见[新建原因抽屉](../../internal/templates/admin/inventory/drawers/inventory_reason_new.html)。

## 跨模块契约

先在提供方找实际数据的语义、来源和可见范围，再检查接收方是否需要相同的生命周期和可写字段。确认一致可直接复用类型，例如[导航契约](../../internal/module/navigation/contract/navigation_service.go)的 `type SourceCandidate = navigationdto.NavigationSourceItem`。脱敏、外部解码或业务计算产生新语义时保留转换。仅凭同形不能让展示对象进入写请求。

批量读取从轻量投影和调用范围入手。契约直接满足时无需中转，外部适配和真实依赖环的处理见[模块技能](../../.agents/skills/writing-gowp-modules/SKILL.md)。跨模块表访问与只读例外见[数据库技能](../../.agents/skills/database-and-rls/SKILL.md)。

## 模块声明与套件

[Manifest](../../pkg/modulekit/modulekit.go) 的 Tables 写表名，对应 `public/schema/tables/<表名>.sql`，I18nShards 写分片名，对应 `public/lang/{zh-CN,en-US}/<分片名>.json`。按实际归属声明，避免同一表或词库重复登记。EntityTypes 与 BuilderSources 用于标识模块扩展。

[套件定义](../../internal/routers/module_suites.go)给出套件归属。未分入套件的模块属于核心，BuildPlan 按选择汇总表与词库并检查依赖。查看清单不会改动运行中应用的接线。

```bash
go run ./cmd/module-info -module inventory -files
go run ./cmd/module-info -list-suites
go run ./cmd/module-info -check
go test ./public/test/architecture -run 'TestModuleManifestsAreValid|TestContractStructsAliasDTO|TestServiceDownstreamContractFieldCap|TestCrossModuleOutboundAllowlist' -count=1
```

## 同一请求与跨请求的复用

- [reqscope](../../pkg/web/reqscope/reqscope.go) 的 Once 和 OnceFor 在同一作用域中复用只读结果。键必须覆盖影响结果的身份、归属与条件。无作用域时直接调用。
- 跨实例共享的会话、限流和锁要使用共享存储。查[缓存实现](../../pkg/cache/cache.go)区分 RememberJSONWithMissing 的短时缺失缓存与 RememberStaleJSON 的过期重验。只在可容忍短暂不一致时使用[本地缓存](../../pkg/cache/local.go)，核对分片容量、负缓存、复制与失效行为。小型全量只读数据可以用不可变快照。
- 过期、窗口与定时测试用[可控时钟](../../pkg/clock/clock.go)，通过 `clock.NewFake(start)` 和 `Advance` 推进业务时间。

## 并发与提交后任务

[结构化并发](../../pkg/task/task.go)提供 Run、Both、Triple、Map、Each 与 Timeout。独立查询在事务外并行，Map 可限定并发并按输入顺序交付结果。处理取消、失败和 PanicError，避免让多个协程共享同一事务查库。

[Runner.Go](../../pkg/task/background.go) 在活动事务作用域内通过 [AfterCommit](../../pkg/task/after_commit.go) 延后到最外层提交成功后才启动，回滚丢弃。作用域外直接投递。它没有错误返回值，任务失败和关闭阶段拒绝通过 RunnerOptions.OnError 上报。用 Wait 等待排空并检查超时。必须持久化、跨进程重试的操作查[异步恢复技能](../../.agents/skills/async-and-reliability/SKILL.md)。
