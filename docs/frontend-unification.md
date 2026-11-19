# 前端归一设计

本文记录前端归一的设计决策、当前实现和可选能力，**不替代任务书**。模板统计是指定提交的静态计数，浏览器版本来自兼容性数据库，定向探针只证明所测场景。

用 Context7 定位上游资料：`/bigskysoftware/htmx/v4.0.0`、`/cloudykit/jet`、`/mdn/browser-compat-data`。结论再对照带版本的原文与数据、仓内实际加载的 htmx、锁定版本的 Jet 源码和定向测试。库提供某项能力，不等于本仓已经接入。

配套文档：

- [frontend-taskbook.md](frontend-taskbook.md)：本轮范围、批次、验收与边界，实施以它为准
- [frontend-taskbook-progress.md](frontend-taskbook-progress.md)：批次提交与验收记录
- [frontend-audit.md](frontend-audit.md)：安全、稳定性与性能缺陷证据
- [../AGENTS.md](../AGENTS.md)：架构判据与工程流程的唯一来源

---

## 结论

**不换框架**，把后台界面从“片段拼接”升级为“带契约的组件”，同时消掉取词噪音与重复的目标声明。

已定约束：

1. 传输层保持 **htmx 4.0.0**，不引入 Unpoly / Turbo / Datastar
2. 渲染层保持 **Jet v6.3.3**；后台页面 Set 与组件 Set 是两个独立实例，按职责与失败域保留
3. 组件模型向 `pkg/builder/components/` 看齐（props + children 递归）；Jet 定义结构、样式、文案、界面 URL 与交换目标，Go 不拼 HTML、成品属性串、DOM 选择器或导航配置
4. 浏览器原生能力按**渐进增强**使用：特效与动画不得承载核心功能；能力不可用时键盘与表单功能仍完整
5. 访客完整页面走**静态发布**，发布产物即前台页面，不另设前端构建链；后台页面与构建预览按各自协议处理

---

## 零、以任务书为准（历史结论与当前状态）

本文保留推导过程；实施范围、批次与验收一律以 [frontend-taskbook.md](frontend-taskbook.md) 为准。下列旧结论已被推翻或改写：

| 本文旧结论 | 现状 | 依据 |
|---|---|---|
| 「片段目录归一」：合并物理目录、废除 `../partials/` | **不执行**（T8） | [复合模板 FS](../internal/templates/ui_mount.go) 按逻辑键叠加公共 UI、编辑器与应用三层；从模块模板相对引用 `../partials/badge.html` 可以命中公共片段，无需搬目录 |
| 把 `hx-target` / `hx-swap` 写进组件内部 | **T9 仅考虑确有共同目标的只读子树** | htmx 4 默认不隐式继承，共用目标可由容器显式声明；写表单仍按现行判据自持非空 target/swap |
| 「`hx-post` 应收敛到 `data-write`」 | **不收敛** | `data-write` 的职责是 CSRF、响应校验、失败区、请求生命周期与成功动作，不是 `hx-post` 的替代品；需要的是该认领的表单认领 |
| 「改 `renderView` 加缓冲做节点隔离」 | **已改为统一包装模板** | 所有组件渲染（根节点、递归子树、扩展集合、引用块、菜单面板）统一经根级 `_nodewrap.jet`；模板职责不变，Go 只装配与传回调 |
| 「`incomplete` 只阻断发布的一部分」/「校验期就地补 `node.Props`」 | **副本制 + 发布全阻断** | 保存链复用同一个 `*Page`；就地补默认值等于改存储。未完成与非法一样阻断发布，区别只在编辑器文案 |
| 「Jet 单一 Set」 | **两个独立 Set** | 后台页面 Set（`pkg/view/jet/jet_render.go`）与组件 Set（`internal/templates/components_embed.go`，`sync.Once` 单例）职责与失败域不同。两者经 `owned_templates.go` 共享组件模板，**共享注册源不等于同一个 Set**；扩展名不同也不构成“技术上不能共用”的证明，是否合并属独立架构判断，不在本轮 |
| 同名冲突处理 | 两个位置语义不同 | `ui_mount.go` 的复合 FS 遇到公共 UI / 编辑器 / 应用的**同一逻辑键**报错；`owned_templates.go` 把登记组件合并进后台 Set 时，集中同名覆盖只告警。不能把两者混为一种冲突策略 |

任务状态（与进度文件一致）：

| 任务 | 状态 | 证据 |
|---|---|---|
| T1 + T2 + T3 | 已提交并验收 | 批 1，commit `cea3da75` |
| T11 | 已提交并验收（含偏移修复） | `acf18ddd`，修复 `e558215b` |
| T5 + T6 | 已提交并验收 | `b3ad0896` + `5b683308`；T5 全分支补于 `bcf8f941`（138 子测试，不可达分支记录证据）；T6 已补真实浏览器 Network 验收（6 例，真实 766KB icons.js） |
| T7 取词去前缀 | 已提交并验收 | `47d96957`：只保留 `t`，`tf`/`tn` 与旧 data 形态清零；T8 仍不执行 |
| T8 片段目录归一 | 不执行 | 复合 FS 按逻辑键合并，相对路径正确 |
| T9 pagination、badge | 已提交并验收 | `090dc5f0`：55 处 badge + 33 处 pagination 显式 props；目标继承结论 0；目录第二实现已由 `905b16ea` 并入统一分页（`LimitParam=size`）；状态徽标由 `40013509` 进一步收敛，收口预算 150 → 81 |
| T10 写基座、抽屉、加载态 | 已提交并验收 | `9b93efb0` + `715226f2`：抽屉 URL/历史、加载态收尾、输入表单失败区与 action-only 认领完成；`59d03137` 补 50 轮长会话留存采样；`c4760345` 修关闭/立即重开竞态；`e3e70b89` 统一 admin/workbench 进度与生命周期 |
| T4 全量诊断清单 | 已实现编辑器消费者 | `ea6f3e92` 诊断清单与结构化日志；`eb75e4ef` 增加 `POST /workbench/diagnostics` 只读端点与检查面板，不改变 HTTP 失败出口 |

除上表外，不换框架、htmx 4.0.0、Jet v6.3.3、组件模型向 `pkg/builder/components/` 看齐、原生能力渐进增强、访客页静态发布，这些结论仍然有效。

---

## 一、现状统计（锚点 main@19fe9b92）

口径：只统计 git 已跟踪的 `internal/templates`、`pkg/view/ui/templates`、`pkg/builder` 下 `.html` / `.jet`；先剔除 Jet 与 HTML 注释，再按文本匹配调用与属性。**这是静态文本口径，不是运行覆盖率，也不是逐请求统计。** 数字锚定 `main@19fe9b92`，后续提交可能使其变化。

| 项 | 数值 | 说明 |
|---|---|---|
| 模板文件 | 257 | 上述三个范围 |
| 后台 `.html` | 153 个，19903 个换行 | 布局、片段与业务页面 |
| 公共 UI 模板 | 11 | `pkg/view/ui/templates/` |
| 内置组件 | 33 个 `.jet` | `pkg/builder/components/` |
| include 调用 | 250 | 带 `map(...)` 168、仅模板名 58、其它形态 24 |
| import 调用 | 49 | 与 include 语义不同，不能相加 |
| `.["t"]` 字面 | 3091 | 含别名赋值等形态，**不等于执行次数** |

htmx 与自建属性（文本计数）：

| 属性 | 次数 | 属性 | 次数 |
|---|---|---|---|
| `hx-target` | 217 | `data-write-result` | 128 |
| `hx-target:inherited` | 0 | `data-write` | 175 |
| `hx-swap` | 217 | `hx-get` | 28 |
| `hx-post` | 192 | `hx-disable` | 105 |
| `hx-sync` | 172 | | |

不再根据“`hx-target` 与 `hx-swap` 几乎 1:1 配对”推断重复原因；这些只是相同口径的文本计数，是否重复要回到具体调用点判断。

片段复用（同口径）：

| 片段 | 次数 | 口径 |
|---|---|---|
| `pagination` | 33 | include |
| `badge` | 62 | include |
| `empty_state` | 23 | include |
| `date_filter` | 13 | include |
| `bulk_bar` | 30 | import，**不混入 include** |

前四项合计 131，占 include 总数 250 的 **52.4%**。这是文本占比，不代表运行期覆盖。历史上“131 / 257 = 61%”把不同基数混在一起，不再使用。

不保留无证据的脚本体积、启动开销与性能估算，它们不构成验收依据。

### 组件加载层已经归一

`internal/templates/owned_templates.go` 的 `withOwnedTemplates()` 把 `core.RegisterTemplate` 登记的组件模板合并进后台渲染用的 Set。没归的是目录写法、取词与目标声明，不是加载机制。

### 片段分两处

```
pkg/view/ui/templates/admin/partials/    公共片段（badge / bulk_bar / csrf_field / date_filter /
                                          empty_state / nav-nodes / pagination / sidebar /
                                          toolbar_create / write_success）
internal/templates/admin/partials/       应用片段（locale_rows / media_field / media_gallery /
                                          rich_editor / stale_pages_drawer）
```

物理分散不是缺陷；调用按现有相对逻辑模板键。

---

## 二、为什么不动传输层

后台的主要链路是 Jet 输出完整页或片段，htmx 发起表单与查询并把 HTML 换进声明的区域，写基座处理本仓的响应协议。htmx 4 已提供本轮有用的显式继承、请求生命周期与 morph 交换，详见第十二节。

没有已证实的缺口要求引入第二套传输、客户端状态或模板体系，因此保留 htmx 4.0.0。这是本项目的取舍，不是对其他框架能力的排名。

---

## 三、组件归属与调用

公共片段继续由 `pkg/view/ui` 持有，业务页面与业务专用片段留在应用侧。片段有输入时明确约定数据形状，并按职责选择 `include` 或参数化 `block` / `yield`；是否有 props 不决定物理目录。本轮不新建 `ui/` 命名空间，也不废除已正确解析的相对引用。现行约定见 [模板规则](../internal/templates/CLAUDE.md) 和任务书 T8、T9。

---

## 四、四步草案与任务书落点

### 第 1 步：取词去前缀（T7，已验收）

[请求级 RenderScope](../pkg/view/jet/render_scope.go) 只把 `t` 与 `lang` 注入执行期变量表；`t(key, fallback, …args)` 统一处理无参数、位置参数与具名参数，`tf`/`tn` 已退役。后台嵌套 `include` 即使换成 struct 点上下文也能取词，不需要按语言创建 Set。迁移不是全局文本替换：旧别名、赋值、嵌套表达式的用法不同，需跟踪真实调用并比较代表页面渲染结果。用户要求完成整个任务书后重新开启；先取渲染基线再迁移，细节见任务书 T7。T8 仍不执行。

### 第 2 步：片段目录归一（T8，不执行）

复合 FS 按逻辑键叠加三层，`../partials/` 解析正确；物理目录分散不是已证实缺陷。不为目录数量搬文件，也不把业务专用片段机械移入通用 `pkg`。

### 第 3 步：组件契约化（T9，已验收）

本轮只做 `pagination` + `badge`：定义明确 props 与模板可调用的构造入口，用真实 struct 的执行测试验证。模板沿现有逻辑键调用，不引已取消的目录迁移。

目标继承另列验收：只对**确有共同目标的只读查询子树**使用容器 `hx-target:inherited`，不为降低计数机械改所有请求；写 form 仍自持非空 target/swap。Go struct 不会让 Jet 获得编译期字段检查，测试补位，不能把“字段名错”当成已由类型系统拦截。

### 第 4 步：JS 层收尾（T10，已验收）

1. **写基座认领**：`data-write` 承担 CSRF、响应校验、失败区、请求生命周期与成功动作，不替代 `hx-post`；按真实表单盘点需求，需要者接入，不需要者保持原生 `hx-post`
2. **抽屉 URL 化**：本地与远程两类都覆盖；首次访问恢复、后退关闭、前进重开、连续切换不串内容；自建条目与直接访问的已有 URL 分开处理，后者用 `replaceState` 清除抽屉状态，不盲目 `history.back()`；失效记录有提示，迟到响应不得重开旧抽屉。具体以任务书 T10 的执行规则为准
3. **加载态**：统一一个请求生命周期所有者，CSS 指示器与 `aria-busy` 只是它的表现；正常、失败、超时、取消、并发与控件移除都正确收尾

不动 `WBUI.register(init, dispose)` 的生命周期契约，不引前端框架。

---

## 五、借鉴 Unpoly 的设计问题

起草时借鉴了局部交换、响应协议和弹层历史三类问题，不引入 Unpoly。对本仓有用的落点是：只读子树可用 htmx 显式继承减少重复；目标由模板声明，不改用响应头传选择器；抽屉用 History API 描述本地与远程的打开状态，覆盖首次加载、前进后退、失效记录及迟到响应。实施仍以任务书 T9、T10 为准。

---

## 六、明确不做

- 不引入 Unpoly / Turbo / Datastar / fixi / Nue
- 不引入 Alpine.js，不另起客户端状态体系
- 不改成 SPA，不引入前端构建链；访客页保持静态发布
- 不把 `internal/templates` 的业务页面搬进 `pkg`（业务页面归应用）
- 不以“迁移期”为由保留新旧两套调用写法
- 不越过后端边界：成功导航由发起模板声明，后端不发 302 或 `HX-Redirect` / `HX-Location` / `HX-Refresh`

---

## 七、执行顺序与验收（以任务书为准）

本节是起草时的排序，不再作为实施指令。现行批次、范围与验收见任务书第 2 章与第 5 章。

| 起草时 | 现状 |
|---|---|
| 1 取词（旧计数 3052 处） | T7，**重新开启**；旧形态已清零，模板只保留 `t`（位置/具名参数走可变参数） |
| 2 目录归一 | T8，**不执行** |
| 3 契约（Top 5 + 131 调用点） | T9，只做 `pagination` + `badge`，已验收；target 继承结论 0 |
| 4 JS（`hx-post` 归零） | T10 已验收：按需认领 `data-write`，输入表单失败区完成；`hx-post` 不归零；跨壳进度已由 `e3e70b89` 统一为公共控件 |

“组件边界先稳定、再改 JS 交互”这一顺序判断仍成立；范围已按上表收敛。

---

## 八、可视化编辑器编译容错（已落地与历史基线）

### 现行（T1–T3 已落地）

- **服务端默认值**：`pkg/builder/clone.go` 的 `ClonePageWithDefaults` 生成工作副本；主页面与晚展开入口（全局块、结构槽位、菜单悬浮面板、扩展集合的子节点）在视图构造前都走副本补默认值，不修改 resolver 返回的缓存对象。`ContentKeys` 标记的内容字段只给编辑器插入使用，服务端不补（图片 src/alt、文本 text、图集 items、按钮/标题 text 等）。
- **补全语义**：缺键才补，两侧都是对象才递归；显式 `null`、空串、`0`、`false` 与已有数组保留。内容字段不补，空内容保持 incomplete，不能把第三方占位图或示例文案带进发布产物。非法 JSON、非对象 props、类型错误不被替换成合法默认值后静默通过。
- **错误优先级**：非法配置优先于“未填写”。六个组件（accordion、marquee、tabs、globalref、layoutSlot、heading）先检查 ID、格式、枚举与样式，再判缺内容。
- **两阶段一致**：未完成内容在预览降级为占位，发布一律阻断并报出真实节点 ID；非法配置在预览也不静默通过。
- **节点隔离**：所有组件渲染统一经 `_nodewrap.jet` 的 try/catch。Jet 的 try 把块内输出写入缓冲，成功才提交，失败丢弃半截输出；占位不含内部错误原文。根节点、递归子树、扩展集合、引用块、菜单面板都覆盖；文档壳与页面级骨架构建失败仍整页失败，普通 container 不因处于根位置被当成骨架。

### 历史基线（只说明为什么要修）

早期按方法名 grep 得出的“33 个组件、17 个无 Validate、1 个用 `ErrIncompleteNode`”是误判：`Atom[P].Validate` 是泛型包装器，注册即获得 ID、枚举与扩展校验，方法名不构成判据。当时对 46 个类型构造空 props 实测：通过 25、普通错误 18、incomplete 3。

根因是两侧默认值语义分裂：编辑器插入时合并 `PaletteMeta.DefaultProps`，服务端解码不注入；前端认为“没填 = 默认值”，后端认为“没填 = 零值”，零值过不了校验就整页失败。

历史草案里有四个会直接产生错误结果的做法，均已废弃：在 `Atom.Validate` 里就地深合并（污染保存链）、catch 中输出 `e.Error()`（内部原文上屏）、只给父模板的 child include 包 try（漏顶层与扩展节点）、只修 5 个组件（漏 heading）。

**当前矩阵**：`TestEmptyPropsMatrix` 实测 46 类型 = 通过 40 / 普通错误 0 / incomplete 6，名单为 accordion、globalref、layoutSlot、marquee、slider、tabs。

### 回归断言

| 场景 | 期望 |
|---|---|
| 编辑器删掉 heading 文字 | 预览完整渲染，该节点占位，其他节点正常；发布拦截并报该节点 ID |
| API 提交空 props 的 container | 预览正常（默认值生效） |
| 引用块 / 结构槽位 / 菜单面板中的同一节点 | 默认值效果一致，原对象不变 |
| 组件模板执行失败（非骨架） | 只替换失败节点；发布失败并定位最内层实际失败节点 |
| 文档壳、head/body、页面级布局失败 | 整页失败，不降级 |

---

## 九、浏览器原生能力（数据与落点）

### 数据来源

下表使用 [MDN Browser Compat Data v8.1.9](https://github.com/mdn/browser-compat-data/tree/v8.1.9) 的桌面版本数据，列出对应能力无需实验开关的起始版本。“不支持”与“仅预览版”均不计入基线。数据不是本仓跨浏览器实测。

| 能力 | Chrome / Edge | Safari | Firefox |
|---|---|---|---|
| [`<details>`](https://developer.mozilla.org/docs/Web/HTML/Reference/Elements/details) | 12 / 79 | 6 | 49 |
| [`showModal()`](https://developer.mozilla.org/docs/Web/API/HTMLDialogElement/showModal) | 37 / 79 | 15.4 | 98 |
| [容器尺寸查询 `@container`](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@container) | 105 / 105 | 16 | 110 |
| [`:has()`](https://developer.mozilla.org/docs/Web/CSS/Reference/Selectors/:has) | 105 / 105 | 15.4 | 121 |
| [`aspect-ratio`](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/aspect-ratio) | 88 / 88 | 15 | 89 |
| [`:focus-visible`](https://developer.mozilla.org/docs/Web/CSS/Reference/Selectors/:focus-visible) | 86 / 86 | 15.4 | 85 |
| [`<img loading="lazy">`](https://developer.mozilla.org/docs/Web/HTML/Reference/Elements/img#loading) | 77 / 79 | 15.4 | 75 |
| [`prefers-reduced-motion`](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@media/prefers-reduced-motion) | 74 / 79 | 10.1 | 63 |
| [`<details name>`](https://developer.mozilla.org/docs/Web/HTML/Reference/Elements/details#name) | 120 / 120 | 17.2 | 130 |
| [`inert`](https://developer.mozilla.org/docs/Web/API/HTMLElement/inert) | 102 / 102 | 15.5 | 112 |
| [`popover`（auto / manual）](https://developer.mozilla.org/docs/Web/API/HTMLElement/popover) | 114 / 114 | 17 | 125 |
| [`moveBefore()`](https://developer.mozilla.org/docs/Web/API/Element/moveBefore) | 133 / 133 | 不支持 | 144 |
| [`subgrid`](https://developer.mozilla.org/docs/Web/CSS/Guides/Grid_layout/Subgrid) | 117 / 117 | 16 | 71 |
| [OPFS `getDirectory()`](https://developer.mozilla.org/docs/Web/API/StorageManager/getDirectory) | 86 / 86 | 15.2 | 111 |
| [OPFS `createSyncAccessHandle()`](https://developer.mozilla.org/docs/Web/API/FileSystemFileHandle/createSyncAccessHandle)（仅 Dedicated Worker） | 102 / 102 | 15.2 | 111 |
| [跨文档 View Transitions](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@view-transition) | 126 / 126 | 18.2 | 仅预览版 |

移动端单独看：iOS 17 至 18.2 的 Popover 点击外部关闭不完整，18.3 起补齐。普通 `<details>` 与加 `name` 后的同组互斥不同；容器尺寸查询的版本也不能套到样式查询上。

### 三档兼容基线

| 场景 | 基线 | 结论 |
|---|---|---|
| **后台管理** | Chrome/Edge 110、Safari 16.4、Firefox 110 | `showModal()`、容器尺寸查询、`:focus-visible` 在基线内。`:has()` 和 `inert` 的独立属性受 Firefox 版本限制，`subgrid` 受 Chrome/Edge 版本限制；Popover 和 `<details name>` 不宜默认依赖 |
| **可视化编辑器** | Chrome/Edge 120+（目标） | Popover 和 `<details name>` 已在此版本线内；`moveBefore()` 从 133 起，不能作为 120+ 的必备能力。这不是已实现的版本拦截 |
| **前台页面（公开可访问）** | Chrome 90、Safari 15.0、Firefox 90 | 普通 `<details>`、`aspect-ratio`、减少动效偏好可按该桌面基线采用。Safari 15.0 和 Firefox 90 缺少 `showModal()`，三者均缺容器尺寸查询；Safari 15.0 的焦点样式与懒加载也不能依赖 `:focus-visible` 和 `loading="lazy"` |

### 检测与降级

- 先写可用的基准布局。容器尺寸查询可用 `@supports (container-type: inline-size)` 隔离增强；查询依赖容器的后代结构，不用容器自己的尺寸查询反过来控制自己。现有 [CSS 生成器](../pkg/builder/core/css.go) 已由 `2c971ba9` 统一给容器查询层加 `@supports` 守卫。
- JS 探测实际使用的 API，不判 UA。Popover 是非模态能力，不替代对话框，也不等于 CSS 锚点定位；不因支持 Popover 就重写现有 hovercard。`moveBefore()` 缺失时，`insertBefore()` 不是保留 iframe 或视频内部状态的等价操作，不承诺无损重排。
- 新特性不可用时，核心流程仍能通过键盘、链接或表单完成。OPFS 不保证数据永久保留，不替代已保存草稿；跨文档切换不依赖 View Transitions。

### 在本仓值得试的能力

以下按可验证的收益排列，仅是后续候选，不扩大任务书范围。

| 候选 | 已核验现状 | 最小试点与验收 |
|---|---|---|
| `aria-current`（[MDN](https://developer.mozilla.org/docs/Web/Accessibility/ARIA/Reference/Attributes/aria-current)） | [侧栏模板](../pkg/view/ui/templates/admin/partials/nav-nodes.html) 的 `is-active` 可表示最长路径前缀归属 | 只在确为当前页的链接上输出 `aria-current="page"`。分别验证精确页与未列在菜单里的子页，父栏目仍按现有逻辑高亮与展开 |
| 原生 `dialog` | [弹窗](../pkg/view/ui/assets/js/ui/modal.js) 和[确认框](../pkg/view/ui/assets/js/ui/confirm.js) 已用；[后台预览放大](../pkg/view/ui/assets/js/ui/preview-zoom.js) 仍维护自绘弹层 | 只试预览放大，保留 iframe 沙箱与缩放；验证键盘进入、Esc 退出、焦点回到发起处以及滚动恢复。前台灯箱不是同一兼容档，不在试点内 |
| `loading="lazy"` | [建站图片模板](../pkg/builder/components/image/image.jet) 已能输出；[媒体管理](../internal/templates/static/js/media-admin.js) 有动态生成的缩略图 | 只试非首屏缩略图，保留尺寸、URL 与替代文本；对比网络请求并验证滚动后可见，首屏关键图不改 |
| `:focus-visible` 与 `prefers-reduced-motion` | 两种能力解决不同问题，分别用于焦点和动效 | 原生可见焦点作兜底，只在支持时细化样式；启用减少动效偏好后，验证抽屉开闭和焦点回归不依赖动画结束 |
| `aspect-ratio` | [图集样式](../pkg/builder/components/gallery/gallery.css) 已用 | 用于已知比例的媒体框；验证资源加载前后占位尺寸一致，不以固定高度替代内容布局 |

---

## 十、明确不做的第二组

- 不以 HTML-in-Canvas 代替语义 DOM，不以 CSS `filter` 代替组件边界。
- 不为新能力引入 polyfill 打包链。Streaming HTML、Declarative Shadow DOM、Speculation Rules、跨文档转场和 OPFS 不进入本轮；目前没有验收需求要求改动发布或编辑器存储链。
- 不做组件结果缓存或 Set 合并；若以后考虑，先用实际问题与测量支撑。

---

## 十一、执行顺序（含容错修复）

起草时的“第 0 步”（`DecodeProps` 深合并 + 5 组件 + `renderView` 缓冲）已被 T1–T3 改写，并已随批 1 落地。现行顺序与状态：

| 批 | 任务 | 状态与要点 |
|---|---|---|
| 1 | T1 + T2 + T3 | 已提交验收：副本制默认值与晚展开入口、六组件语义拆分、统一 `_nodewrap` 隔离 |
| 2 | T11 | 已提交验收：复用 `FailScene` / `FailStatus`，按真实路由身份核对，含后续偏移修复 |
| 3 | T5 + T6 | 已提交，定向回归通过；字段覆盖与浏览器验收缺口见第零节 |
| 4–7 | T7 / T8 / T9 / T10 | T7、T9、T10 已验收；T8 不执行 |
| 8（提前实施） | T4 | 全量诊断与日志消费者已单独提交并验收；详见 [进度记录](frontend-taskbook-progress.md) |

---

## 十二、htmx 4 官方能力与本仓选择

以下引用固定到 htmx v4.0.0；仓内 [bundle](../pkg/view/ui/assets/js/ui/htmx.min.js) 与 npm 同版本发布包逐字节一致。

### 12.1 显式继承

[官方迁移指引](https://github.com/bigskysoftware/htmx/blob/v4.0.0/dist/skills/htmx-guidance.md)说明 v4 默认不隐式继承。确有共同目标的只读子树可由容器声明一次：

```html
<div hx-target:inherited="#out">
  <button type="button" hx-get="/a">查询 A</button>
  <button type="button" hx-get="/b">查询 B</button>
</div>
<div id="out"></div>
```

Chrome 隔离探针已验证后代 GET 能继承并更新该目标。这不能证明 217 处目标声明都由迁移产生，或都能删。写表单仍自持 target/swap。

### 12.2 状态码与响应分区

[`hx-status`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/30-hx-status.md) 能按状态码调整交换。在没有本仓写基座接管的最小示例里，可以这样选择 422 的目标和内容：

```html
<form action="/query" method="get" hx-get="/query" hx-target="#results"
      hx-status:422='target:"find [data-error]" select:#details'>
  <button type="submit">查询</button>
  <div data-error></div>
</form>
<div id="results"></div>
```

- `find` 从发起元素找后代，422 响应需含 `#details`；为整个 `find [data-error]` 加引号，不然实际解析到的 `target` 只有 `find`。
- htmx 默认让 4xx/5xx 进入交换流程，`noSwap` 初始为 204/304。[`swap:none`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/08-hx-swap.md) 也不是禁止所有更新：它不插入主内容，但 OOB 和 `<hx-partial>` 仍可执行。
- 本仓不把写表单迁到 `hx-status`。已认领的请求由[写基座](../pkg/view/ui/assets/js/ui/write-base.js)在 [`htmx:after:request`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/03-events/03-htmx-after-request.md) 验证响应；失败只进入发起宿主的错误区，阻断原生交换，`htmx:before:swap` 再拒绝未接受或迟到响应。写基座也拒绝后端 `HX-*` 指令（包括 `HX-Retarget`）；交换目标仍归模板。

### 12.3 可选能力与本仓取舍

| 能力 | 取舍 |
|---|---|
| [`hx-trigger="intersect once"`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/07-hx-trigger.md#intersect) | 可试后台非关键只读区的按需加载。同一元素只自动触发一次；先有普通入口或明确重试动作，不延迟首屏核心内容或引入访客整页动态渲染 |
| [`innerMorph` / `outerMorph`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/08-hx-swap.md) | [工作台](../internal/templates/workbench/layout.html) 已用 `innerMorph`；`b8cbaa46` 用真实 Chrome 钉住焦点/光标与失焦后跟随服务端的行为；只在 DOM 身份稳定且有明确收益的区域继续试，不取代现有需要回调的 idiomorph 消费者 |
| [`hx-preserve`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/27-hx-preserve.md) | 依赖同一个稳定 ID，不保证文本框光标、iframe 等状态；没有明确保留对象时不加 |
| [`hx-indicator`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/20-hx-indicator.md) 与 [`hx-sync`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/22-hx-sync.md) | indicator 是加载态表现，不新增第二套全局进度；保留写操作防重的 `drop`，只读查询可按需要用 `replace` 让新查询取代旧查询，不把取消客户端请求当成撤回服务端写入 |
| [`<hx-partial>`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/06-tags/01-hx-partial.md) | 确需一份成功响应更新多块区域时才考虑；不接管错误区，不强制改现有 OOB |
| [`hx-history-elt`](https://github.com/bigskysoftware/htmx/blob/v4.0.0/www/src/content/reference/01-attributes/34-hx-history-elt.md) | 面向页面历史恢复；不替代 T10 的抽屉 URL 和 History API 契约 |

---

## 十三、模板层：Jet 的能力与本仓选择

以下语义见 [Jet v6.3.3 官方文档目录](https://github.com/CloudyKit/jet/tree/v6.3.3/docs) 的 `syntax.md`（`include`、`block`、`yield`、`content`、`import`、`try / catch`），并用同版本源码和测试核对。本仓留用 Jet；Go struct 不会让 Jet 字段获得静态类型检查。

### 13.1 现有组合能力

- `include` 可传一个点上下文；省略时沿用当前点。点上下文可用 struct，请求级变量仍通过执行期变量表传递。公共片段有明确的输入时优先显式传参，纯结构片段无需虚构空 struct。
- `import` 引入 block 定义而不执行导入模板。`block` 若定义在正在执行的模板里，则定义处也会调用。`yield` 支持命名参数、参数默认值与可选点上下文；现有 `bulk_bar` 已采用 `import` / `yield`。
- `yield content` 可把调用处的内容放进公共结构。若两个页面确实共享工具条外壳、只差内部按钮，可用这个插槽，而不新建解析器或通用属性袋。先验真实插槽的结构与取词；不把 T9 的两个片段强制改成插槽。
- `try/catch` 成功才提交 `try` 缓冲，失败丢弃半成品；`catch` 自身的错误会继续上抛。本仓由 `_nodewrap` 隔离构建组件，不在每个模板重复写错误边界。

### 13.2 可选数据与请求隔离

| 探针形态 | 实际结果 |
|---|---|
| `map[string]any` 缺键，下标直接输出或直接调用缺失的 `t` | 可能空输出而不报错；不等于有取词兜底 |
| 下标缺键后作为普通 Go 函数参数 | 已复现运行时无有效参数值的错误，不是所有下标写法都静默 |
| 点号缺键或 struct 缺字段 | 执行时可以报错；是否影响整页取决于外层错误边界 |
| 键存在、值是 `nil` | 直接输出可能得到 `&lt;nil&gt;`，不等同于缺键或有效译文 |

页面渲染用 `Execute(w, vars, data)` 按请求传取词闭包，不对共享 Set 调用 `AddGlobal` 注入用户或语言数据。[取词契约探针](../internal/templates/jet_template_contract_probe_test.go) 覆盖缺键、不同表达式位置、嵌套片段取词及并发语言隔离。两个 Set 继续按装配职责保留；不把更换 `WithCache` 当作已经验证的热更新方案。

### 13.3 T5 字段契约测试

[字段契约测试](../pkg/builder/component_template_contract_test.go) 用真实 View 执行组件模板，并用普通分支、互斥分支各一处错误字段名做反向验证。`bcf8f941` 已补齐图集轮播、视频嵌入、表单多字段、表格空态、导航悬浮面板、集合卡片等可达分支；显式夹具落入 incomplete 会直接失败，不可达分支以校验器或 `BuildView` 证据记录，不用跳过当覆盖。
