# 前端归一设计

本文是设计决策与实施约束，不是过程记录。所有数字均为实测值。

配套：[frontend-audit.md](frontend-audit.md) 记录安全、稳定性与性能缺陷清单。

## 结论

**不换框架**，把后台界面从"片段拼接"升级为"带契约的组件"，同时消掉取词噪音与 `hx-target` 重复。

四条已定约束：

1. 传输层保持 **htmx 4.0.0**，不引入 Unpoly / Turbo / Datastar
2. 渲染层保持 **Jet v6.3.3**（当前为后台页面 Set 与组件 Set 两个实例，见第零节）
3. 组件模型向 `pkg/builder/components/` 看齐（props + children 递归）
4. 浏览器原生能力按**渐进增强**使用：特效与动画不得承载核心功能，编译产物必须带能力守卫（见第九节）

---

## 零、已被任务书取代的结论（以 [frontend-taskbook.md](frontend-taskbook.md) 为准）

本文是设计与论证材料，保留推导过程。以下六条在后续核验中被推翻或改写，**实施时不要照本文执行**：

| 本文旧结论 | 现状 | 依据 |
|---|---|---|
| 第 2 步「片段目录归一」：把 4 个物理目录合并、废掉 `../partials/` | **不执行**（任务书 T8 已取消） | `internal/templates/ui_mount.go` 的 `compositeFS` 按**逻辑键**叠加三层，4 个物理目录在运行期本来就是 2 个逻辑目录，`../partials/badge.html` 解析正确 |
| 第 3 步「把 `hx-target`/`hx-swap` 写进组件内部」 | **改为只读子树用容器声明 `:inherited`** | htmx 4 的 `implicitInheritance` 默认 false，官方迁移路径是显式继承；塞进组件只是把重复从调用点搬到组件里，重复数不变。写 form 仍按现行判据自持 target/swap |
| 「`hx-post` 197 处应收敛到 `data-write`」 | **不收敛** | `data-write` 的职责是 CSRF + 响应校验 + 错误区 + 生命周期 + 成功动作，不是 `hx-post` 的替代品。需要的只是"该认领的表单认领"，不是归零 |
| 「改 `renderView` 加缓冲做节点隔离」 | **改为统一包装模板** | 所有组件渲染（含根节点、扩展集合、引用块、菜单面板）统一经根级 `_nodewrap.jet`；子节点与根节点不再走两套隔离机制，也不再区分"发布直写不缓冲"。详见任务书 T3 |
| 「`incomplete` 只阻断发布的一部分」/「校验期就地补 `node.Props`」 | **副本制 + 发布全阻断** | 保存链复用同一个 `*Page` 序列化入库，就地补默认值等于改存储；incomplete 与 invalid 一样阻断发布，区别只在编辑器文案 |
| 「Jet 单一 Set」 | **当前是两个独立 Set**：后台页面 Set（`pkg/view/jet/jet_render.go:41`，扩展名 `{"", ".html"}`）与组件 Set（`internal/templates/components_embed.go:39`，扩展名 `{"", ".jet"}`，`sync.Once` 单例）。两者经 `owned_templates.go` 共享组件模板，但不是同一个 Set | 两者职责与失败域不同，本轮按现状保留。**扩展名不同不构成"物理上无法共用"的证明**；是否合并属独立架构判断，不在本任务范围 |

其余结论（不换框架、htmx 4.0.0、Jet v6.3.3、组件模型向 `pkg/builder/components/` 看齐、原生能力渐进增强）**依然有效**。

> 第八节（可视化编辑器编译容错）保留了最初的推导，其中「在 `Atom.Validate` 里就地深合并」「`renderView` 加缓冲」「5 个组件」已被任务书 T1–T3 改写。该节仅作背景，实施一律以任务书为准。

---

## 一、现状（实测）

| 项 | 实测值 | 判定 |
|---|---|---|
| 模板引擎 | Jet v6.3.3，后台页面 Set + 组件 Set | 按职责保留两个 Set |
| 建站组件 | `pkg/builder/components/` 下 33 个 `.jet`，用 `.V` props + `Children` 递归 | 真组件 |
| 后台页面 | `internal/templates/admin/` 153 个 `.html`，19903 行 | 只有布局+片段 |
| 公共 UI 模板 | `pkg/view/ui/templates/` 11 个 | 抽了一半 |
| 公共 UI 脚本 | `pkg/view/ui/assets/js/ui/` 41 个，420 KB | 基座完整 |
| 应用脚本 | `internal/templates/static/js/` 1.8 MB | 未归拢 |
| include 调用 | 257 个：172 带 `map(...)`、59 仅模板名、26 其它 | 写法不统一 |
| import 调用 | 50 个 | 与 include 混用 |
| 取词 | 3052 处 `.["t"]` | 最大噪音 |

### 组件加载层已经归一

`internal/templates/owned_templates.go` 的 `withOwnedTemplates()` 把 `core.RegisterTemplate` 登记的组件模板合并进后台渲染的同一个 Jet Set。同名冲突以组件目录为准。

**没归的是目录、写法和取词，不是加载机制。**

### 片段分两处

```
pkg/view/ui/templates/admin/partials/    10 个（badge / bulk_bar / csrf_field / date_filter /
                                              empty_state / nav-nodes / pagination / sidebar /
                                              toolbar_create / write_success）
internal/templates/admin/partials/        5 个（locale_rows / media_field / media_gallery /
                                              rich_editor / stale_pages_drawer）
```

### 属性用量

| htmx 属性 | 次数 | 自建属性 | 次数 |
|---|---|---|---|
| `hx-target` | 239 | `data-write-result` | 282 |
| `hx-swap` | 218 | `data-write` | 180 |
| `hx-post` | 222 | `data-drawer-open` | 130 |
| `hx-sync` | 173 | `data-drawer-title` | 130 |
| `hx-disable` | 105 | `data-write-reload` | 127 |
| `hx-confirm` | 49 | `data-write-status` | 100 |
| `hx-get` | 28 | `data-drawer-close` | 75 |

`hx-target` 与 `hx-swap` 几乎 1:1 配对出现 239 次 —— **每个请求都在手写"换成哪里"**，这正是不需要组件边界的后果。

### 片段复用频次（Top 5）

| 组件 | 复用次数 |
|---|---|
| `pagination` | 40 |
| `bulk_bar` | 33 |
| `badge` | 24 |
| `empty_state` | 21 |
| `date_filter` | 13 |

合计 131 次调用，覆盖全部 include 的 61%。

---

## 二、为什么不动传输层

| 候选 | 判定 | 理由 |
|---|---|---|
| **htmx 4.0.0** | 保持 | 已在用（2026-08-28 发布）。属性继承改为显式（`:inherited`）、事件改名 `htmx:phase:action`、内置 morph swap |
| **Datastar** v1.0.5 | 不加 | 定位是 "htmx + Alpine 合体"。项目未用 Alpine，后台是表单驱动 + 服务端渲染，无 signals 需求；招牌能力 SSE 推 patch 在静态发布场景用不上 |
| **Unpoly** 3.15.0 | 不加 | 203 KB / 63 KB gzip。12 项能力对照见第五节，6 项已具备；剩余 3 项可抄思路不抄库 |
| **Turbo** | 不加 | Drive 默认接管所有链接，与现有 `hx-*` 显式模型相反 |
| **fixi.js** | 不加 | htmx 4 的技术前身，功能是 htmx 的子集 |
| **Nue** | 不加 | 完整框架不是属性库，与 htmx 不同赛道 |

---

## 三、目标形态（历史草案）

> **本节是起草时的目标形态，不是现行实施契约。** 新建 `ui/` 目录并废除相对路径的做法已随任务书 T8 取消；现行属主与调用规则见任务书第 1、2 章及 `internal/templates/CLAUDE.md`。

```
pkg/view/ui/templates/
  ui/            原子组件（有 props 契约，可组合）
  admin/         后台专用组合件（shell / sidebar）
  partials/      纯静态片段（无 props，如 ui_scripts）

internal/templates/
  admin/**/*.html   只剩业务页面，只做编排
```

**三条规则（第 3 条已作废）：**

1. 通用件在 `pkg/view/ui`，应用侧不持有第二份（仍有效）
2. 能带 props 的放 `ui/`，不能的放 `partials/`（仍有效；但本轮不为此搬迁文件）
3. ~~相对路径 `../partials/` 全部废除，改用命名空间 `ui/xxx`~~（任务书 T8 已取消）

---

## 四、四步实施

### 第 1 步：取词去掉前缀

**改什么**：3052 处 `{{ .["t"]("k","中文") }}` → `{{ t("k","中文") }}`，同时删除页面头部的 `{{tr := .["t"]}}` 样板。

**前提已经具备，零架构改动**：`pkg/view/jet/render_scope.go:35 VarMap()` 已经把 `t` / `tf` / `tn` / `lang` 放进**执行期变量表**（每次 `Execute` 一份，按请求语言生成闭包）。模板里的裸标识符 `t(...)` 直接命中它，且在任意 include 深度都继承得到。

实测（内存 Set + VarMap，两种写法同一次执行）：

```
bare.jet  -> "bare=[译文(k.bare)] lang=[zh-CN]"
dot.jet   -> "dot=[译文(k.dot)]"
```

**明确不做：按语言预构建 Jet Set。** 三条实测理由：

- 解析成本 0.42ms/模板，153 页 × 8 语言 ≈ 0.5s 启动
- 每语言一份 AST 内存；模板改动要重建全部 Set
- Jet 的 globals 是 Set 级共享，按请求切语言只能整 Set 切换

而 VarMap 方案实测 200 次取词约 895ns/次执行，开销可忽略。

**验收**：`go build ./...` 通过；任意页面渲染 HTML 与改造前逐字节一致；`.["t"]` 计数归零。

**风险**：极低。纯机械替换，可用正则 + 全量回归。注意 `jet.Inject` 也在 data 里放了同名 `t` 键（`pkg/view/jet/request_text.go`），但两者是同一份取词函数，不产生分叉。

---

### 第 2 步：片段目录归一（不执行）

**起草时的做法**：5 个片段从 `internal/templates/admin/partials/` 移到 `pkg/view/ui/templates/ui/`，扩展名统一 `.jet`；调用点从 `{{include "../partials/x.html"}}` 改为 `{{include "ui/x" ...}}`。

**结论**：不做。复合 FS 按逻辑键叠加三层，`../partials/` 解析正确；物理目录分散不是已证实缺陷。详见任务书 T8。

---

### 第 3 步：组件契约化（已被任务书 T9 收敛）

**现行范围**：本轮只做 `pagination` + `badge`；模板按现有逻辑键调用，不引 T8 已取消的 `ui/` 目录迁移。`hx-target` 不再塞进组件内部换取计数下降（那只是把重复换了位置），只对确有共同目标的只读子树使用容器 `:inherited`；写 form 仍按现行门禁自持 target/swap。

以下为起草时的做法，仅作记录：给 `pagination` / `bulk_bar` / `badge` / `empty_state` / `date_filter` 定义 Go struct props。

```go
// pkg/view/ui/props.go
type PaginationProps struct {
    Page      *pagination.Page
    PageParam string
    Base      string
}
func PDA(p *pagination.Page) PaginationProps
```

模板调用：

```jet
{{ include "ui/pagination" ui.PDA(.Pagination) }}
```

**约束（已被推翻）**：起草时主张把组件的 `hx-target` / `hx-swap` 写进组件内部。该做法只是把重复从调用点搬进组件，且会与写属性门禁冲突；现行做法见本节开头。

**验收（已修正）**：Go struct 不会让 Jet 模板获得编译期字段检查，必须补真实 struct + 互斥分支的模板执行测试；“131 个调用点行为不变”改为“这两个片段的全部真实调用点行为等价”。

---

### 第 4 步：JS 层收尾

**改什么**：

1. 写基座认领：`data-write` 只承担「CSRF + 响应校验 + 错误区 + 生命周期 + 成功动作」，不替代 `hx-post`；需要这些能力的表单加 `data-write`，不需要的保持原生 `hx-post`
2. 抽屉 URL 化：`data-drawer-open` 打开时 `history.pushState`，`popstate` 时关闭
3. 加载态统一：`hx-progress` / `hx-progress-slide` / `busy.js` / `aria-busy` 四套并成一套

**不做什么**：不动 `WBUI.register(init, dispose)` 与 MutationObserver 重扫机制 —— 已优于 Unpoly 的 compiler 实现（批量合并、错误隔离、`wbui:error` 广播）。

**验收**：抽屉 URL 可分享、可后退关闭、可前进重开、失效链接有提示；长会话中存活对象不持续增长；需要的表单已认领 `data-write`（不是让 `hx-post` 归零）。详见任务书 T10。

**风险**：中。

---

## 五、借鉴 Unpoly 的三条

按官方 `llms.txt` 全 API 面逐条对照，**12 项能力中 6 项已具备**：

| Unpoly 能力 | 现状 | 处置 |
|---|---|---|
| `up.compiler` + destructor | `WBUI.register(init,dispose)` + MutationObserver | 已有，不必借 |
| `up.fragment.destroy` | `WBUI.dispose(scope)` | 已有 |
| `up.viewport`（滚动/焦点） | `drawer.js` 的 focusableElements + returnFocus | 已有 |
| `up.radio`（live fragments） | `hx-trigger="every"` | 已有 |
| `up.data`（结构化数据给 JS） | `data-*` 属性 | 已有 |
| 渐进增强 | 服务端渲染，无 JS 可用 | 已有 |
| **统一渲染管线** | htmx 散装 + `data-write` 并存 | **借**（见第 3 步约束） |
| **`up.protocol`（HTTP 头驱动） | 全靠模板手写 `hx-target` | **借**（可选） |
| **`up.layer`（层带 URL） | drawer/modal 无 URL | **借一半**（见第 4 步） |
| `up.status`（加载态/当前链接） | `busy.js` 覆盖一部分 | 小收益 |
| `up.motion`（转场） | 无 | 用原生 View Transitions |
| `up.network`（缓存/预加载） | 无 | 低优先 |

### ① 统一渲染管线

Unpoly 的立论：每一次交互（链接、表单、弹层、轮询）都汇聚到同一个 render pass，共享同一组选项。当前项目是 htmx 属性与自建 `data-write` 两套并行。

**起草时的落点（已被推翻）**：把 target 与 swap 塞进组件内部。现行做法是对确有共同目标的只读子树用容器 `hx-target:inherited`，写 form 仍按门禁自持；见任务书 T9。

### ② `up.protocol`（草案，本轮不做）

起草时设想由服务端响应头告知前端渲染选项：

```
X-WB-Target: #list-body
X-WB-Swap: innerHTML
```

该设想与 `AGENTS.md`「Jet 定义界面、Go 不返回 DOM 选择器或导航配置」直接冲突，且 response-targets 能力已由 htmx 4 的 `hx-status` 覆盖。**本轮不做**；如将来重提，须先解决目标归模板还是归响应头这一职责冲突。

### ③ 层 URL 化（草案不完整，以任务书 T10 为准）

起草时只考虑了“打开时 push、后退关闭”。该方案不能恢复首次访问、前进重开、远程抽屉参数和失效链接，**不要照抄**。现行五场景见任务书 T10。

起草时的约 40 行示例：

```js
history.pushState({ wbDrawer: tplId }, '', '#' + tplId.slice(1));
window.addEventListener('popstate', (e) => {
  if (!e.state?.wbDrawer) closeDrawer();
});
```

获批：抽屉可分享、可后退关闭。**不引入 Unpoly 库**。

---

## 六、明确不做

- 不引入 Unpoly / Turbo / Datastar / fixi / Nue
- 不引入 Alpine.js（当前为零框架：原生 template/dataset）
- 不改成 SPA，不引入前端构建链
- 不把 `internal/templates` 的 153 个业务页面搬进 `pkg`（业务页面归应用）
- 不以"迁移期"为由保留新旧两套调用写法

---

## 七、执行顺序与验收（已被任务书第 2、6 章取代）

本节是起草时的排序，**不再作为实施指令**。现行批次、范围与验收以 [frontend-taskbook.md](frontend-taskbook.md) 第 2 章与第 5 章为准：

| 起草时 | 现行 |
|---|---|
| 1 取词（3052 处） | 任务书 T7，本轮**推迟** |
| 2 目录归一 | 任务书 T8，**不执行**（复合 FS 按逻辑键合并，相对路径正确） |
| 3 契约（Top 5 + 131 调用点） | 任务书 T9，本轮只做 `pagination` + `badge`；target 继承仅限只读子树 |
| 4 JS（222 处 hx-post 归零） | 任务书 T10：按需认领 `data-write`，`hx-post` 不归零 |

“第 3 步是统一渲染管线前置条件”这一判断仍成立：组件边界先稳定，再改 JS 交互；范围已按上表收敛。

---

## 八、可视化编辑器编译容错（当前缺口）

**现状**：容错机制已设计，但只覆盖校验期，不覆盖渲染期。任何节点渲染失败会让整页编译失败，进而让整条构建链失败。

### 三道闸门的实际状态

| 位置 | 语义 | 状态 |
|---|---|---|
| `pkg/builder/core/component.go` `validateNode` | 只有 `ErrIncompleteNode` 被记为 incomplete，其余 error 整页失败 | 正确 |
| `pkg/builder/jetview.go:85` | `AllowIncomplete` 时把失败节点换成 `incomplete.jet` 占位 | 正确 |
| `pkg/builder/jetview.go:760` `renderView` | `tpl.Execute` 错误直接上返，**无任何降级** | **缺口** |

`renderView` 是主渲染路径（`pkg/builder/builder.go:484`），错误直接 `return nil, verr`。`NodeViewOf` 的降级 defer 绕不过渲染阶段。

### 组件契约执行情况（实测，推翻早期的 grep 统计）

早期按方法名 grep 得出的"33 个组件、17 个无 Validate、1 个用 ErrIncompleteNode"是误判。`pkg/builder/core/atom.go:44 func (a Atom[P]) Validate` 是泛型包装器，所有经它注册的组件都自动获得 ID 校验、`ValidateSpec`（按 `ct:"select,..."` 校验枚举）、Advanced 校验与 `ValidateExtra`。**方法名统计不构成判据。**

实测方法：对 `core.Types()` 全部 46 个类型构造 `props={}` 的节点，逐个走 `ValidatePageTolerant`。

| 结果 | 数量 | 说明 |
|---|---|---|
| 空 props 直接通过 | 25 | 纯装饰类，或必填项都有默认值 |
| 返回普通 error（整页失败） | 18 | 见下 |
| 返回 `ErrIncompleteNode`（正确容错） | 3 | `image slider text` |

18 个报错的类型：
`accordion badge button container countdown faq form gallery globalref heading layoutSlot marquee product productCard productList quote tabs video`

### 根因：服务端缺 defaulting，不是组件不会容错

`PaletteMeta.DefaultProps`（例如 `container` 的 `tag=section` + `layout.flex{gap:16px}` + `box.padding{desktop:32px}`）只被两处读取：注册期元数据校验，和 `core.PaletteOf` 导出给编辑器的组件声明。

服务端解码路径 `pkg/builder/core/props_legacy.go:94 DecodeProps` 做三件事：`json.Unmarshal` → `LegacyNormalizer` → `normalizeMediaProps`。**没有默认值注入。**

编辑器侧有默认值，且有补齐逻辑：
- `pkg/builder/editor/assets/js/editor/catalog.js:57` —— 插入时 `props: deepClone(meta.defaultProps)`
- `:168` —— `props = mergeMissing(props, defaultPropsOf(item.type))`

但 `mergeMissing` 只在 `buildInsertNode`（插入那一刻）执行一次。此后用户清空字段、API 直接提交、导入旧文档、复制粘贴子树，都不会再补。

于是同一语义在两侧有两份真相：**前端认为"没填 = 用默认值"，后端认为"没填 = 零值"**，零值过不了校验就整页失败。

实测对照：把 `DefaultProps` 序列化后当作 props 再校验一次。

| 组件 | 空 props | 套 DefaultProps 后 |
|---|---|---|
| `badge button container countdown faq form gallery heading product productCard productList quote video`（13 个） | 普通 error | **通过** |
| `image text` | `ErrIncompleteNode` | **通过** |
| `accordion marquee tabs` | 普通 error | 普通 error（缺的是子节点，不是默认值） |
| `slider` | `ErrIncompleteNode` | 仍 `ErrIncompleteNode`（缺媒体引用） |
| `globalref layoutSlot` | 普通 error | 普通 error（无 DefaultProps，缺的是引用目标） |

**13 个组件的"少填就崩"只要服务端补上 defaulting 就能消除，组件代码零改动。**

### 四条约束

1. **校验期与渲染期语义必须一致**：`AllowIncomplete` 必须同时作用于两阶段
2. **默认值只能有一个真相源**：`PaletteMeta.DefaultProps` 是唯一来源，服务端解码时必须注入，不得在组件 `Validate` 里另写一份零值兜底
3. **"用户还没填"一律返回 `core.ErrIncompleteNode`**：组件 `ValidateExtra` 不得用普通 `fmt.Errorf` 表示缺内容。参照 `pkg/builder/core/rich_media.go:54` 的写法
4. **编辑期任何节点失败都降级**：降级为 `incomplete.jet` 占位，不得中断整页；发布期保持严格并报出节点 ID

### 修复顺序（历史推导，实施以任务书 T1–T3 为准）

> **以下 ①②③ 是起草时的方案，已被任务书取代，且其中若干细节会直接产生错误结果**（就地改 props 污染存储、catch 里输出 `e.Error()` 泄漏内部原文、只有父模板包 try 漏掉顶层节点、只改 5 个组件漏掉 heading）。阅读时只取“为什么要修”，不要照抄写法。

**① 服务端 defaulting（历史：就地深合并会污染保存链）**

起草时主张在 `Atom[P].Validate` 解码之前，把 `a.Spec.DefaultProps` 与 `node.Props` 做**深合并**：

- 顶层缺键才补，嵌套对象递归补
- 显式 `null` 视为"用户主动清除"，不补
- 合并后仍缺失的，才由 ③ 判定为 incomplete

注意 `container` 的默认值是嵌套结构（`layout.flex` / `box.padding`），浅合并会把用户只写了一部分的 `layout` 整个覆盖掉，必须递归。

**② 两层隔离（历史：已改为统一 `_nodewrap` 包装）**

Jet 自带 `try/catch`（`eval.go:571-602 executeTry`），是模板生态里唯一现成的错误边界。它把块内输出重定向到 `bytes.Buffer`，失败时丢弃缓冲并执行 `catch`。实测：

```
HEAD{{try}}PART{{include 失败组件}}TAIL{{catch}}[F]{{end}}END  ->  HEAD[F]END
```

半截输出被丢弃、`err = nil`，连 Go 侧 panic（如 nil map 赋值）也能捕获。起草时主张只给父模板里的 child include 包 try：

```jet
{* 历史草案，勿照抄：嵌套 include、顶层节点、扩展集合都不覆盖；且 e.Error() 会把内部原文写进 HTML *}
{{try}}
  {{ include child.Template child }}
{{catch e}}
  <div class="wb-node-incomplete" data-error="{{ e.Error() }}">该内容未完成</div>
{{end}}
```

现行做法是所有组件渲染（根节点、子树、扩展、引用块、菜单面板）统一经根级 `_nodewrap.jet`，占位不含内部原文，详见任务书 T3。骨架与普通根节点的区分也按任务书执行，而不是简单“root 不包”。

起草时还提出“发布直写不缓冲”。现行方案**预览与发布共用 try/catch 缓冲**，以换取嵌套节点身份正确；不再维护两条行为不同的渲染链。下面的历史示例仅说明 `renderView` 原签名：

```go
func renderView(set *jet.Set, root *core.NodeView, ctx *core.RenderContext, w io.Writer) error {
	tpl, err := set.GetTemplate(root.Template)
	if err != nil {
		return fmt.Errorf("获取组件模板 %q 失败: %w", root.Template, err)
	}
	if ctx == nil || !ctx.AllowIncomplete {
		return tpl.Execute(w, nil, root)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, root); err != nil {
		_, werr := w.Write(incompletePlaceholder(root, err))
		return werr
	}
	_, err = w.Write(buf.Bytes())
	return err
}
```

**③ 组件错误语义（历史：只列 5 个，且 layoutSlot 未拆分支）**

defaulting 救不了的两类，语义本来就是"用户还没填"：

- 子节点为空：`accordion` / `marquee` / `tabs`
- 引用目标未选：`globalref`（blockId）/ `layoutSlot`（槽位）

```go
return fmt.Errorf("%w: 页签至少需要一个面板", core.ErrIncompleteNode)
```

### 验收

| 场景 | 期望 |
|---|---|
| 编辑器删掉 heading 的文字 | 预览完整渲染，该节点显示占位框，其他节点正常 |
| 发布同样的页面 | 拦截，报出具体节点 ID |
| 通过 API 提交空 props 的 container | 预览正常（defaulting 生效），不再整页失败 |
| 新增组件时漏写 DefaultProps 里的必填默认值 | 组件单测断言"空 props 可预览" |

---

## 九、浏览器原生能力替代清单

本机 Chrome 155.0.8059.39 实测 33 项能力全部可用。**全部零依赖，不需引入任何库。**

### 立即可用（改一处省一片）

| 能力 | 目的 | 替代 |
|---|---|---|
| `<dialog>` | 模态与抽屉 | `modal.js`(161行) / `confirm.js`(191行) 的焦点与 Esc 逻辑 |
| `popover` + `anchor-name` / `position-anchor` | 浮层与定位 | `hovercard.js`(150行) 的定位计算 |
| `command` / `commandfor` | 零 JS 按钮动作 | 手写事件监听 |
| `dialog` 的 `closedby` | 点外部关闭 | backdrop 点击监听 |
| `moveBefore()` | 拖拽重排保留元素状态 | `insertBefore` 会重置 iframe / 视频 / 输入焦点 |
| `@scope` | 组件样式隔离 | 全局 `@layer` + 命名避让 |
| `container-type` / `@container` | 按自身宽度自适应 | 视口断点 |
| `field-sizing: content` | 输入框随内容伸缩 | JS 算宽度 |
| `interpolate-size: allow-keywords` | `height: 0 → auto` 可过渡 | 固定高度或 JS |
| `@starting-style` | 元素首次出现即有入场动画 | JS 加 class 再移除 |
| `<details name>` | 原生手风琴（同组互斥） | `accordion` 组件的 JS |
| `content-visibility: auto` | 长列表跳过屏外渲染 | 全量渲染 |
| `text-wrap: balance` | 标题自动平衡换行 | 手动调字号 |
| `sibling-index()` | 列表序号用 CSS 生成 | 模板传 index |

### 需要改架构才用得上

| 能力 | 收益 | 落点 |
|---|---|---|
| **Streaming HTML** | TTFB 从数百毫秒降到几十毫秒，首屏可交互提前 | 编译输出改为边渲染边 `http.Flusher.Flush()` |
| **Declarative Shadow DOM** | 服务端输出即得组件隔离，不开 JS 也有组件 | 前台页面的组件输出形态 |
| **Speculation Rules** | 站内跳转即时 | 前台页面 `<script type="speculationrules">` 预渲染 |
| **OPFS** | 编辑器自动保存脱离后端，断网不丢 | `navigator.storage.getDirectory()` + `createSyncAccessHandle` |
| **跨文档 View Transitions** | 页面切换动画 | 前台页面跳转（Chrome 126+ / Safari 18.2+，Firefox 无） |

### 待评估

- **Trusted Types + CSP nonce**：模板输出 HTML 当前完全信任，缺注入防护层
- **`ElementInternals`**：自定义控件直接进 `FormData`，不用藏 hidden input
- **`color-mix()` + OKLCH**：主题派生色不必预先计算
- **Navigation API**：替代 `history.pushState` 的拦截与返回控制
- **`:target-current`**：导航高亮不用 JS

### 判断原则

```
浏览器能做到的      → 用原生，不写 JS，不引库
浏览器做不到的      → 用 htmx（"取 HTML 换到某处"至今无标准）
htmx 也做不到的     → 自己写，并说明为什么
```

按此原则，`pkg/view/ui/assets/js/ui/` 预估可减少 400–600 行（modal / confirm / hovercard / drawer 的焦点、Esc、backdrop、定位逻辑）。

### 浏览器支持数据（caniuse 实测，截至 2026-11）

| 特性 | Chrome | Safari | Firefox |
|---|---|---|---|
| `<dialog>` | 37 | 15.4 | 98 |
| `<details>` | 12 | 6 | 49 |
| container queries | 106 | 16.0 | 110 |
| `:has()` | 105 | 15.4 | 121 |
| CSS nesting | 120 | 17.2 | 117 |
| `@scope` | 118 | 17.4 | 146 |
| `content-visibility` | 85 | 18.0 | 125 |
| `text-wrap: balance` | 130 | 17.5 | 121 |
| View Transitions（同文档） | 111 | 18.0 | 144 |
| 跨文档 View Transitions | 126 | 18.2 | 无 |
| `anchor-name` / `position-anchor` | 125 | 26 | 无 |
| OPFS | 105 | 无 | 无 |
| Trusted Types | 83 | 26 | 148 |
| `popover` | 114 | 17 | 125 |
| `@starting-style` | 117 | 17.5 | 129 |
| `moveBefore()` | 133 | 18 | 无 |
| `field-sizing` | 123 | 无 | 无 |
| `sibling-index()` | 138 | 无 | 无 |
| Speculation Rules | 109 | 无 | 无 |
| `ElementInternals` | 77 | 16.4 | 93 |

### 三档兼容基线

| 场景 | 基线 | 理由 |
|---|---|---|
| **后台管理** | Chrome/Edge 110 / Safari 16.4 / Firefox 110（2023 年初） | 内部用户可引导升级；该线下 container queries、`<dialog>` 均可用 |
| **可视化编辑器** | Chrome/Edge 120+（可强制） | 内部工具，入口做版本检测并提示升级；可用 `moveBefore`、`popover` |
| **前台页面（公开可访问）** | Chrome 90 / Safari 15 / Firefox 90（2021 年） | 任何人可访问、浏览器完全不可控；发布产物即前台页面，没有独立的"静态站"概念 |

### 三层分类（按能不能承载核心功能）

**第 1 层 — 基线内全绿，可直接依赖**

`<dialog>`、`<details>`、container queries、CSS 变量、grid/flex。

后台可以放心用它们替换 JS 实现。前台页面同样可用：`<details>` 在 Safari 6 / Firefox 49 已支持，`<dialog>` 在 Firefox 90–97 要退回 `div + aria-modal`。

**第 2 层 — 必须 `@supports` 包住，只做体验增强**

`@scope`（退回 `@layer` + 命名避让）、`popover`（退回 `<dialog>`）、View Transitions（无动画即普通切换）、`anchor-name`（退回 JS 定位或 `position: absolute`）、`content-visibility`（不影响正确性）、`text-wrap: balance`（退回普通换行）、`:has()`（Firefox 110–120 不可用，写成有则更好，不承载布局）。

**第 3 层 — 只在新浏览器生效，不得承载任何功能**

`moveBefore`（拖拽退回 `insertBefore` + 状态保存）、`field-sizing`（退回固定宽度）、`sibling-index()`、`interpolate-size`、OPFS（编辑器草稿退回 localStorage / 后端接口）、跨文档 View Transitions、Speculation Rules、Trusted Types。

### 检测写法

CSS 一律 `@supports` 包裹，不裸写：

```css
@supports (selector(:has(*))) {
  .card:has(> img) { padding-top: 0; }
}
@supports (position-anchor: --trigger) {
  .panel { position-anchor: --trigger; top: anchor(bottom); }
}
@supports (view-transition-name: none) {
  ::view-transition-old(root) { animation: fade-out .2s; }
}
```

JS 一律特性探测，不判 UA：

```js
if (typeof Element.prototype.moveBefore === 'function') {
  parent.moveBefore(el, ref);
} else {
  // 保存并恢复焦点/滚动位置，再 insertBefore
  parent.insertBefore(el, ref);
}
if ('showPopover' in HTMLElement.prototype) { el.showPopover(); }
else { fallbackDialog(el); }
```

### 四条约束

1. **第 1 层以外不得承载核心功能**：拿掉效果后功能必须完整、布局不得错乱（宁可不加效果，不留空白）
2. **每个增强特性必须有 `@supports` 或特性探测包裹**，禁止裸写依赖新特性的 CSS / JS
3. **不判 UA**：一律能力检测。UA 字符串已不可靠
4. **不为兼容引 polyfill 打包链**：`<dialog>` 在 Firefox < 98 直接退回 `div + aria-modal`，不引 dialog-polyfill

### 与构建管线的落点

`pkg/builder/style` 在生成容器 CSS 时，特效相关声明必须自动包进 `@supports`。组件 props 里新增的任何特效开关，编译产物必须带能力守卫 —— 守卫由编译期统一注入，不由模板作者手写。

---

## 十、明确不做的第二组

- 不用 HTML-in-Canvas 作为产品基础：单引擎（Chrome 157+ 默认开）、WICG 社区组提案非标准、API 已改名过（`drawElement`/`drawElementImage`），只能当渐进增强
- 不用 CSS `filter` 模拟组件效果替代真组件边界
- 不为"原生能力"引入 polyfill 打包链

---

## 十一、执行顺序（含容错修复，已被任务书取代）

起草时的“第 0 步”方案（`DecodeProps` 深合并 + 5 组件 + `renderView` buffer）已被任务书 T1–T3 改写。现行顺序：

| 批 | 任务 | 要点 |
|---|---|---|
| 1 | T1 + T2 + T3 | 副本制默认值（含引用块等晚展开入口）+ 6 组件语义拆分 + 统一 `_nodewrap` 隔离 |
| 2 | T11 | 复用既有 `FailScene`/`FailStatus`，按真实路由身份验收 |
| 3 | T5 + T6 | 分支覆盖的字段契约；图标按需加载 |
| 4–8 | T7（推迟）/ T8（不执行）/ T9 / T10 / T4 | 见任务书第 2 章 |

容错修复仍与其余任务正交且优先级最高，这一点不变。

---

## 十二、业界对标（调研结论）

### 12.1 239 处 `hx-target` 重复的真实原因

**不是设计缺陷，是 htmx 4 迁移未完成。**

htmx 4 官方 guidance 原文：「In htmx 4, inheritance is explicit by default」，`implicitInheritance` 默认 `false` —— 父容器上的 `hx-target` 不再下传给子元素。2.x 时代靠继承省掉的声明，在 4.x 必须显式写回，于是同一目标被抄了 239 遍。

正确写法是继承修饰符：

```html
<div hx-target:inherited="#output">
  <button hx-get="/a">A</button>
  <button hx-get="/b">B</button>
</div>
```

**这改变了第 3 步的做法**：不必把 `hx-target` 塞进每个组件内部，而是由**容器声明一次、子树继承**。组件契约仍需要（props 类型化），但 target 收口更便宜。

### 12.2 错误处理应该走状态码，不靠前端 JS 拼

htmx 4 内置 `hx-status`，官方示例：

```html
<form hx-post="/save"
      hx-status:422="target:find [data-error] select:#form-errors"
      hx-status:5xx="swap:none">
```

关键事实：**4xx/5xx 在 htmx 4 里默认也 swap**，只有 204/304 不 swap（`htmx.config.noSwap` 可配）。所以错误片段天然可以落进模板声明的错误区，不需要 `write-base.js` 去拦截响应体。

这与现行 `write-base.js` 的 `errorOf()` 白名单校验**不冲突**：状态码决定换哪里，片段内容仍由服务端模板保证是静态错误展示。

**第 4 步据此调整**：`data-write` 保留「成功后的前端动作 + CSRF + 响应校验」，错误分区交给 `hx-status`。

### 12.3 三家框架怎么处理同类问题

| 框架 | 组件边界 | 错误隔离 | 可借鉴 |
|---|---|---|---|
| **Phoenix LiveView** | `attr/3` + `slot` + `render_slot/1` | 无 error boundary；靠 `assign_async/3` 的 `AsyncResult` 三态（ok / loading / failed）让单块占位 | `AsyncResult` 三态 → 对应 `ErrIncompleteNode` 的雏形 |
| **Turbo** | `<turbo-frame id>` 的 id 契约，服务端可返回整页、框架抽同名片段 | frame 局部替换 + `busy` / `disabled` | 一模板两用（整页与片段同一份模板） |
| **Livewire** | 无 target 概念，服务端回组件 HTML，前端 morph | `@island(lazy:)` + `@placeholder` 让慢块独立渲染 | morph + 稳定 id，保焦点与输入值 |
| **django-components** | `class Kwargs` 类型化入参 + `{% component %}` / `{% slot %}` | 无 | 类型化入参 → 对应本方案第 3 步 |
| **Phoenix** | `attr :name, :string, required: true` | **编译期**报 missing required attribute，可 `--warnings-as-errors` | 契约前置，比运行时兜底更早 |

**共同结论**：三家都没有「整页 500」。LiveView 用三态让单块占位，Livewire 用 island 隔离，Turbo 用 frame 替换。唯一的整页失败是 LiveView 的 render 异常（进程崩溃）。

对本项目的含义：`renderView` 无降级（见 `frontend-audit.md` 2.1）是与业界主流相反的，属于要补的短板。

### 12.4 响应头 retarget 的定位

htmx 4 已把 response-targets 扩展收进核心（`hx-status`），并用 `<hx-partial>` 替代散落的 `hx-swap-oob`。Turbo 根本没有 retarget 能力，只有 id 契约；LiveView / Livewire 连 target 都没有。

**结论**：target 是结构事实，归模板；`HX-Retarget` 只在「模板结构变了、客户端声明失效」时用，且必须幂等。本方案不把响应头作为常规通道。

### 12.5 可直接落地的七条

| 序 | 动作 | 对应本方案 |
|---|---|---|
| 1 | 容器写 `hx-target:inherited="#x"`，子元素删本地 target | 替代第 3 步的部分工作量 |
| 2 | 错误走真实 4xx/422/5xx + `hx-status` 分区 | 可选，需单独验证，不在本轮 T10 范围 |
| 3 | `hx-indicator` + `hx-disable` 接管 loading / disabled | 第 4 步加载态统一 |
| 4 | 组件契约前置到保存时校验 | 第 3 步 |
| 5 | 分区块渲染隔离（buffer + recover + 占位） | `frontend-audit.md` 2.1 |
| 6 | 列表/表单用 `hx-swap="innerMorph"` + 稳定 id | 新增，保焦点与输入值 |
| 7 | `hx-sync="closest form:abort"` + `<hx-partial>` 替代散落 OOB | 第 4 步 |

### 12.6 已验证的既有做法（无需改）

| 用法 | 位置 | 判定 |
|---|---|---|
| `hx-disable="findAll button:not(:disabled)"` | 109 处 | **已是 htmx 4 语义**（禁用被选中元素）。2.x 的布尔 `hx-disable` 在 4.x 改名为 `hx-ignore`，项目未误用 |
| `hx-sync="this:drop"` | 182 处 | 与官方竞态策略一致 |
| `admin.js:327-333` | 区分 `htmx:response:error` / `htmx:error` | 与 4.x 事件模型一致（2.x 的 sendError / timeout 已并入 `htmx:error`） |

---

## 十三、模板层：Go 生态的四条路与本仓选择

### 13.1 四条路与判断

| 路线 | 代表 | 类型检查 | 判断 |
|---|---|---|---|
| 模板语言内建 include/block | Jet（现状）、html/template | 运行期 | **保持** |
| 生成式类型安全组件 | templ | 编译期 | 不迁移：19903 行重写 + 第二套语法 + 生成步骤 |
| 纯 Go 函数式 DOM | gomponents | 编译期 | 不做：视图进 `.go`，违反"Jet 定义界面、Go 不写界面"的分层判据 |

- templ 的组件是 `func Header(props HeaderProps) templ.Component`，`templ.Component` 即 `Render(ctx, w) error`；编译期抓参数个数/类型/字段不存在，**抓不到 `context.Context` 里的值**（官方原文：context "not strongly typed, and errors only show at runtime"，建议少用）。所以"用 ctx 传业务数据"只是把 map 传参换个马甲。
- gomponents 的 `Node` 是 `Render(w io.Writer) error`，卖点是 compiler type safety、gopls/dlv、gofmt；代价是 HTML 结构与文案落进 `.go`，前端协作与 diff review 变差，且没有模板继承。
- **"Graft" 在 Go 生态查不到**：GitHub 搜索命中的是 DI 库 `grindlemire/graft`、Terraform 补丁工具、Raft 实现、`graft-org/graft`（让 AI agent 调用遗留系统），awesome-go 的 Template Engines 清单里没有此项。此前把它当作可比对象的提法应删除。
- html/template 的 `{{template}}` 只有**一个**参数，多参数必须 dict/struct 打包；引用不存在的模板 **parse 期不报错**，执行期才报 `no such template`。所以「172 处 `map(...)` 传参」是模板语言的通病，不是 Jet 的缺陷。
- Jet 的 include ≈ template、extends+block/yield ≈ 布局插槽、import ≈ 只并入 block 不执行；`block` 定义处立即执行，include 进来的 block 不外泄。

### 13.2 三种失败模式必须分开治

实测（jet v6.3.3）：

| 写法 | 缺数据时 | 后果 |
|---|---|---|
| `.["t"]` 键缺失 | 输出空串 | **不报错**，静默变空 |
| `.Missing.Deep` 点号缺键 | `there is no field or method 'Missing' in map[string]interface {}` | 整页失败 |
| struct 缺字段 | `can't use Title as field name in struct type` | 整页失败 |
| 值本身是 nil | 打印成 `<nil>` | **页面上真的出现 `<nil>`** |

三条推论：

1. 3052 处 `.["t"]` 是**静默安全**的 —— 去前缀是整洁性问题，不是稳定性问题。
2. 「组件缺字段导致整页失败」来自点号路径与 struct 路径，与取词无关。
3. nil 值上屏是独立缺陷：取词缺回退时会露出 `<nil>`。取词函数必须在 Go 侧回落（key → 兜底中文），不能依赖模板。

### 13.3 include 契约分裂

257 处 include 里 172 带 `map(...)`、59 处仅模板名（依赖上游作用域变量）。无参形态是最难排查的隐式契约：它依赖调用点恰好存在某个变量名，编译期与运行期都不检查。

**约束：一个组件只有一种调用形态。** 有 props 就传显式结构体，无 props 也传显式空结构体。59 处无参 include 按模块逐步收敛，不新增。

### 13.4 用测试补位编译期保证

templ/gomponents 由编译器抓的东西，Jet 只能在测试里抓。每个组件建立三态断言：

- 最小 props → 渲染成功且含关键片段
- 空 props → 预览模式渲染成功（defaulting 生效）
- 缺字段 → 返回 `ErrIncompleteNode` 而非普通 error

`pkg/builder/components_manifest_test.go` 现在只校验注册数 = 目录数与模板已注册，不校验模板引用的 `.V.Xxx` 字段是否存在于 View。补一条字段契约扫描，"模板写错字段名"就能前移到测试。

### 13.5 可选：组件级结果缓存

Hugo 的 `partialCached` 按 "LAYOUT + CONTEXT + VARIANT" 缓存、每语言独立。搬到 Go 侧：key = 模板名 + props 哈希 + 语言，只缓存**渲染成功**的片段，失败永不进缓存。适用纯展示且 props 可指纹的组件（card / badge / pagination）；带 `data-write`、动态区或用户态的组件不缓存。优先级最低。

### 13.6 Set 使用约束

- Set 单例 + 缓存常开；生产不开 `DevelopmentMode`
- 请求期数据走 `Execute(buf, vars, data)`，**不每请求 `AddGlobal`**（写锁 + 全局可见，语言/用户上下文会串）
- 需要热更新时替换 `WithCache` 实现，不重建 Set
- 组件 Set（`NewEmbeddedComponentSet`，`sync.Once` 单例）与后台页面 Set 是两个独立 Set，失败域不共享 —— 保持这一点
