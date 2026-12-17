# 整改任务书索引（2026-12-01）

这是[架构审计报告](../../architecture-audit-20261201.md)拆出来的**可执行任务**，可直接分派给不同的人。每个任务一份文件，含背景与证据、步骤、涉及文件、验收命令、注意事项、需要负责人决定的事项。

## 使用方法

1. 先做 [T01](T01-提交已修复项并整理仓库卫生.md)（提交已完成的修复），其余任务才有干净的基线。
2. 同一批内标「可并行」的任务互不冲突；有「前置依赖」的按依赖顺序。
3. 标有「**待负责人决定**」的任务，实现者先把问题抛回负责人，**不要自行决定**。
4. 每个任务一个（或一组独立的）提交，提交信息写任务编号（例：`refactor(order): T15 合并依赖结构体`）。
5. 完成后重跑审计工具，把指标变化贴进提交说明（命令见[审计报告第 1 节](../../architecture-audit-20261201.md)）。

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
| [T37](T37-后台-UI-部件库收官与部件手册.md) | ✅ 已完成（`2c907606e`–`e48c40d72`）：后台 UI 部件库收官与 [ui-components.md](../../ui-components.md) | P1 | M–L | T35 |  |
| [T38](T38-框架化演进-模块脚手架与自包含协议.md) | ✅ 已完成（阶段 1–3，单仓方案）：`cmd/make-module`、`pkg/modulekit` 自包含协议、套件 `Plan` 与 `cmd/module-info` 裁剪 | P2 | L | T25、T36、T37、T39 | 双仓拆分时机（未做，单仓先跑通） |
| [T39](T39-基础设施泛型底座收敛-控制器写骨架与分页及事务包装.md) | ✅ 已完成（`c051190b1`–`cbc3059c7`）：`pkg/view.OnScene`、`pagination.Result[T]` 与 `InProjectScopeTx[R]` | P1 | M | T34 |  |
| [T40](T40-对标-laravel-rust-建立分主题框架手册与-AI-Skills.md) | ✅ 已完成（自 `69f2c6b1e` 起）：分主题框架手册 `docs/guide/` 与仓库 `.agents/skills` | P1 | M | T37、T39 |  |

### 批 7：红灯收口、底层加固、i18n 全仓扁平化与债务清零（2026-12-03 更新）

| 编号 | 任务 | 优先级 | 工作量 | 前置依赖 | 需决策 |
|---|---|---|---|---|---|
| [T41](T41-修复红灯门禁-T36至T39扫描器与构建编译收尾.md) | 修复剩余 2 项无冲突红灯（`page_assemble_test` 编译与公共表单壳写字段扫描） | P0 | S | 无 | 已定 |
| [T42](T42-清理控制器ginH回潮与超限回归及前端组件红灯.md) | 按子资源拆法压回 `contenttemplate`/`project` 控制器超限并清理前端组件红灯 | P1 | M | 待前端并发会话提交后 | 已定 |
| [T43](T43-全仓i18n旧点分与超长Key分批扁平化收官.md) | 已完成 B0–B5，旧词条台账清零并启用扁平短键门禁 | P1 | XL | T41 | 已完成 |
| [T44](T44-后台存量空态徽标与低量架构债务台账清零.md) | 后台存量空态/徽标（61+77）与低量架构债务台账清零 | P2 | M | T41、T42 | 已定 |
| [T45](T45-吸收laravel-go四大设计与pkg底层加固收官.md) | ✅ 已完成：`pkg/` 缓存/限流/CSRF/会话 MGet 底层加固 + `clock`/`reqscope`/`validate.Check`/内存替身 | P1 | M | 无 | 已定 |
| [T46](T46-吸收samber-hot缓存精华与进程内热缓存原语.md) | ✅ 已完成：零新增依赖吸收 `samber/hot` 六项能力 —— `cache.LocalCache`（SIEVE+分片+负缓存+SWR）、`RememberJSONWithMissing`/`RememberStaleJSON`、`pkg/i18n` 无锁快照、后台菜单防击穿缓存 | P1 | M | T45 | 已完成 |
| [T47](T47-结构化并发原语与事务提交后异步排空机制.md) | ✅ 已完成：零新增依赖落地 `pkg/task`（`Run`/`Both`/`Triple`/`Map`/`Each`/`Timeout` + panic 恢复）、事务提交后异步（`AfterCommit` + `Runner` 停机排空）、ctx 事务传播与 `database.Query[T]`、`gorm_guard_test.go` 两条 GORM 门禁 | P1 | M | 无 | 已完成 |

## 当前进度（2026-12-03）

- **已完成并提交**：T01–T29、T31–T36、T37（`2c907606e`–`e48c40d72`：标准表单/字段/抽屉/新建链接壳 + 全局短标签 + `masterdata`/`inventory` 黄金样板 + 部件手册）、T38（`7cf3939d0`–`a8f7b91a5`：`cmd/make-module`、`pkg/modulekit` 自包含协议、套件 `Plan` 与 `cmd/module-info` 裁剪，单仓方案）、T39（`c051190b1`–`cbc3059c7`：`pkg/pagination.Result[T]`、`utils.AnySlice[T]`、`rls.InProjectScopeTx[R]`/`database.WithTx[R]`、`pkg/view.OnScene` Go 1.27 泛型写骨架与扫描器识别）、T40（`69f2c6b1e` 起：`docs/guide/` 6 份主题手册 + 目录导读、`.agents/skills` 7 个情景化技能包）、T45（吸收 `laravel/go` 四大设计落地 `pkg/clock`、`pkg/reqscope`、`pkg/validate.Check`、缓存/队列/邮件内存替身，并完成缓存取消隔离、上传限流显式标记、CSRF 防提前解析及会话单次 `MGet` 提速）、T46（吸收 `samber/hot`：`cache.LocalCache`、`RememberJSONWithMissing`/`RememberStaleJSON`、`pkg/i18n` 无锁快照）、T47（`pkg/task` 结构化并发与提交后异步排空、ctx 事务传播与 `database.Query[T]`、GORM 防呆门禁）。
- **待做（按优先级推进）**：[T41](T41-修复红灯门禁-T36至T39扫描器与构建编译收尾.md)（P0 可立即执行）→ [T42](T42-清理控制器ginH回潮与超限回归及前端组件红灯.md)（待并发前端提交后）→ [T43](T43-全仓i18n旧点分与超长Key分批扁平化收官.md)（B0–B5 分批收官）→ [T44](T44-后台存量空态徽标与低量架构债务台账清零.md)（清零存量台账）。
- **已取消**：T30（不做）。
- **规则更新**：T37/T39 新底座约定、模块 5k–20k 行黄金粒度与 `type Xxx = dto.Xxx` 单向契约已写入根目录 [AGENTS.md](../../../AGENTS.md)。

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
- [data/i18n-nonflat-inventory.tsv](data/i18n-nonflat-inventory.tsv)：T43：全仓 5,585 条不合规 i18n key 盘点与 B0–B4 分批清单

## 已经做完的

见 [00-已完成修复.md](00-已完成修复.md)（均在工作区、尚未提交，由 T01 负责提交）。

## 审计中核实后**不需要做**的事（避免重复劳动）

- **不要删除 `outbound` 适配包**：逐个读过 15 个，全部有真实逻辑（DTO 映射、缓存、聚合、404 兜底），只有 2 个一行转发方法。只做了一处小去重（`aipermdirectory`，已完成）。
- **不要合并 `page` 与 `presentation`**：函数级相似度 ≥0.7 的只有 10 个函数 276 行。
- **不要给 `ProductService` 拆窄接口**：只有 2 个模块直接调用，各用 1 个方法；其余消费方早已通过窄端口。
- `catalog.ts` 的 `paletteTypeOrder` 不是新增组件的必改项（未列出的按字典序追加）。
