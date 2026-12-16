# T36 · 把「一个模块只留一个 Deps」推广到其余模块

## 背景

最初的痛点是「一个模块的依赖要到处写」。审计归纳成 A–E 五类重复：

- A：Config / LinkDeps / SetupDeps 重复声明同一个依赖
- B：Config 的字段被逐个拷贝进 LinkDeps
- C：http 层和 service 层各有一份同名 LinkDeps
- D：构造函数用位置参数
- E：基础依赖（DB、Projects、平台句柄）每个模块逐个传

T14–T17 只在**试点模块**里做了合并：order → `OrderDeps`，product → `ProductDeps`，page → `PageDeps`，presentation → `PresentationDeps`，navigation 的 http/service 两份 LinkDeps 合成一份。原计划「看试点效果再推广」这一步还没做。E 类已决定收进 `Core`，见下文「已定」一节。

## 现状（2026-12-01 扫描 `^type \w*(Config|LinkDeps|SetupDeps|Deps) struct`）

| 模块 | 依赖结构体 | 处理 |
|---|---|---|
| navigation | NavigationConfig、NavigationLinkDeps、NavigationWiringDeps、NavigationWriteDeps、TranslationWriterDeps | 合成一个 `NavigationDeps`，真环的晚接部分保留 LinkDeps |
| workbench | WorkbenchConfig、WorkbenchLinkDeps、WorkbenchSetupDeps | Config+Setup 合并；LinkDeps 只在真环时保留 |
| project | ProjectConfig、ProjectLinkDeps、ProjectSetupDeps | 同上 |
| inventory | InventoryConfig、InventoryLinkDeps、InventorySetupDeps | 同上 |
| contenttemplate | ContentTemplateConfig、ContentTemplateLinkDeps、ContentTemplateSetupDeps | 同上 |
| user / purchase / content / cart | XxxConfig + XxxSetupDeps | 合并成 `XxxDeps` |
| media / block / membership | XxxConfig + XxxLinkDeps | 先核对 LinkDeps 是否对应真环；不是真环就并入 Deps |

只有一个 Config 的模块（mail、seo、ai 等 15 个）不用动。

## 步骤（每个模块一个提交，照 `5d569bfa4` order 的改法）

1. Config 和 SetupDeps 合并成一个 `XxxDeps`（命名字段）。`New<Mod>Module(deps)` 和 `Setup` 都只用它，由模块内部决定哪部分交给 service、哪部分交给 handler。
2. 删掉 Config→LinkDeps 的逐字段拷贝。LinkDeps 只保留**真环晚接**需要的字段（AGENTS.md 不变量 8）。
3. routers 里同一个适配器只构造一次。同一个对象满足多个接口时只传一次。
4. 每个模块记下改前改后的两个数：「加一个新依赖要改几处」「routers 里与该模块相关的行数」，写进提交说明。

## 已定：E 类收进 `Core`（负责人 2026-12-01 决定）

### 形状

新建 `internal/appcore/core.go`（不能放 `pkg/platform`：`pkg` 不准 import `internal`，而 Projects 是 project 模块的契约）：

```go
package appcore

// Core 是每个模块都要的基础依赖，一次启动只构造一份，由组合根分发。
// 只放基础设施句柄与「工程归属」这一种横切读口；任何业务服务都不准放进来。
type Core struct {
	*platform.Platform                                // DB、路由组、注册表、任务/工具句柄
	Projects projectcontract.ProjectLister            // 工程列表 / 默认工程（只读窄接口）
	Resolver projectcontract.ProjectResolver          // 显式 projectID 校验（T11 的统一入口）
}
```

### 准入规则（写进 AGENTS.md，门禁守住）

- Core 字段**上限 5 个**（嵌入的 `*platform.Platform` 算 1 个）；当前 3 个。
- 只能放：① `pkg/platform` 的平台句柄；② **只读、全仓 ≥ 半数模块都在用**的横切窄接口。现在只有 Projects/Resolver 两个满足。
- 禁止放：任何写接口、任何业务模块的完整 Service、只有少数模块用的依赖（比如 Products、Inventory、Templates）。这些继续在各模块的 `XxxDeps` 里逐个声明。
- 要往 Core 加字段，先在本任务书或 AGENTS.md 里写明理由，并说清楚「几个模块在用」。

### 模块怎么用

- `XxxDeps` 第一个字段写 `Core *appcore.Core`；不需要 Projects 的模块也可以只拿 `Core.Platform`。
- 模块内删掉自己的 `Projects`、`DB` 字段，统一从 `deps.Core` 取。
- `Setup(p *platform.Platform)` 的签名改成从 `deps.Core.Platform` 取，不再单独传 Platform（如果改起来牵动太大，可以分两步，但最终只保留一条入口）。

### 规则改动（同一提交里改 AGENTS.md）

把不变量 8 里的

> 不得恢复反射容器、包级自动装配、进程级全局单例或统一业务服务参数袋；`pkg/platform` 只承载平台句柄，不承载业务服务。

改成

> 不得恢复反射容器、包级自动装配、进程级全局单例或统一业务服务参数袋。`pkg/platform` 只承载平台句柄；`internal/appcore.Core` 在平台句柄之外只允许放全仓通用的只读横切窄接口（当前为工程列表与工程解析，字段上限 5 个），业务服务一律在模块自己的 Deps 里逐个声明。

### 门禁

在 `public/test/architecture/` 新增 `appcore_core_test.go`（纯扫描）：

- `appcore.Core` 字段数 ≤ 5；
- 字段类型只能是 `*platform.Platform` 或来自 `*/contract` 包、且方法全部是只读的接口（方法名不以 Create/Update/Delete/Save/Set/Write 开头）；
- `internal/module/**` 里的 `XxxDeps` 不得再单独声明 `Projects`、`DB` 字段（Core 已经提供）。

## 顺序

1. 先建 `appcore.Core` + 改 AGENTS.md + 加门禁（单独一个提交）；组合根里构造一份 Core。
2. 已试点的 order / product / page / presentation / navigation 先换成从 Core 取 Projects/DB（量小，用来验证形状）。
3. 再按上表逐个模块合并 Deps，同时接入 Core。

## 验收

```bash
rg -n "^type \w*(Config|SetupDeps) struct" internal/module/{navigation,workbench,project,inventory,contenttemplate,user,purchase,content,cart}   # 每个模块最多剩一个
go build ./... && go vet ./...
go test ./internal/routers/... ./internal/module/... ./public/test/architecture/
```

## 注意

不改路由、权限、启动顺序、后台任务启停。T18 的「后台任务漏接线」门禁必须保持全绿。
