# 整改任务书索引（2026-12-01）

这是[架构审计报告](../architecture-audit-20261201.md)拆出来的**可执行任务**，可直接分派给不同的人。每个任务一份文件，含背景与证据、步骤、涉及文件、验收命令、注意事项、需要负责人决定的事项。

## 使用方法

1. 先做 [T01](T01-提交已修复项并整理仓库卫生.md)（提交已完成的修复），其余任务才有干净的基线。
2. 同一批内标「可并行」的任务互不冲突；有「前置依赖」的按依赖顺序。
3. 标有「**待负责人决定**」的任务，实现者先把问题抛回负责人，**不要自行决定**。
4. 每个任务一个（或一组独立的）提交，提交信息写任务编号（例：`refactor(order): T15 合并依赖结构体`）。
5. 完成后重跑审计工具，把指标变化贴进提交说明（命令见[审计报告第 1 节](../architecture-audit-20261201.md)）。

## 通用要求（每个任务都适用）

- **不改行为**：重构类任务不得改变路由、权限、错误 key、业务校验、事务边界、发布产物字节（`go test ./pkg/builder -run TestJetViewByteEquivalent` 是红线）。
- 提交前：`go build ./... && go vet ./...`、相关包的 `go test`、`bash scripts/check-all.sh`（无库组）；涉及数据库的再跑 `bash scripts/check-all.sh --db-only`。
- 不要用 `git add -A`；不要重写 git 历史；不要手改数据库。
- 遇到文档与代码不一致，以代码为准，并在提交说明里记录差异。
- 发现任务书里的事实与实际不符：停下来，回报，不要硬做。

## 任务总表


### 批 0：基线与红灯（先做，互相独立）

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T01](T01-提交已修复项并整理仓库卫生.md) | 提交已修复项并整理仓库卫生 | P0 | S | 无 | 已定 |
| [T02](T02-登记-16-个组件词条-并修复词条门禁对-pkg-的盲区.md) | 登记 16 个组件词条，并修复词条门禁对 pkg/ 的盲区 | P0 | S | 无 |  |
| [T03](T03-清理-public-test-builder-unit-里-12-个过期测试.md) | 清理 public/test/builder/unit 过期测试与图片报错文案 | P0 | M | 无 | 已定 |
| [T04](T04-修复-taginput-无障碍与-announcementbar-硬编码色值.md) | 修复 taginput 无障碍与 announcementbar 硬编码色值 | P1 | S | 无 |  |
| [T05](T05-编辑器宿主测试与-几何验收不阻断保存-的契约冲突.md) | ✅ 已完成（随 T01 提交） | P1 | — | 无 | 已定 |
| [T06](T06-infoboxcarousel-浏览器测试在全量并发下偶发失败.md) | infoboxcarousel 浏览器测试在全量并发下偶发失败 | P2 | S | 无 |  |
| [T07](T07-gofmt-格式化-86-个未格式化的-Go-文件.md) | gofmt 格式化 86 个未格式化的 Go 文件 | P2 | S | T01 之后（避免与提交混在一起） |  |
| [T08](T08-清理指向已删除迁移链的过期-DB-门禁脚本.md) | 清理指向已删除迁移链的过期 DB 门禁脚本 | P2 | S | 无 |  |
| [T09](T09-assetbuild-一次运行应完成两遍生成.md) | assetbuild 一次运行应完成两遍生成 | P2 | S | 无 |  |

### 批 1：契约与依赖装配（核心）

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T10](T10-修复-2-处契约越界.md) | 修复 2 处契约越界 | P1 | S | 无 |  |
| [T11](T11-统一各模块重复的-resolveProjectID-并消除存在性校验不一致.md) | 统一各模块重复的 resolveProjectID，并消除存在性校验不一致 | P1 | M | 无 | 已定 |
| [T12](T12-工程选择器去重-66-处-默认工程-工程-ID-列表-改用窄接口与共用函数.md) | 工程选择器去重：66 处「默认工程 / 工程 ID 列表」改用窄接口与共用函数 | P1 | L | T11 的决定 |  |
| [T13](T13-为-PageService-的-8-个消费方定义窄接口.md) | 为 PageService 的 8 个消费方定义窄接口 | P1 | M | 无 |  |
| [T14](T14-合并-http-层与-service-层重复的-LinkDeps-navigat.md) | 合并 http 层与 service 层重复的 LinkDeps（navigation、product） | P1 | S | 无 |  |
| [T15](T15-合并依赖结构体-order-试点一.md) | 合并依赖结构体：order（试点一） | P1 | M | T14 |  |
| [T16](T16-合并依赖结构体-product-试点二.md) | 合并依赖结构体：product（试点二） | P1 | M | T14 |  |
| [T17](T17-合并依赖结构体-page-与-presentation-试点三.md) | 合并依赖结构体：page 与 presentation（试点三） | P1 | L | T14 |  |
| [T18](T18-routes.go-适配器只构造一次、按域拆分-并增加-后台任务漏接线-门禁.md) | routes.go：适配器只构造一次、按域拆分，并增加「后台任务漏接线」门禁 | P1 | M | T15–T17 完成后更顺（可先做适配器去重） |  |

### 批 2：组件体系

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T19](T19-组件注册自动生成-builtins.go-与-extensions.go.md) | 组件注册自动生成（builtins.go 与 extensions.go） | P1 | M | 无 |  |
| [T20](T20-去掉测试里写死的数量断言.md) | 去掉测试里写死的数量断言 | P1 | S | 无（但 T19 验收依赖它） |  |
| [T21](T21-组件脚手架-make-component.md) | 组件脚手架：go run ./cmd make component <name> | P1 | M | T19、T20 |  |
| [T22](T22-生成物移出-git.md) | 前端与图标构建产物（277 个文件）移出 git | P1 | M–L | T09 | 已定 |

### 批 3：结构性依赖治理

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T23](T23-反转-project-对上层模块的依赖.md) | 反转 project 对上层模块的依赖 | P1 | M | T12（让 project 的消费方先变窄） |  |
| [T24](T24-打断-service-层-3-条-每个最优解都必须断-的依赖.md) | 打断 service 层 3 条「每个最优解都必须断」的依赖 | P1 | L | T13、T23 |  |
| [T25](T25-梳理其余-11-对-service-层与-12-对-inbound-层的互相依赖.md) | 梳理其余 11 对 service 层与 12 对 inbound 层的互相依赖（✅ 已完成，[评审表](T25-评审表.md)：service 互依赖 10→1 对） | P2 | L | T24 | 已定（引擎不认识业务） |
| [T26](T26-清理-56-个-Set-方法.md) | 清理 56 个 Set* 方法 | P2 | M | T15–T17 之后更清楚 |  |
| [T27](T27-把-待重试回执收敛-重复函数抽到-pkg-publish.md) | 把「待重试回执收敛」重复函数抽到 pkg/publish | P3 | S | 无 |  |

### 批 4：工程化与可维护性

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T28](T28-拆分-3MB-的-sys_i18n.sql.md) | 拆分 3MB 的 sys_i18n.sql | P2 | M | T02 |  |
| [T29](T29-让门禁失败信息指向修复位置-并为白名单加理由.md) | 让门禁失败信息指向修复位置，并为白名单加理由 | P2 | M | 无 |  |
| [T30](T30-评估-10-条前缀重复索引.md) | ~~评估 10 条前缀重复索引~~（❌ 已取消：不做） | P2 | — | 无 | 已定 |
| [T31](T31-拆分超大文件-不改行为.md) | 拆分超大文件（不改行为） | P3 | L | 无 |  |
| [T32](T32-slider-组件测试耗时-105-秒.md) | slider 组件测试耗时 105 秒 | P3 | S | 无 |  |
| [T33](T33-文档瘦身与-二开快速上手.md) | 文档瘦身与「二开快速上手」 | P3 | S | T19、T21、T12 完成后 |  |

### 批 5：控制器瘦身与模板短标签（2026-12-01 追加）

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T34](T34-其余模块分页计数与夹页收敛回-Service-并加门禁.md) | 其余模块（order/user/inventory/purchase/masterdata/i18n）分页计数与夹页收敛回 Service，并加门禁 | P1 | M | 无（样板：`c76970b42`） |  |
| [T35](T35-模板里重复的状态徽标分支收成专用短标签.md) | 模板里重复的状态 → 徽标分支收成专用短标签 | P3 | S | 无（样板：`7dcefa616`） |  |
| [T36](T36-把一个模块只留一个-Deps-推广到其余模块.md) | 把「一个模块只留一个 Deps」从试点推广到其余 12 个模块（**最初痛点的收尾**） | P1 | L | 无（样板：`5d569bfa4`） | 已定：E 类收进 `Core` |

### 批 6：后台 UI 部件库与框架化演进（2026-12-02 追加）

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T37](T37-后台-UI-部件库收官与部件手册.md) | 后台 UI 部件库收官（`form_shell` / `form_field` / `drawer_shell` + 短标签 + 黄金样板 + 部件手册） | P1 | M–L | T35 |  |
| [T38](T38-框架化演进-模块脚手架与自包含协议.md) | 框架化演进：`cmd/make-module` 脚手架、模块自包含协议与业务套件可选装配 | P2 | L | T25、T36、T37、T39 | 单仓套件 vs 双仓拆分时机 |
| [T39](T39-基础设施泛型底座收敛-控制器写骨架与分页及事务包装.md) | 基础设施泛型底座收敛：`pkg/view` 控制器写骨架（Go 1.27 泛型方法）、`pagination.Result[T]` 与 `InProjectScopeTx[R]` | P1 | M | T34 |  |

## 当前进度（2026-12-01）

- **已完成并提交**：T01–T29、T31–T36 全部完成（其中 T25 批 1/2/3/4/5/6 提交为 `e5220ed67`、`251eff3ae`、`40aad264d`、`e6480539a`、`342577cc2`、`e283a3496`，全仓 `service` 互依赖 10→1 对，下层对业务 `import` 归零；T28 拆分 `sys_i18n`：`341ba2c17`；T31 拆分 8 个超大文件：`aecd109f2`–`c6ccbab93`；T34 分页收敛：`101ab7ac0`–`554227d9e`；T35 徽标短标签：`09b846274`–`58ce89d6f`；T36 全模块单一 `Deps` + `Core`：`6746aa1a1`–`f4c079305`）。
- **待做（下阶段储备）**：[T37](T37-后台-UI-部件库收官与部件手册.md)（后台 UI 部件库收官与手册）、[T39](T39-基础设施泛型底座收敛-控制器写骨架与分页及事务包装.md)（基础设施泛型底座收敛）、[T38](T38-框架化演进-模块脚手架与自包含协议.md)（模块脚手架与框架化演进）。
- **已取消**：T30（不做）。
- **门禁基线**：`go build ./...`（已提交仓）、`TestEngineDoesNotImportBusiness`、`TestServiceMutualDependencyCeiling`（上限 1 对）、`TestDTOFileNamesAreReqOrResp`、`TestContractPackagesDoNotReachBuilderCore`、`TestNoDanglingDocsPointers`、`TestBudgetLedgerPathsExist`、`TestScanRootsExist` 全过；全量 `public/test/architecture` 另有 6 项近期业务提交遗留门禁待修（`TestControllerHandlersStayOrchestrationOnly`、`TestControllerHandlerStatementCeilingDrops`、`TestControllerQueryBinding`、`TestControllerMethodSize`、`TestNoNewRawSQL`、`TestTemplateTranslateKeysStayInUIDomain`）。

## 依赖关系

```mermaid
flowchart LR
  T01 --> 批0其余["T02–T09（批0，互相独立）"]
  T14 --> T15 & T16 & T17
  T11 --> T12
  T12 --> T23
  T13 --> T24
  T23 --> T24 --> T25
  T19 & T20 --> T21
  T09 --> T22
  T15 & T16 & T17 --> T18
  T02 --> T28
```

## 数据文件

- [data/project-list-call-sites.tsv](data/project-list-call-sites.tsv)：T12：77 个 `ProjectService.List` 调用点及分类
- [data/i18n-keys-missing.tsv](data/i18n-keys-missing.tsv)：T02：16 个未登记词条（含中文兜底）
- [data/duplicated-dep-fields.tsv](data/duplicated-dep-fields.tsv)：T15–T17：28 个重复声明的依赖字段
- [data/mutual-dependency-pairs.tsv](data/mutual-dependency-pairs.tsv)：T24–T25：service/inbound 层互相依赖的模块对
- [data/feedback-arc-service.txt](data/feedback-arc-service.txt)：T24：最小断环分析
- [data/setters-to-triage.tsv](data/setters-to-triage.tsv)：T26：56 个 Set* 方法待分类
- [data/redundant-indexes.tsv](data/redundant-indexes.tsv)：T30：10 条前缀重复索引
- [data/large-files.tsv](data/large-files.tsv)：T31：超大文件
- [data/gofmt-unformatted.txt](data/gofmt-unformatted.txt)：T07：86 个未格式化文件

## 已经做完的

见 [00-已完成修复.md](00-已完成修复.md)（均在工作区、尚未提交，由 T01 负责提交）。

## 审计中核实后**不需要做**的事（避免重复劳动）

- **不要删除 `outbound` 适配包**：逐个读过 15 个，全部有真实逻辑（DTO 映射、缓存、聚合、404 兜底），只有 2 个一行转发方法。只做了一处小去重（`aipermdirectory`，已完成）。
- **不要合并 `page` 与 `presentation`**：函数级相似度 ≥0.7 的只有 10 个函数 276 行。
- **不要给 `ProductService` 拆窄接口**：只有 2 个模块直接调用，各用 1 个方法；其余消费方早已通过窄端口。
- `catalog.ts` 的 `paletteTypeOrder` 不是新增组件的必改项（未列出的按字典序追加）。
