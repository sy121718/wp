# 架构审计与整改清单（2026-12-01，已核实版）

> 目的：把「二开费力」的原因逐条量化，并拆成可交给第三方低成本执行的任务。
> 范围：`internal/module/*` 的模块依赖与装配、组件体系、仓库工程化。
> 规则源：[AGENTS.md](../AGENTS.md)。项目负责人已确认「架构规则可以为重构放宽」，涉及放宽的条目在对应处标明。
> **本版相对上一版的变化**：上一版里凡标「上界/推测/未验证」的项，本版已全部改用确切方法重新核实（类型信息、全量枚举、干净检出实验），其中**两处结论被推翻**（见第 6 节），已在正文更正。

## 0. 摘要

| 结论 | 依据 |
|---|---|
| 「模块必须走契约」执行得很好 | 107 条跨模块依赖里 101 条经 `contract`，越界只有 2 处；`contract` 包之间 7 条依赖，无环 |
| 费力的根源是**契约之后**的三件事 | ① 一个依赖在多处重复声明（B5–B8）；② 少数契约接口过宽（**主要是 `ProjectService`、`PageService`**，B2）；③ **14 对模块在 service 层直接互相依赖**，构成一个 13 个模块的环（B3、B4） |
| 当前 HEAD 的红灯已修复 | A1、A2 已在工作区修复，`go test ./pkg/builder/` 通过（**尚未提交**） |
| 二进制已停止跟踪 | A4：已 `git rm --cached` 并加入 `.gitignore`（**尚未提交，历史未改写**） |
| 生成物移出 git **可行，但代价高于预期** | 277 个文件、3.8MB；干净检出实验证明可 100% 字节一致地重生成。但它与手写文件混在 10 个目录里，见 C3，**未执行** |

### 关键数字（均可由脚本复现）

| 指标 | 数值 | 来源 |
|---|---|---|
| 业务模块 / 跨模块依赖边 / 其中经 contract | 32 / 107 / 101 | `audit-architecture.py` |
| 非 contract 越界 | 2 处 | 同上 + 手工核对（B1） |
| service 层**直接互相依赖的模块对** | **14 对** | `mutual_pairs.service` |
| inbound 层互相依赖的模块对 | 12 对 | `mutual_pairs.inbound` |
| service 层强连通环 | 13 个模块 | `cycles_by_source_layer.service` |
| 让 service 层无环**最少要断**的依赖 | 14 条（其中 **3 条在每个最优解里都必须断**，22 条可选，19 条从不需要断） | `feedback_arc_analysis_service` |
| 依赖结构体 / 字段 | 61 / 248 | `deps_structs` |
| 同模块内重复声明的字段 | 28 个 | `dup_field_across_structs` |
| `projects` 在 `routes.go` 里被手传 | 28 次 | `routes.var_pass_count` |
| `ProjectService.List` 调用点 | 77 处，其中 44 处只为"取第一个工程作默认工程"，22 处只为"收集工程 ID/名称" | 类型级统计，见 B2 |
| 组件注册位置 | **2 处**：`pkg/builder/components`（73 个）+ `internal/builder/extensions`（13 个） | 实测，见 C1 |
| 加一个组件要手改的共享位置 | 4 个（`builtins.go`、`catalog.ts`、2 个测试） | 实测，见 C |
| page/presentation 的函数级重复 | 相似度≥0.7 的仅 10 个函数、276 行 | `dup-publish.py`，见 D1 |

## 1. 如何复现

```bash
python3 scripts/audit-architecture.py > docs/archive/audit/arch-audit-20261201.json         # 依赖图/环/重复声明/适配器等
python3 scripts/audit-tools/dup-publish.py                                          # page 与 presentation 的函数级相似度
# 类型级接口使用统计（独立 Go 模块，需要 golang.org/x/tools）：
cd tools/audit-ifaceusage && go build -o /tmp/ifaceusage . \
  && /tmp/ifaceusage "$(git rev-parse --show-toplevel)" > docs/archive/audit/iface-usage-exact-20261201.json
```

说明见 [scripts/audit-tools/README.md](../scripts/audit-tools/README.md)。整改后重跑，对应指标应当下降。
数据文件：[arch-audit-20261201.json](audit/arch-audit-20261201.json)、[iface-usage-exact-20261201.json](audit/iface-usage-exact-20261201.json)。

## 2. 关于「必须走契约」的验证结论

项目负责人的假设：依赖麻烦是因为模块必须走契约，而不能随意调用。

1. **契约规则本身遵守得很好**（见摘要）。
2. **麻烦来自契约之后**：
   - 同一依赖在模块内重复声明（B5–B8）。
   - 少数契约接口过宽（B2）。
   - **模块之间存在直接的双向依赖**（14 对，B4）。契约让这些依赖在 Go 里合法（A 的 service 引 B 的 contract，B 的 service 引 A 的 contract，包级别不成环），但**语义上仍是循环**：A 变了 B 要跟着变，B 变了 A 也要跟着变，二开时无法只改一边。
   - 基础模块 `project` 反过来依赖上层模块（B3）。
3. 所以问题不在「该不该走契约」，而在**契约的粒度、方向和重复声明**。

## 3. 已完成的修复（工作区，未提交）

| 编号 | 做了什么 | 验证 |
|---|---|---|
| A1 | `fabmenu.css` 的 `--sky-c-surface-alt` 兜底 0.06 → 0.05；`sidebarcollapse.css` 的按下态原用 `surface-alt` 兜底 0.08，改为 `--sky-c-surface-muted, #f3f4f6`（允许值集里没有 0.08，且按下态需要与悬停态可区分） | `go test ./pkg/builder/` 通过 |
| A2 | 删除 `settings.go` 里全宽模式新增的 `body.sky-full { width:100%; max-width:none }` 规则（`body` 默认就是视口 100% 宽，该声明冗余，并让所有全宽页面产物字节变化）。同时把 `settings_css_test.go` 里原来断言"必须输出该规则"的 `TestCompiledCSSFullWidthExplicitRule` 改为 `TestCompiledCSSFullWidthNoRedundantRule`（仍断言 body 带 `sky-full` 类，且全宽/定宽都不输出该规则） | 23 个 `TestJetViewByteEquivalent` 子用例全部恢复通过（此前差异**只有**那 4 行） |
| A8（新发现） | `components/icon` 的 `TestIconCSSRules`、`TestCompileCSS/自定义尺寸` 在 HEAD 上失败：已提交的 `widthCap`（像素宽度输出 `min(100%, Npx)`）让输出变成 `width: min(100%, 24px)`，而测试仍期望 `width: 24px`。把两处期望改为 `min(100%, 24px)`（`icon_css_test.go`、`icon_test.go`）。这是上一版审计**漏掉**的红灯——当时只看到了 `pkg/builder` 包的失败 | `go test ./pkg/builder/components/icon/` 通过 |
| A4 | `git rm --cached workbench-contracts ts-equivalence`（磁盘文件保留）；`.gitignore` 增加 `/workbench-contracts`、`/ts-equivalence`、`*.bak-*` | `git check-ignore` 命中；**未提交、未改写历史** |
| A5 | `config.yaml.bak-replica` 已被 `*.bak-*` 忽略 | 见 A5 |

> `widthCap`（像素宽度改写为 `min(100%, Npx)`）仍保留——它由 `core/geometry.go` 产生，golden 已包含其结果，与 A2 无关。

## 4. 问题清单

分级：**P0** 立即；**P1** 直接缓解二开费力；**P2** 结构性改进，需先小范围试点；**P3** 可选。工作量：S ≤ 半天，M 1–3 天，L > 3 天。每条的「验收」是可执行判据。

### A. 红灯与仓库卫生

#### A1 令牌兜底 · ✅ 已修复（待提交）
见第 3 节。

#### A2 golden 与全宽规则 · ✅ 已修复（待提交）
见第 3 节。

#### A8 `components/icon` 测试期望过期 · ✅ 已修复（待提交）
见第 3 节。**教训**：`widthCap` 改变了所有显式像素宽度的输出，凡是断言 `width: Npx` 的测试都可能受影响；整改前请跑 `go test ./pkg/builder/...` 全量确认。

#### A3 fabmenu 新增词条未登记 · P0 · S
- **现象**：`fabmenu.jet` 使用 `t("fabqrimage", "二维码")`、`t("fabqrclose", "关闭二维码")`；`public/schema` 里没有这两条词条数据段（全仓检索只命中 jet、测试和一个 `tmp/` 二进制）。
- **影响**：线上只显示中文兜底，没有英文译文。
- **整改**：在词条数据段补中英文各一条（参考其它 `t("...")` key 的登记位置）。
- **验收**：`bash scripts/check-i18n-keys-seeded.sh` 通过，且 key 在 `public/schema` 中可检索到。

#### A4 误入库的大二进制 · ✅ 已停止跟踪（待提交，不改写历史）
- `workbench-contracts`（26.2MB）、`ts-equivalence`（12.1MB）是 ELF 可执行文件，来源提交 `66ff49138`。`.git` 目录 291MB。
- **已拍板**：只取消当前分支跟踪并写入 `.gitignore`，**不重写 git 历史**。
- **验收**：`git ls-files | grep -E '^(workbench-contracts|ts-equivalence)$'` 无输出（提交后）。

#### A5 其他不该入库的文件 · ✅ 已清理（待提交）
- `config.yaml.bak-replica`：**已完整读取并删除**。它是 `config.yaml` 的完整副本，与当前 `config.yaml` **只有一处差异**（`rate_limit_enabled`：备份为 `true`，当前为 `false`）。全部 5 个敏感键的值**都是空**；数据库为 `127.0.0.1:5432`、用户 `sky`、库 `wp`，纯本机开发配置，**无需轮换任何凭据**。
- `public/artex-wp复刻功能分析-20261009.zip`（423KB）：**已按拍板 `git rm` 移除**（随 T01 提交）。
- **验收**：`git status` 无 `config.yaml.bak-replica`，`git ls-files` 无该 zip。

#### A6 日志里一条 `bare-hover` 警告 · P3 · S
- `go test ./pkg/builder/...` 日志里的 `.sky-c-1 .sky-x:hover`：`sky-x` 在仓库里**只出现在** `pkg/builder/core/component_css_guard_test.go`、`component_css_test.go`、`scope_merge_test.go` 的测试夹具中，即**测试夹具产生的噪声，不是真实组件缺陷**。
- **整改**：让该夹具的 CSS 带 `@media (hover: hover)`，或在该测试里静默该告警。真实违规以 `SKY_CSS_GUARD=error bash scripts/check-multidevice-css.sh` 为准。

#### A7 fabmenu `Action` 丢失 `ct` 标签 · ✅ 已核实，无功能影响
- 核实：`pkg/builder/core/controls.go` 的 `parseControls` 只处理 `Props` 的**顶层字段**和 `ct:"group"` 的嵌套结构体，**切片元素（`[]Action`）里字段的 `ct` 标签从不生成控件、也不参与校验**；`imagecarousel.go` 的注释也写明"切片字段没有 ct 声明，长度上限在这里兜住"。这些标签只参与 `registry_version.go` 的 schema 指纹。
- 所以去掉 `Action.URL` 的 `ct:"text,maxlen=500,..."` **没有功能损失**，它此前也**并未**限制过 URL 长度。
- **可选改进（P3）**：在 `fabmenu.Validate` 里补一条 URL 长度上限（500），与 `imagecarousel` 的写法一致。

### B. 契约与依赖结构

#### B1 契约越界 2 处 · P1 · S
| 位置 | 越界方式 |
|---|---|
| `internal/module/cart/inbound/http/cart_router.go:15` | 直接 import `user/inbound/http`（别的模块的 http 层） |
| `internal/module/blueprint/model/blueprint_model.go:8` | `model` 层 import `page/enums`（AGENTS.md：model 不得依赖别人） |

- **整改**：前者把需要的能力放进 `user/contract`；后者把枚举移到 `blueprint` 自己的 enums，或下沉到 `pkg/enums`。
- **验收**：脚本 `non_contract_violations` 为空，且 `model` 源层无跨模块边（`edges_by_source_layer.model` 为 0）。

另有 12 处 `dto → 其他模块 contract/dto`（如 `order/dto → project/contract`），不违反现行规则，列在附录 C，供评估。

#### B2 少数契约接口过宽 · P1 · M（**本条已按精确统计更正**）
- **方法**：用 `go/types` 统计「消费方模块对提供方 contract 接口的**实际方法调用**」（只统计经该接口类型的直接调用；经消费方自己定义的窄端口、或仅传递不调用的，不计入）。共 106 个「消费方—接口」对。方法数也按类型信息算（含内嵌接口），因此与上一版的文本统计不同。
- **结论**：
  - 方法数 ≥15 的 43 个对里，**36 个只用了 ≤3 个方法，38 个使用比例 <25%**。
  - **过宽集中在两个接口**：
    | 接口 | 方法数 | 直接调用它的消费方 | 每个消费方实际用到 |
    |---|---|---|---|
    | `project.ProjectService` | 20 | **18 个模块** | 最多 6（page），其中 10 个模块只用 1 个（都是 `List`） |
    | `page.PageService` | 48 | 8 个模块 | 最多 7（project），最少 1（product：`ListDrafts`；build：`RunPageBuildJob`） |
  - `ProductService`（82 个方法）反而**没问题**：只有 2 个模块直接调用它，各只用 1 个方法（`order`→`ListVariantOptions`、`contenttemplate`→`List`），其余消费方早已通过窄端口。上一版把它列为过宽是**错误**的（见第 6 节）。
  - `PublicationService`（31）被 `page` 用 21 个、`presentation` 用 16 个，使用率高，**不算过宽**。
- **`ProjectService.List` 的 77 个调用点（逐处核对返回值去向）**：

  | 用法 | 处数 | 说明 |
  |---|---|---|
  | 取第一个工程作默认选中（`projects[0].ID`） | **44** | inbound 37、service 7 |
  | 遍历取全部工程 ID/名称 | **22** | service 21、inbound 1 |
  | 整表传给模板（工程选择器） | 2 | |
  | 只判断有无/数量 | 1 | |
  | 其他 | 8 | 例：`customer_page_handle.go`、`membership_handle.go`、`pages_handle.go` 等，需逐个看 |

  即 77 处里 66 处只需要两个很小的能力：**"默认工程 ID"** 和 **"全部工程 ID 列表"**，却拿着含 20 个方法的完整 `ProjectService`。
- **整改**：在 `project/contract` 新增窄接口，例如 `ProjectLookup { DefaultProjectID(ctx) (string, error); ListProjectIDs(ctx) ([]string, error); Exists(ctx, id) (bool, error) }`，由 `project` service 隐式满足；上述 66 个调用点改用它。`PageService` 同理，按 8 个消费方各自声明窄接口（例如 `product` 只需要 `ListDrafts`）。不要新建适配包。
- **验收**：重跑 `ifaceusage`，`project.ProjectService` 的直接消费方从 18 降到 ≤5（需要主题、语言等较多方法的 page/presentation/block 可保留）；`routes.go` 里传 `projects` 的位置参数类型相应变窄。

#### B3 基础模块反向依赖上层模块 · P1 · M
- **现象**：`project` 是被依赖最多的基础模块（20 个消费方），但它自己依赖上层模块：
  ```go
  // internal/module/project/service/project.go
  type ProjectLinkDeps struct {
      StructureTemplates projectcontract.StructureTemplateOptionsPort            // 由 contenttemplate 提供
      TemplateExistence  contenttemplatecontract.TemplateExistenceTxReader
      LocaleRetire       projectcontract.LocaleRetirePort                         // 由 page 提供
  }
  ```
  实测 service 层 `project → contenttemplate`，且 `contenttemplate → project` 也成立，构成直接双向依赖（见 B4 清单第 8 对）。另外 B2 的统计显示 `project` 直接调用 `page` 的 7 个方法（`MarkStaleForTheme`、`RebuildStale`、`RefreshThemeForTheme`、`ReskinProjectForTheme` 等）。
- **整改（任选，需负责人决定）**：
  1. **方向反转**：`project` 只定义端口接口，**由 `contenttemplate` 与 `page` 在构造时向 `project` 注册各自的回调**（它们本来就依赖 `project`，方向顺理成章）。
  2. 把"工程删除前校验"和"主题变更后刷新"做成 `project` 内的注册表，各模块各自登记。
- **验收**：`project` 的 service 层不再 import 上层模块的 contract；脚本中 `project` 的 service 层 `fan_out` 降为 0。

#### B4 service 层直接互相依赖的 14 对模块与 13 模块环 · P2 · L（**本条已按精确求解更正**）
- **14 对直接双向依赖（service 层）**：

  | # | 模块对 | 说明 |
  |---|---|---|
  | 1 | block ↔ contenttemplate | |
  | 2 | block ↔ page | |
  | 3 | block ↔ presentation | |
  | 4 | comment ↔ product | `comment → product` 还引用了 `product/enums` |
  | 5 | content ↔ product | |
  | 6 | contenttemplate ↔ page | |
  | 7 | contenttemplate ↔ presentation | |
  | 8 | contenttemplate ↔ project | 见 B3 |
  | 9 | inventory ↔ product | 另有 outbound 层 inventory↔product 环，`inventory/contract → product/contract` |
  | 10 | navigation ↔ page | |
  | 11 | navigation ↔ presentation | |
  | 12 | page ↔ product | |
  | 13 | page ↔ publication | `page → publication` 还引用了 `publication/enums` |
  | 14 | presentation ↔ product | |

  inbound 层另有 12 对（含 `order ↔ user`、`block ↔ project`、`content ↔ contenttemplate`……），全量见 JSON 的 `mutual_pairs.inbound`。
- **最小断环分析（精确，对 13 个模块的环做子集 DP，不依赖任何排序假设）**：让 service 层无环**最少要断 14 条**依赖；对 44 条依赖逐条强制判断：
  - **3 条在每个最优解里都必须断**：`page → navigation`、`presentation → navigation`、`publication → page`。
  - **22 条在部分最优解里会断**（可选，由你决定哪个方向是"正确"的），见 JSON 的 `cut_in_some_optimal_solutions`。
  - **19 条从不需要断。**
  - 上一版列出的 14 条只是**其中一个**最优解，不是唯一解；以本节为准。
- **整改思路**：
  1. 先做 B3（拆 `project` 的反向依赖，去掉第 8 对）。
  2. 三条必断边的**实际调用情况**（类型级统计 + 源码核对）：
     - `publication → page`：`publication` 只用了 `page` 的**一个**窄端口方法 `PagePathKindLookup.KindsOfPaths`，而且是通过 setter `SetPagePathKinds`（`publication_service.go:34`，由 `routes.go` 里 `publications.SetPagePathKinds(pageSvc)` 调用）接入。**最容易断**：让 `page` 在调用 `publication` 时把路径类型作为参数传入，或由 `page` 向 `publication` 注册一个函数值，`publication` 不再 import `page/contract`。
     - `page → navigation`、`presentation → navigation`：`page` 持有完整的 `navigation.NavigationService`（`page_service.go:57`，构造函数参数），而反方向 `navigation → page`、`navigation → presentation` 已经只用窄端口（`PageMenuStalePort.MarkMenuStaleTx`、`PresentationStalePort.MarkInstanceMenuStaleTx/MarkInstanceNavigationStaleTx`，以及 `PageService.Detail`、`ListPageTitles`）。**建议方向**：让 `page`/`presentation` 也只依赖 `navigation` 的一个窄读口（它们需要的是编译期解析菜单的能力），而不是完整服务。`page` 具体用了 `NavigationService` 的哪些方法本次没有逐处追（类型级统计里没有直接调用，说明它是被当作参数传给编译管线的），**整改前需读代码确认**。
     - 另：`page`、`presentation` 已经通过 `publish.Fanout` 登记为依赖来源（`page_router.go:164-170`、`presentation_router.go:48-54`），变更通知类的依赖可以继续往这条机制上收，但上面三条边本身**不是**通知类，不要套用。
  3. `block`、`contenttemplate` 与 `page`/`presentation` 的三对互相依赖（第 1、2、3、6、7 对）多数是"引用扫描"（`ListBlockSourceRefs`、`FindPagesByDependency`）。可改成**由被引用方提供只读的引用查询窄接口**，引用方不要再反向依赖。
- **验收**：`feedback_arc_analysis_service.optimum_cut` 下降；`mutual_pairs.service` 的对数下降（目标：由 14 对降到 ≤5 对）。

#### B5 同一依赖在同一模块内被重复声明 · P1 · M
- **现象**：28 个字段在同一模块的多个依赖结构体里重复声明。典型：

  | 模块 | 重复字段 | 出现在 |
  |---|---|---|
  | order | `Projects`、`Warehouses` | `OrderConfig` 与 `OrderSetupDeps` |
  | product | `Templates`、`Projects`、`Presentations` | `ProductLinkDeps`、`ProductSetupDeps`、`DetailTemplateDeps`、`ProductConfig` |
  | purchase | `Projects`、`Stock` | `PurchaseConfig` 与 `PurchaseSetupDeps` |
  | inventory / contenttemplate | `Projects` | Config 与 SetupDeps |
  | navigation | `Blocks`、`Instances`、`Pages`、`Projects`、`Queue` | 5 个结构体 |
  | page / presentation | 5 个 / 8 个 | `ModuleConfig` 与 `LinkDeps` |

  全量清单见 JSON 的 `dup_field_across_structs`。
- **整改**：每个模块只保留**一个** `Deps` 结构体（命名字段），覆盖构造、晚接、挂载；模块内部决定哪部分给 service、哪部分给 handler。真正成环的依赖仍保留 `Link`。
- **验收**：脚本 `dup_field_across_structs` 清零（`DB`、`Platform` 除外）。
- **试点**：`order`、`product`、`page`、`presentation`。

#### B6 Config→Link 逐字段搬运 · P1 · S
- 18 处 `X: c.X,` 形式的纯搬运：`presentation_router.go` 8、`page_router.go` 5、`product_router.go` 3、`navigation_router.go` 2；`page_service.go` 的 `Link` 里还有 8 段手写 `if d.X != nil { s.x = d.X }`。
- **整改**：随 B5 一并消除；nil 合并抽成小工具函数。
- **验收**：脚本 `copy_mappings` 清零。

#### B7 http 层与 service 层各有一份同名 LinkDeps · P1 · S
- `navigation:NavigationLinkDeps`、`product:ProductLinkDeps` 在 http 与 service 两层各定义一份，http 版本大多只是转发。
- **整改**：http 层删除自己的定义，用类型别名指向 service 的那一份；多出来的字段挪到 Setup。
- **验收**：脚本 `duplicate_link_types` 为空。

#### B8 构造函数位置参数过长 · P1 · S
- `orderservice.NewService(db, product, stock, stockRows, guest, webhooks, projects, warehouses, warehouseSource, stockProbe, currencies, membership)`：12 个位置参数；同一个库存对象因接口不同被传两次。
- **整改**：改成接收一个命名字段的 `Deps`。
- **验收**：`go build ./... && go test ./internal/module/order/...` 通过。注意 `projectservice.NewService` 全仓有 127 处调用（非测试仅 1 处），改它的签名要批量替换，**建议最后做**。

#### B9 组合根 `routes.go` · P1 · M
- 636 行、60 个 import；服务被反复手传：`projects` 28 次、`pageSvc` 19 次、`products` 16 次、`inventories` 14 次。适配器重复构造：`assignables.New(adminMod.Service)` 5 次、`purchasestock.New(inventories, inventories, inventories)` 2 次、`orderstock.NewWarehouseSource(inventories)` 2 次。
- **整改**：① 适配器只构造一次（S）；② `installModules` 按域拆成 `installCore / installContent / installCommerce / installAI`，各自返回具名的服务集合结构体，显式、不引入容器（M）；③ 随 B2 把 `projects` 换成窄接口。
- **验收**：`wc -l internal/routers/routes.go` ≤ 300，`go test ./internal/routers/...` 通过。

#### B10 `Set*` 方法 56 个 · P2 · M
- 21 个模块共 56 个：page 10、mail 5、ai 5、order 4。部分是合法的运行期配置（如 `SetCipherSecret`），部分是 11-17 收敛 setter 后遗留的接线 setter。
- **整改**：逐个判断：接线用途的并入 `Link`/`Deps`；配置用途的保留；仅测试用的挪到 `export_test.go`。
- **验收**：总数下降，剩下的每个在注释里写明保留理由。

#### B11 outbound 适配包 15 个 · P2 · M
- 共约 1700 行，最大的 `inventory/outbound/orderstock` 337 行、`navigation/outbound/source` 210 行，多数 50–150 行。
- **整改**：逐个读代码分类：**纯转发**（提供方服务直接满足窄接口，删除适配包）与**真翻译**（做了类型转换或聚合，保留）。优先看 ≤100 行的（`currencydict` 53、`checkoutcountries` 63、`aipermdirectory` 63、`publishrecord` 53、`contenttemplate` 57）。**这一条我没有逐个读，是待做的核实项，不是结论。**
- **验收**：纯转发的适配包被删除，`routes.go` 对应的 `xxx.New(...)` 调用消失。

#### B12 隐式依赖（不体现在 import 里）· 记录项
本次**已枚举**运行期建立的耦合，整改时要一并考虑，避免只看 import 图：
| 机制 | 参与方 |
|---|---|
| `publish.Fanout` 登记 | `page`、`presentation` 各自登记依赖来源与重建执行体；`product`、`contenttemplate`、`navigation`、`content` 通过 `DependencyInvalidator`/`Fanout` 发失效 |
| 实体/集合注册表 | `product` 通过 `RegisterSources(contentMod.Entities, contentMod.Collections)` 向 `content` 注册（`routes.go:324`） |
| 构建执行体 | `build` 通过 `RegisterExecutors(pageSvc, instances)` 持有 `page`、`presentation`（`routes.go:448`） |
| MCP 工具注册 | 13 个模块各自注册工具：ai、analytics、block、comment、content、inventory、mail、membership、navigation、order、page、product、user |
| 后台任务 | 12 个模块在 `routes.go` 里逐个 `a.tasks = append(...)`，漏加一行该模块的任务就不会启动，且不报错 |
| 仅测试中出现的跨模块依赖 | 3 条：`ai→order`、`ai→page`、`project→workbench`（测试代码 55 条跨模块依赖里，仅这 3 条生产代码里没有） |

#### B13 `dto → 其他模块` 12 处 · P3 · 评估即可
见附录 C；不违反现行规则。

### C. 组件体系

#### 组件现有两处注册位置（新发现）
`core.Types()` 注册了 **86** 个类型：`pkg/builder/components/*` 下 73 个目录各注册 1 个（73），另外 **13 个业务型组件在 `internal/builder/extensions/*`**（product、addtocart、articlelist、orderlist、productlist、nav、cardstack、productselector、checkoutform、productcard、carticon、searchresults、userforms），它们走独立的 `extensions.go` 登记。所以"加一个组件"的注册点因类别而异，上一版只覆盖了前一类。

加一个组件当前要改的位置（以 `toggleswitch` 为例，其它同构）：

| 类别 | 文件 |
|---|---|
| 自有（7 个） | `<comp>.go`、`jet.go`、`<comp>.jet`、`<comp>.css`、`enhance.ts`、`assets/enhance.js`（生成物）、`<comp>_test.go` |
| 共享、手改（4 个） | `pkg/builder/components/builtins.go`、`pkg/builder/editor/src/js/editor/catalog.ts`、`pkg/builder/component_template_contract_test.go`（夹具）、`pkg/builder/frontend_defaults_test.go`（组件数量） |
| 共享、生成物（已入库） | `catalog.js(.gz)`、`bundle.min.js(.gz)`、`generated-contracts.js(.gz)` |

#### C1 注册改为自动 · P1 · M
- `builtins.go` 靠手写 `_ import`；`catalog.ts` 的顺序是一行写死、约 40 个 key 的数组。
- **整改**：① 用 `go generate` 扫描 `pkg/builder/components/*` 生成 `builtins.go`；`internal/builder/extensions/extensions.go` 同样处理；② `catalog.ts` 的顺序改为由组件 `Palette()` 里的 `Order` 字段生成。
- **验收**：新增组件目录后，**不修改** `builtins.go`、`catalog.ts`；遗漏会被测试发现。

#### C2 去掉测试里写死的数量 · P1 · S
- `pkg/builder/frontend_defaults_test.go:58` 的 `len(core.Types()) != 86`、`:61` 的 `len(passed) != 69`。测试注释自己写着"三处要一起改"。
- **整改**：把数量断言改成"每个类型都有 Palette/Validate/默认 props"这类性质断言。
- **验收**：新增组件目录后这两处**不改数字**就通过。

#### C3 生成物移出 git · ✅ 方案已拍板（见 [T22](docs/archive/root-tasks/T22-生成物移出-git.md)）
**精确事实**（干净检出实验：用 `git worktree` 检出 HEAD，删除全部生成物，再重生成）：
- 带生成标记的入库产物 **177 个**，另有预压缩 `.gz` **100 个**，共 **277 个、3.8MB**（上一版的"约 310 个"是启发式高估）。分布：`pkg/builder/editor/assets` 82、`internal/templates/static/js` 75、`pkg/view/ui/assets` 74、vendor/css 9、组件与扩展的 `assets/enhance*.js` 若干。
- 没有生成物时 `go build ./...` **失败**（`go:embed` 找不到 `assets/enhance.js` 等），这正是 `scripts/check-assets-fresh.sh` 注释里说"提交进仓库是因为 go:embed 需要编译期存在"的原因。
- `cmd/assetbuild` 只依赖 `pkg/jsonx、logger、pathkit、publish、staticasset`，**不依赖被嵌入的产物**，所以没有鸡生蛋问题。**连续运行两次 `go run ./cmd/assetbuild` 后，277 个文件全部与 HEAD 字节一致**，`-check` 通过，`go build ./...` 通过。第一次运行不会生成 `.gz`（它枚举磁盘文件，此时 `.js` 还不存在），所以需要跑两遍——由 [T09](docs/archive/root-tasks/T09-assetbuild-一次运行应完成两遍生成.md) 改为单次运行完成两遍。
- **已拍板方案**（负责人已接受「干净克隆必须先 `go run ./cmd/assetbuild` 才能 `go build`」）：由 `assetbuild` 自动维护 `.gitignore` 受管区块 + 单次完成两遍生成 + CI/dev/deploy 构建前统一先跑 `assetbuild`（详见 [T22](docs/archive/root-tasks/T22-生成物移出-git.md)）。

#### C4 组件脚手架 · P1 · M
- `go run ./cmd make component <name>`（或 `scripts/new-component.sh`）一次生成 7 个自有文件的骨架。
- **验收**：用它生成一个示例组件，`go test ./pkg/builder/...` 通过，且不手改任何共享文件（依赖 C1、C2）。

### D. 工程化与可维护性

#### D1 page 与 presentation 的重复度 · ✅ 已核实：**重复很少**（上一版的怀疑不成立）
- 方法：对 `page/service` 与 `presentation/service` 的函数（≥15 行）做标识符归一后的 6-gram Jaccard 相似度（`scripts/audit-tools/dup-publish.py`）。
- 结果：`page/service` 有 166 个 ≥15 行的函数、共 6561 行；其中相似度 **≥0.5 的只有 18 个函数 528 行**，**≥0.7 的 10 个 276 行**，**≥0.85 的 7 个 158 行**。几乎完全相同（≥0.91）的是一组"待重试回执收敛"函数：`startPendingReceiptConvergenceScheduler`（1.00）、`oldestPendingReceiptAge`、`PendingReceiptBacklog`、`logPendingReceiptConverge`、`PendingReceiptStatus`、`ensureActionTargetUnused`（1.00）。
- **含义**：`page_publish.go` 3367 行、`presentation_publish.go` 2125 行**大都不是重复代码**，而是各自的业务逻辑。所以"合并这两个模块"没有依据；真正可做的是把那组回执收敛函数（约 100 行）抽到 `pkg/publish`。
- **局限**：只比较了 ≥15 行的函数，函数内部的局部重复没有比较。

#### D2 其他超大文件 · P3 · M
超过 1500 行的生产文件：`page/service/page_publish.go` 3367、`ai/service/ai_catalog.go` 2538、`presentation/service/presentation_publish.go` 2125、`ai/service/ai_session.go` 1951、`mail/service/mail_automation.go` 1949、`cmd/write-contracts/main.go` 1916、`product/service/product_variant.go` 1633、`user/inbound/http/customer_page_handle.go` 1538、`product/service/product.go` 1523。按职责拆分，不改行为，不急。

#### D3 词条数据集中在一个 3MB 文件 · P2 · M
- `public/schema/tables/sys_i18n.sql` 3.0MB，任何界面 key 的新增都改它，并行分支必然冲突。
- **整改**：把词条数据段按模块或类别拆成多个文件（`schema.Apply` 的装载顺序要保持确定）。
- **验收**：空库建库测试通过，`sys_baseline` 摘要按既有流程更新，`check-i18n-keys-seeded.sh` 通过。

#### D4 门禁失败信息不指向修复位置 · P2 · M
- `scripts/` 77 个文件、`public/test/architecture` 38 个测试文件，及大量 `*-allow.txt`/`*-baseline.txt`。失败时多数只说"违反了哪条规则"。
- **整改**：在最常触发的门禁（令牌兜底、golden、词条登记、权限缺口）的失败信息里加"修复指引"；白名单统一加"为什么在名单里、谁负责清理"的注释。

#### D5 历史任务文档体积 · P3 · S
- `TASK-framework-foundation.md` 273KB，主体是二十七轮历史记录。把"当前仍有效的契约与约定"提炼成短文档（≤20KB），历史部分移入 `docs/archive/`。

#### D6 个别测试很慢 · P3 · S
- `pkg/builder/components/slider` 单包 105 秒。先用 `go test -v` 看逐用例耗时再决定。

## 5. 建议的处理顺序（给第三方）

```mermaid
flowchart LR
  P0["批 0：提交已修复项 + A3、A5"] --> C["批 C：C1、C2、C4"]
  P0 --> P1a["批 1：B1、B6、B7、B9(适配器去重)"]
  P1a --> P1b["批 2：B5/B8 试点(order、product、page、presentation)"]
  P1b --> P1c["批 3：B2 窄接口(ProjectLookup 优先) + B3 project 反转"]
  P1c --> P2["批 4：B4 三条必断边 + B10/B11"]
```

| 批次 | 内容 | 完成判据 |
|---|---|---|
| 批 0 | 提交 A1、A2、A4（已在工作区）；做 A3、A5（zip 去留）；A6 视情况 | `go test ./pkg/builder/...`、`bash scripts/check-all.sh` 全绿；`git status` 干净 |
| 批 C | C1、C2、C4（C3 待确认） | 加一个示例组件，不改共享文件 |
| 批 1 | B1、B6、B7、B9 中"适配器只构造一次" | 脚本对应指标清零 |
| 批 2 | B5、B8 先在 order、product、page、presentation 试点，每个模块一个提交 | `dup_field_across_structs` 下降；`routes.go` 行数下降 |
| 批 3 | B2：先做 `ProjectLookup`（66 个调用点，机械替换，**收益最大**）；B3 | `ifaceusage` 中 `ProjectService` 直接消费方 ≤5 |
| 批 4 | B4 的 3 条必断边（`page→navigation`、`presentation→navigation`、`publication→page`）、B10、B11 | `mutual_pairs.service` 对数下降 |

**通用要求**
1. 一个任务一个提交，提交信息写明编号（如 `refactor(order): B5 合并依赖结构体`）。
2. 每次提交前：`go build ./... && go vet ./... && go test ./pkg/builder/... ./internal/...` 与 `bash scripts/check-all.sh`。
3. 每个批次结束重跑三个审计工具，把关键指标贴进提交说明。
4. 重构类任务**不得改变**路由、权限、错误 key、发布产物字节（A2 之后 golden 是红线）。

## 6. 本次核实后被更正的结论（诚实记录）

| 上一版的表述 | 核实结果 |
|---|---|
| `ProductService`（61 方法）被 13 个消费方使用、过宽 | **错误**。按类型信息精确统计，它有 82 个方法，只有 2 个模块直接调用、各用 1 个；其余消费方早已通过窄端口。过宽集中在 `ProjectService` 与 `PageService` |
| 最少断 14 条依赖，并列出 14 条候选边 | 14 是对的，但那 14 条只是**其中一个**最优解。精确求解后：3 条必断、22 条可选、19 条从不需要断 |
| `page`/`presentation` 两个发布文件可能大量重复，也许该合并 | **不成立**。函数级相似度≥0.7 的仅 10 个函数 276 行 |
| 生成物约 310 个 | 精确为 277 个（177 + 100 个 .gz），3.8MB |
| 组件数量不一致 73 vs 86 原因未知 | 已查明：13 个业务型组件在 `internal/builder/extensions` |
| `Action` 丢 `ct` 标签可能造成校验失效 | 已核实无功能影响 |
| 全量 `routes.go` 里 `projects` 27 次 | 脚本精确计数为 28 次 |
| `bare-hover` 警告是一处产物违规 | 来自测试夹具，不是组件缺陷 |

## 7. 仍然无法确认的事项

| # | 事项 | 原因 |
|---|---|---|
| 1 | 11-16 的"模块自装配 + 容器"为何在 11-17 被退役 | 已检索提交信息与现存文档：**只有结论，没有写明原因**。无法从仓库里还原，需要问当时的决策者 |
| 2 | B11 里 15 个适配包哪些是纯转发 | 本次没有逐个读，是待做的核实项 |
| 3 | B2 里 `ProjectService.List` 的"其他 8 处"具体用途 | 已定位文件，没有逐处解读 |
| 4 | B4 里 22 条"可选"边该断哪个方向 | 取决于业务上谁该依赖谁，只能由负责人判断 |
| 5 | C3 的 CI/部署侧影响 | 我没有部署环境信息，只在本地做了干净检出实验；`deploy.sh` 里未发现 `go build`，实际部署方式未知 |
| 6 | 只覆盖了生产代码 import 与运行期注册的**枚举**，未覆盖运行期**数据流**依赖（如通过数据库表隐式共享） | 超出静态分析范围 |

## 附录 A：被依赖最多 / 依赖最多的模块
被依赖（fan-in）：`project` 20、`page` 12、`product` 10、`presentation` 8、`contenttemplate` 7、`block` 7、`sysconfig` 5、`content` 5。
依赖（fan-out）：`workbench` 12（聚合型，合理）、`page` 10、`presentation` 8、`product` 8、`content` 6、`contenttemplate` 6、`navigation` 6、`order` 6。

## 附录 B：宽接口的消费方实际使用（精确，节选）

| 接口（方法数） | 直接消费方 → 实际用到的方法数 |
|---|---|
| `project.ProjectService`（20） | page 6、presentation 4、block 3、product 3、order 2、membership 2、contenttemplate 2、workbench 2，其余 10 个模块各 1（user、purchase、masterdata、knowledge、analytics、content、seo、skill、inventory、navigation） |
| `page.PageService`（48） | project 7、content 3、workbench 3、block 3、navigation 2、contenttemplate 2、product 1、build 1 |
| `product.ProductService`（82） | order 1、contenttemplate 1 |
| `inventory.InventoryService`（49） | product 2 |
| `order.OrderService`（60） | cart 3 |
| `presentation.PresentationService`（25） | workbench 2、block 1、navigation 1 |
| `contenttemplate.ContentTemplateService`（16） | presentation 4、product 4、content 3、workbench 2、block 1 |
| `publication.PublicationService`（31） | page 21、presentation 16（使用率高，不算过宽） |

完整数据：`docs/archive/audit/iface-usage-exact-20261201.json`。

## 附录 C：`dto → 其他模块` 12 处
`analytics/dto→project/contract`、`block/dto→project/contract`、`cart/dto→order/contract`、`contenttemplate/dto→project/contract`、`i18n/dto→sysconfig/contract`、`masterdata/dto→project/dto`、`membership/dto→project/contract`、`navigation/dto→project/contract`、`order/dto→project/contract`、`page/dto→project/contract`、`project/dto→sysconfig/contract`、`purchase/dto→project/contract`。

## 附录 D：契约层之间的依赖（7 条，无环）
`contenttemplate→block`、`inventory→product`、`page→block`、`presentation→block`、`presentation→page`、`product→project`、`user→mail`。
