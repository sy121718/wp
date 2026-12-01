# T36 · 把「一个模块只留一个 Deps」推广到其余模块

## 背景

最初的痛点是「一个模块的依赖要到处写」。审计归纳成 A–E 五类重复：

- A：Config / LinkDeps / SetupDeps 重复声明同一个依赖
- B：Config 的字段被逐个拷贝进 LinkDeps
- C：http 层和 service 层各有一份同名 LinkDeps
- D：构造函数用位置参数
- E：基础依赖（DB、Projects、平台句柄）每个模块逐个传

T14–T17 只在**试点模块**里做了合并：order → `OrderDeps`，product → `ProductDeps`，page → `PageDeps`，presentation → `PresentationDeps`，navigation 的 http/service 两份 LinkDeps 合成一份。原计划「看试点效果再推广」这一步还没做。**E 类（`Core` 基础依赖包）还在等负责人决定，一直没做。**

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

## 待负责人决定

- **E 类 `Core`**：要不要把 DB、Projects、平台句柄这 3–5 个基础依赖收进一个明确的 `Core` 结构体？
  - 好处：`projects` 不用每个模块单独传一次。
  - 代价：AGENTS.md 不变量 8 禁止「统一业务服务参数袋」，做的话要改规则，并限定 Core 里只能放基础依赖、不能放任何业务服务。
  - 不做也行，A–D 照样能推广。

## 验收

```bash
rg -n "^type \w*(Config|SetupDeps) struct" internal/module/{navigation,workbench,project,inventory,contenttemplate,user,purchase,content,cart}   # 每个模块最多剩一个
go build ./... && go vet ./...
go test ./internal/routers/... ./internal/module/... ./public/test/architecture/
```

## 注意

不改路由、权限、启动顺序、后台任务启停。T18 的「后台任务漏接线」门禁必须保持全绿。
