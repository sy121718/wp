# T61-A｜新模板引擎能力全仓探寻与收益分级盘点

> 只读盘点产出，不改业务代码。对应任务书 `docs/archive/tasks/T61-新模板引擎能力全仓探寻与应用落地.md` 第一节。
> 盘点时间基线：HEAD = `efdee0813`（`318dcb5b6` 为其父提交，两项前置均已落地）。

## 一、能力基线对账

| 能力 | 实现位置 | 状态 |
|---|---|---|
| `slot` / `slotRaw` / `yieldSlot` / `hasSlot` | `pkg/view/engine/funcs_view.go:20-80`，注册 `pkg/view/engine/default.go:56-59` | 已落地 |
| `includeFirst` | `pkg/view/engine/funcs_view.go:87-152`，注册 `default.go:60` | 已落地 |
| `classList` | `pkg/view/engine/funcs_view.go:160-210`，注册 `default.go:61` | 已落地 |
| `isLast` | `pkg/view/engine/funcs_view.go:213-230`，注册 `default.go:62` | 已落地 |
| `RenderHooks` / `RenderContext` | `pkg/view/engine/lifecycle.go:25-97` | 已落地 |
| `ThemeFallbackResolver` / `ChainResolvers` | `pkg/view/engine/lifecycle.go:103-149` | 已落地 |
| `cmd/jetcheck` 白名单 | `cmd/jetcheck/main.go:274-285` | **缺 7 个新函数名**（误报源） |
| `pkg/view/jet` 生命周期接入 | — | **零引用**（未接） |

**结论**：能力层已完备，消费层为零。T61-B 是整个任务的实际起点。

## 二、与任务书原文的偏差（以实测为准）

| 任务书表述 | 实测 | 处置 |
|---|---|---|
| 「`internal/templates/` 全部 42 处条件 class」 | 26 个文件 / **81 处**（`rg -o 'class="[^"]*\{\{'`） | 按 81 处分级，见第五节 |
| 「`breadcrumb` / `stepper` 等 Go 侧 `IsLast` 纯展示派生字段」 | `IsLast` 仅存在于 **`stepper`**（`stepper/jet.go:20,51` + `stepper.jet:7` + 测试）；`breadcrumb` 用的是 `it.Current` / `it.Separator`，**无尾项字段** | `stepper` 走 `isLast` 替代并删字段；`breadcrumb` 只做 `classList` |
| T61-B.4「修清 `internal/templates` 既有测试夹具红」 | 已由提交 `12dc1d67f` 修完，实测 `go test ./internal/templates/...` 绿（6.5s） | **该项无待办**，不再动夹具 |

## 三、方向 1｜后台渲染基础设施（T61-B）

| 项 | 现状 | 分级 |
|---|---|---|
| jetcheck 登记 7 函数 | `builtinFuncs` 缺 7 项 | **P0**（不做则全仓模板扫描持续误报，后续 C/D/E 的模板改动无法用门禁自证） |
| `pkg/view/jet` 接 `RenderContext` + `AfterRender` | 零引用 | **P0**（慢渲染无观测手段） |
| 诊断页「模板渲染」分组 | 诊断页框架已存在（`DiagnosticsPageResp.Sections[]`），无渲染指标 | **P0**（接入成本低，收益直接） |
| `WithThemeOverlay` / `Resolve` 挂载点 | 无 | P1（B.3 与 D.1 是同一件事，合并到 D 实施，避免两处挂点） |

## 四、方向 2｜后台公共 UI 部件（T61-C）

`pkg/view/ui/templates/admin/partials/` 共 26 个部件。按「是否已有多段结构可被插槽替代」分级：

| 部件 | 现有可插槽化的硬参数 | 分级 |
|---|---|---|
| `card_shell.html` | `cardOpen(title, hint)` 只有标题+说明，动作按钮无处放（注释已承认） | **P0** |
| `modal_shell.html` | `modalOpen(id, title, …)` + `modalFoot()`，头部不可定制 | **P0** |
| `drawer_shell.html` | `drawerClose(saveLabel, cancelLabel, allowed)` 底栏写死 | **P0** |
| `list_shell.html` | 卡内左上名称 / 右上动作+工具栏在注释里描述但由页面自己拼 | **P0** |
| `form_shell.html` | 已有 `actions` 区 | P1（可补 `header`） |
| `tabs_shell.html` / `bulk_bar.html` / `page_title.html` | 结构单一，无多段 | Skip |
| 其余 18 个（badge / csrf_field / empty_state / pagination 等） | 原子部件，无插槽需求 | Skip |

**样板页候选**（页头操作区 / 底部按钮区 / 递归导航覆盖）：
- `internal/templates/admin/order/orders.html`（条件 class 4 处，列表页典型）
- `internal/templates/admin/order/aftersales.html`（6 处）
- `internal/templates/admin/contenttemplate/content_templates.html`（5 处）
- `internal/templates/admin/knowledge/components/nav.html`（3 处，**递归导航树**，零串槽验证点）
- `internal/templates/admin/dashboard.html`（3 处）

## 五、方向 4｜后台业务模板（T61-E）

**口径修正（重要）**：初版用 `class="[^"]*\{\{` 计数得 81 处，其中含 `.Classes` 等纯类名插值。真实「条件 class 拼接」口径是 `class="[^"]*\{\{\s*if`（必须吃 `{{if` 紧凑写法，本仓大量使用 `class="wb-seg-btn{{if …}}"`）：

**71 处**，26 个文件。按文件降序（只列 ≥3 处）：

| 文件 | 处数 | 分级 |
|---|---|---|
| `internal/templates/fragments/settings_panel.html` | 36 | **P0**（单文件占 51%，且全是 `wb-seg-btn` 同构片段，一次抽取收益最大） |
| `internal/templates/admin/order/aftersales.html` | 6 | P1 |
| `internal/templates/admin/order/order_pending.html` | 5 | P1 |
| `internal/templates/admin/contenttemplate/content_templates.html` | 5 | P1 |
| `internal/templates/admin/knowledge/components/nav.html` | 3 | **Skip**（实测是 `{{if X}}btn-primary{{else}}btn-ghost{{end}}` 二选一，不是单条件追加；`classList` 要写成两个互补条件对，可读性下降） |
| `internal/templates/admin/dashboard.html` | 3 | P1 |
| `internal/templates/admin/order/orders.html` | 2 | P1（C 阶段已改为 2 处） |
| 其余 19 个文件 | 各 1 处 | **Skip**（单处条件拼接，改后不更清晰） |
| `internal/templates/components/*.jet`（4 个 `_` 包装模板） | 各 1 处 | Skip（包装模板，改动风险高于收益） |

模板内**没有**手写 `len(x)-1` 尾项判断（A2 扫描命中的全在 `*_test.go` 与 `document_body.go` 的非模板逻辑里），故 E 阶段的 `isLast` 落地面只在组件侧（`stepper`）。

## 六、方向 3｜可视化组件与构建期主题覆盖（T61-D）

### 6.1 主题覆盖链

| 事实 | 位置 |
|---|---|
| 组件模板是**运行时 Jet**（`//go:embed` → `core.RegisterTemplate`） | `pkg/builder/components/card/card.go:190-194` |
| 组件注册表 | `pkg/builder/core/template_registry.go` |
| 渲染主链 | `pkg/builder/jetview.go:160` `renderView` → `set.GetTemplate("_nodewrap")` |
| 组件 Set 构造 | `internal/templates` 的 `NewEmbeddedComponentSet()` / `NewComponentSet(dir)` |
| Set 注入点 | `pkg/builder/builder.go:229` `WithComponentSet(*jet.Set)` |
| 主题标识 | `pkg/builder/theme_settings.go:25` `ThemeID string` |
| 缓存键 | `pkg/builder/nodecache.go:109` `nodeArtifactKey(...)`；`themeDigestOf` 在 193 行 |

**结论**：任务书假设成立 —— 组件模板确实是运行时 Jet，`ThemeFallbackResolver` / `includeFirst` / `classList` / `isLast` 全部可用。唯一注入点是 `NewComponentSet` 家族的 Set 构造。分级 **P0**（这是任务书点名的能力，且注入点唯一、成本可控）。

### 6.2 组件 `classList` / `isLast` 改造

54 个组件目录。**口径修正**：初版用宽口径得 103 处含大量「整段动态类名插值」（`class="{{ .Classes }} sky-x-{{ … }}"`），那类改不了也不该改。真实「条件 class 拼接」口径 `class="[^"]*\{\{\s*if` 下：

- **改造前**：约 46 处，分布 22 个组件。
- **D 阶段改造后剩 16 处 / 12 组件**（`slider` 2、`languages` 2、`heading` 2、`button` 2、`layoutslot`／`infoboxcarousel`／`infobox`／`imagecarousel`／`image`／`form`／`filterchips`／`accordion` 各 1）。

已完成的组件（D 阶段）与依据：

| 组件 | 改造 | 分级 |
|---|---|---|
| `timeline` | 6 处 → `classList` | 已完成 |
| `gallery` | 6 处 → `classList("gi", item.Class)`（骨架类是无条件参数位，不是条件对） | 已完成 |
| `button` | 2 处骨架类 → `classList`；2 处 `bt-icon-shift` **保留** | 已完成（部分） |
| `pricingtoggle` | 4 处 → `classList`（含 `not .V.Monthly` 条件对） | 已完成 |
| `treemenu` | 4 处 → `classList` | 已完成 |
| `breadcrumb` | 1 处 → `classList`；**无 `IsLast` 字段**（用 `it.Current`） | 已完成 |
| `stepper` | 2 处 → `classList` + `isLast(i, .V.Steps)`；Go 侧 `StepView.IsLast` 字段已删除 | 已完成 |
| `tabs` / `hamburger` / `sidebarcollapse` | 各 1 处 → `classList` | 已完成 |
| `infoboxcarousel` | 2 处整卡 `is-bg` → `classList`；圆点 `has-icon` **保留** | 已完成（部分） |

**`card` / `dialog` / `container` 明确 Skip，且是实测结论**：
- `card` / `dialog`：唯一条件处是「整个 `class` 属性输出与否」（`{{ if .V.Class }} class="{{ .V.Class }}"{{ end }}`）或全在 `data-*` 属性上，`classList` 表达不了「不输出该属性」。
- `container`：`class="[^"]*\{\{\s*if` 实测 **0 处**；它的条件全在 `data-modal-*` / `data-drawer-*` / `data-bg-*` 属性上。初版审计的「4 处」是 `data-class` 被宽口径误匹配。

`IsLast` 字段消费者核对：仅 `pkg/builder/components/stepper/stepper.jet:7` 与 `stepper_test.go:55-56`，无跨包消费者 → 已安全瘦身。

### 6.3 `classList` 的真实契约边界（D 阶段实测，必须记进 E 阶段与文档）

`classList` 的**条件对形态只认 bool**：`("cls", <bool>)`。凡条件是「字符串真值」都不能直接对折 —— 引擎会把它当**类名**拼进输出：

| 误用写法 | 实际产出 | 结论 |
|---|---|---|
| `classList("bt-icon", "bt-icon-shift", .Props.Icon.HoverShift)`（值是 `"4px"`） | `class="bt-icon bt-icon-shift 4px"` | 破坏等价，必须保留 `{{ if }}` |
| `classList("sky-slider-dot", "has-icon", d.Icon)`（值是整段 SVG） | `class="sky-slider-dot has-icon &lt;svg…&gt;"` | 破坏等价，必须保留 `{{ if }}` |

唯一等价写法是 `classList("base", map("mod", .Str))` —— 但可读性比原 `{{ if }}` 更差，按「改完更难读的不改」判据一律保留原样。E 阶段动后台模板时同样适用这条。

## 七、分级汇总

**P0（必改，本任务交付）**
1. jetcheck 登记 7 函数（B.1）
2. `pkg/view/jet` 生命周期 + 诊断页分组（B.2/B.3）
3. 四个壳多具名插槽（C.1）
4. 主题覆盖链（D.1）
5. `timeline` / `gallery` / `button` / `treemenu` / `pricingtoggle` / `infoboxcarousel` / `stepper` / `breadcrumb` / `tabs` / `hamburger` / `sidebarcollapse` 的 `classList` / `isLast`（D.2，**已完成**；`container` 经实测无此类片段，已从清单移除）
6. `settings_panel.html` 36 处条件 class（E.1）

**P1（中收益样板，本任务交付）**
7. 3–5 个后台样板页 + ui-kit 陈列（C.2/C.3）
8. `slider` / `languages` / `heading` 与任务书点名的 `card` / `dialog` / `tabs` / 导航类（D.2）
9. `aftersales` / `order_pending` / `content_templates` / `orders` / `nav` / `dashboard` 的条件 class（E.1）
10. `docs/ui-components.md` 速查表（E.2）

**Skip（明确不动）**
- 27 个只有 1 处条件 class 的组件
- 20 个只有 1 处条件 class 的后台模板
- `form_shell` 之外的 18 个原子部件（badge / csrf_field / empty_state / pagination / pagination 等）
- 无条件拼接的模板

## 八、任务书未提及但盘点中发现的顺手优化

1. **`pkg/builder/components/builtins.go` 与 `internal/builder/extensions` 的模板注册是两套并行注册**（组件用 `core.RegisterTemplate`，扩展也用它）。主题覆盖链一旦接入 Set，要确认扩展模板同样受覆盖 —— 否则会出现"内建组件可覆盖、扩展组件不可覆盖"的不一致。已在 D 的验收里加这条。
2. **`cmd/jetcheck` 的 `builtinFuncs` 缺项不止影响 7 个函数**：它把"模板关键字"和"内置函数"混在一张表里（`if`/`range`/`block` 与 `len`/`isset` 同表）。可在补登记时按类别分块注释，降低后续漏登记概率 —— 属顺手整理，不改判据语义。
3. **`internal/templates/components/` 只有 4 个 `_` 前缀包装模板**（`_nodewrap` / `_node_render_failure` / `incomplete` / `_placeholder`），没有"默认主题片段目录"。D.1 若要把覆盖目录落成实体目录，应新建而非塞进 `components/`，避免与包装模板混层。
