# 模块结构与契约装配

从[模块索引](../../internal/module/CLAUDE.md)和模块 README 确认职责与依赖。开发步骤见[编写模块技能](../../.agents/skills/writing-gowp-modules/SKILL.md)，本文给出装配与契约示例。

## 新建后台模块

以公告模块为例，在仓库根目录运行以下命令。

```bash
go run ./cmd/wp make:module -display 公告 notice
```

脚手架把表名和词条分片写入 `http/manifest.go`，把路由、权限和响应协议写入 `http/notice_router.go`。列表与表单由控制器绑定输入并调用服务。需要独立后台任务时，在 `internal/module/notice/` 下创建与 `http/` 同级的 `tasks/`。已有模块增加端点时，直接在本模块注册路由即可。

**接入组合根只改[主路由](../../internal/routers/modules.go)一处。** 在 import 块加入模块包。

```go
noticehttp "go_wp/internal/module/notice/http"
```

在 `moduleRoutes()` 的列表里增加一项。

```go
admin(noticehttp.Manifest, noticehttp.NewNoticeModule),
```

[注册逻辑](../../internal/routers/module_registration.go)按下面的顺序工作。

1. 读取 `Manifest()` 得到模块清单。查询清单时不构造服务，模块名、表和词条分片等归属在挂载前统一校验。
2. `admin` 给构造函数传入 `*platform.Platform` 和 `projectcontract.ProjectLister`。返回的模块指针实现 `ModuleManifest()`，复用包内的 `Manifest()`，避免声明不一致。
3. 调用 `Setup()` 挂载路由。需要报告失败时可实现 `Setup() error`，挂载失败会中断启动。
4. 对同一实例先调用可选的 `RegisterTaskHandlers()` 登记队列处理器，再从 `Tasks()` 收集后台任务。没有这类任务时省去对应方法。

无需再在安装文件、挂载列表和清单中重复登记。

**接入后核验。** 在模块 README 和[模块索引](../../internal/module/CLAUDE.md)补充入口。确认 [表结构](database.md)、[系统词条](../i18n-l10n-upgrade.md)、[资源与授权](auth-and-site-face.md)与实际业务一致。主路由登记不会升级已有库或授予角色访问权。按项目流程在隔离环境准备结构和授权，验证有权角色能访问 `/admin/notice`，无权角色直接请求受保护端点时收到拒绝。

```bash
go run ./cmd/assetbuild
go run ./cmd/wp check:module notice
go run ./cmd/module-info -module notice -files
go run ./cmd/module-info -check
go run ./cmd/lang-seed --check
go build ./...
go test ./internal/module/notice/...
```

## 需要额外依赖时

只消费已有服务的模块可用 `module` 登记构造回调，在回调中按 `Deps` 传递窄契约。例如[库存与采购概览](../../internal/module/overview/http/overview_router.go)在[主路由](../../internal/routers/modules.go)取得库存、采购和工程的只读接口。只向模块传递实际依赖，`moduleWiring` 留在组合根内。

```go
module(overviewhttp.Manifest, func(w *moduleWiring) *overviewhttp.OverviewModule {
    return overviewhttp.NewOverviewModule(overviewhttp.OverviewDeps{
        Platform: w.platform,
        Projects: w.projects.Service,
        Stock:    w.inventories.Service,
        Purchase: w.purchases.Service,
    })
}),
```

模块服务需要供其他模块使用时，先按依赖顺序构造共享实例，在主路由用 `mounted` 复用该实例，例如 `mounted(inventoryhttp.Manifest, w.inventories),`。真环或晚接才用 `Link`。无任务或晚接时省去相应空方法。

## 沿模块入口查装配

以库存为例，先打开[路由与模块声明](../../internal/module/inventory/http/inventory_router.go)，再按下列顺序回查。

1. 在[模块安装顺序](../../internal/routers/routes.go)找 `installModules`，从[交易域装配](../../internal/routers/install_commerce.go)看 `NewInventoryModule` 实际接收的 `InventoryDeps`。服务在构造时组合本模块 Model。
2. 在[跨模块接线](../../internal/routers/install_wiring.go)看 `linkModules`，再查[主路由](../../internal/routers/modules.go)的挂载顺序。只有构造时尚不可用的端口才需要晚接。[开放 API 网关](auth-and-site-face.md#第三方开放-api)先建组，模块 Setup 注册路由，最后收集发现信息。[后台任务](../../internal/routers/background_tasks.go)由组合根管理生命周期。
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
