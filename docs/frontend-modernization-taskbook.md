# 前端现代化整改任务书（Modern Web Modernization Task Book）

> **定位**：本任务书基于 **Modern Web Guidance** 对 `go_wp` 前端三大域（画布与编辑器内容操作、可视化组件与扩展组件、UI 生成的静态页面输出）的系统性审查编制，可直接分派第三方研发实施。
> **执行模式**：**持续推进、无需批间停顿等待，全部任务完成编码后再最后统一验收**。
> **规则源声明**：全仓唯一架构与工程规则源仍为根目录 [AGENTS.md](../AGENTS.md)。本任务书所有实施要求均不得突破其层边界、协议与门禁约束。

---

## 0. 任务书定位、背景与开发红线

### 0.1 任务背景
`go_wp` 目前在静态产物级联层（`@layer`）、内容寻址共享类、容器查询（`@container`）、原生 `<details>` 手风琴、后台 `<dialog>` 模态基座、响应式图片 `<picture>`/`fetchpriority` 等方面已具备良好的现代 Web 基础，但在以下环节存在明显短板，需通过本任务书分三批（`M1`–`M10`）补齐：
1. **高影响交互缺陷**：中文输入法（IME）按回车误触发、访客侧弹窗/灯箱缺乏 Top Layer 与焦点陷阱、组件 CSS 白名单拦截标准 `mask-*` 等现代属性。
2. **静态产物健壮性与核心网页指标（CWV）**：`animation-timeline: view()` 缺少 `@supports` 守卫、图片缺少固有 `width`/`height`、缺少无障碍跳过链接（Skip Link）、深色主题未声明 `color-scheme`、`prefers-reduced-motion` 遗漏跨页转场与滚动行为。
3. **编辑器交互与代码卫生**：画布与大纲树右键菜单缺少 Top Layer / ARIA 键盘导航且存在全局监听泄漏、全仓遗留 `innerHTML = ''` 与 `JSON.parse(JSON.stringify())` 需现代替代。

### 0.2 开发红线（每项任务必须严格遵守）
- **开发阶段不做历史兼容**：发现旧实现设计问题直接修正，同步更新受影响的测试或 golden 文件；不新增兜底适配层或双轨接口。
- **不引入新框架或构建链**：保持现有 Go + Jet v6 + HTMX 4 + 原生 TypeScript/CSS 体系；严禁引入前端框架、运行时 CSS-in-JS 或第三方 polyfill 打包链。
- **构建产物强制对齐**：任何修改 `.ts` / `.css` 源码的任务，在最终统一验收及提交前必须执行：
  ```bash
  go run ./cmd/assetbuild && go run ./cmd/assetbuild -check
  ```
- **严格依赖方向与架构边界**：`cmd → routers → module/* → pkg/*`；`pkg` 严禁 `import internal`；组件样式新增属性必须在 `pkg/builder/core/css_whitelist.go` 登记。
- **i18n Key 规范**：若在 Jet 模板或 enums 中新增语义词条 key，仅限 ASCII 字母数字、首字符为字母、长度 `1–15`，不含点号或动态拼接；文案同步登记至 `public/schema` 词条数据段。
- **提交与分支纪律**：开发过程中按顺序持续推进 `M1–M10`，无需在各批完成后停顿等待确认；可按逻辑分段提交或在全部完成、统一验收通过后精确暂存提交，提交信息建议标明任务编号（例：`feat(builder): M1-M10 前端现代化改造`）；禁止使用 `git add -A`，严禁跳过门禁。

### 0.3 明确不做清单（Non-Goals / 禁止过度改造）
以下能力受限于当前浏览器 Baseline（Firefox / Safari 正式版支持度），**本期明确禁止盲目替换**：
1. **禁止将后台自定义下拉框替换成 CSS `appearance: base-select`**：[select.ts](../pkg/view/ui/src/js/ui/select.ts) 承担了 `≥8` 项搜索过滤与 Linux Wayland/GTK 兼容，现阶段仅修复 IME 问题，保留自定义结构。
2. **禁止删除已有原生 `<dialog>` 的背景点击关闭兜底**：[modal.ts](../pkg/view/ui/src/js/ui/modal.ts#L92)、[preview-zoom.ts](../pkg/view/ui/src/js/ui/preview-zoom.ts#L148)、[productgallery/enhance.ts](../internal/builder/extensions/productgallery/enhance.ts#L89) 的 `e.target === dialog` 逻辑应保留；`<dialog closedby="any">` 仅可作为特性检测后的渐进增强。
3. **禁止无降级使用 `sibling-index()` 或 CSS Anchor Positioning**：如 [hamburger.css](../pkg/builder/components/hamburger/hamburger.css#L95) 保持现状；弹层定位不得移除现有 JS 视口边界计算。

---

## 1. 任务总表与持续推进顺序

> 按 `批 1（M1–M4）→ 批 2（M5–M7）→ 批 3（M8–M10）` 顺序连续实施，**不设批间停顿等待**；全部改动落盘后再按第 5 节执行最后统一验收。

| 批次 | 编号 | 任务名称 | 优先级 | 工作量 | 前置依赖 | 可并行性 | 所属域 |
|---|---|---|---|---|---|---|---|
| **批 1** | **M1** | 全仓中文输入法（IME）回车误触发修复 | P0 | S | 无 | 与 M2–M4 并行 | 编辑器 + 组件 |
| **批 1** | **M2** | 组件 CSS 白名单开放标准现代属性并补齐遮罩标准语法 | P0 | S | 无 | 与 M1, M3, M4 并行 | 核心引擎 + 组件 |
| **批 1** | **M3** | 静态页减弱动效覆盖跨页转场/滚动与暗色主题 `color-scheme` 自动声明 | P1 | S | 无 | 与 M1, M2, M4 并行 | 静态页输出 |
| **批 1** | **M4** | 静态页无障碍跳过链接（Skip Link） | P1 | S | 无 | 与 M1–M3 并行 | 静态页输出 |
| **批 2** | **M5** | CSS 滚动驱动动画（`animation-timeline`）编译期自动 `@supports` 守卫 | P1 | M | M2 | 与 M6, M7 并行 | 核心引擎 + 组件 |
| **批 2** | **M6** | 访客侧弹窗 / 底部抽屉 / 灯箱统一升级原生 `<dialog>` Top Layer | P0 | L | M2 | 与 M5, M7 并行 | 可视化组件 |
| **批 2** | **M7** | 图片固有 `width`/`height` 输出消除 CLS + 首屏 LCP 预加载 | P1 | M | 无 | 与 M5, M6 并行 | 静态页 + 图片组件 |
| **批 3** | **M8** | 画布与大纲树右键菜单现代化（Popover + ARIA + 防泄漏） | P1 | M | 无 | 与 M9, M10 并行 | 画布与编辑器 |
| **批 3** | **M9** | 全仓前端 `innerHTML = ''` 与 `JSON.parse(JSON.stringify())` 批量现代替换 | P2 | S | 在 M1/M6/M8 后合入避免冲突 | 与 M10 并行 | 全前端域 |
| **批 3** | **M10** | 后台折叠高度动画、AI 输入框自增高与静态页 Speculation Rules 开关 | P2 | M | M2（含白名单若涉及） | 与 M9 并行 | 后台 UI + 静态页 + 主题设置 |

> 工作量参考：`S`（≤ 0.5 人日）、`M`（0.5–1.5 人日）、`L`（2–3 人日）。

---

## 2. 批 1 任务明细（低风险高收益，优先落地）

### M1：全仓中文输入法（IME）回车误触发修复（P0 / S）

- **问题描述**：多处搜索框与标签输入框在 `keydown` 监听 `Enter` 时，未判断是否处于输入法组字状态（`event.isComposing || event.keyCode === 229`），导致中文拼音选词或英文候选上屏按回车时直接误选下拉项、误提交搜索或把拼音切片成标签。
- **参考标准实现**：[pkg/view/ui/src/js/ui/ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts#L711-L716) 已正确处理 `e.isComposing || e.keyCode === 229`。
- **涉及文件与修改点**：
  1. [pkg/view/ui/src/js/ui/select.ts](../pkg/view/ui/src/js/ui/select.ts#L310-L318)：`searchOnKeydown` 在 `case 'Enter'`（以及必要时 `ArrowUp`/`ArrowDown` 选词冲突场景）前拦截 `if (e.isComposing || e.keyCode === 229) return;`。
  2. [pkg/builder/components/form/enhance.ts](../pkg/builder/components/form/enhance.ts#L90-L95)：标签输入框 `keydown` 拦截 `if (e.isComposing || e.keyCode === 229) return;`，确保中文输入法按 `Enter` 或英文逗号组字期间不拆芯片。
  3. [internal/templates/src/js/editor-app/methods/controls/product.ts](../internal/templates/src/js/editor-app/methods/controls/product.ts#L154-L156)：`search.addEventListener('keydown', ...)` 增加 `if (event.isComposing || event.keyCode === 229) return;`。
  4. [internal/module/workbench/inbound/http/scripts/editor_bridge.ts](../internal/module/workbench/inbound/http/scripts/editor_bridge.ts#L524) 与 [L616](../internal/module/workbench/inbound/http/scripts/editor_bridge.ts#L616)：现有 `if (e.isComposing) return;` 补齐 `|| e.keyCode === 229` 以兜底旧版 Safari `compositionend` 时序差异。
- **验收标准**：
  - 上述 4 个文件所有 `Enter` 拦截均具备 `isComposing || keyCode === 229` 守卫。
  - 补充或更新无头浏览器/单元测试，模拟 `KeyboardEvent('keydown', { key: 'Enter', isComposing: true })` 及 `keyCode: 229` 时，下拉选中、标签切分、商品搜索、画布编辑确认均不误触发。

---

### M2：组件 CSS 白名单开放标准现代属性并补齐遮罩标准语法（P0 / S）

- **问题描述**：[pkg/builder/core/css_whitelist.go](../pkg/builder/core/css_whitelist.go#L19-L104) 通过 `vendorPropRe` 放行了 `-webkit-mask-*`，但 `safeDeclProps` 遗漏了标准属性 `mask-image` / `mask-size` 等，导致部分组件被迫仅声明 `-webkit-mask-*`；此外部分现代标准 CSS 属性也未放行，阻碍后续组件升级。
- **涉及文件与修改点**：
  1. [pkg/builder/core/css_whitelist.go](../pkg/builder/core/css_whitelist.go#L19-L75)：在 `safeDeclProps` 中补充注册以下 Baseline 标准属性：
     - 遮罩类：`mask-image`, `mask-size`, `mask-position`, `mask-repeat`, `mask-composite`, `mask-mode`, `mask-origin`, `mask-clip`
     - 滚动与容器交互：`overscroll-behavior`, `overscroll-behavior-x`, `overscroll-behavior-y`, `scrollbar-gutter`, `scrollbar-color`
     - 3D 与渲染行为：`transform-style`, `color-scheme`, `view-transition-name`, `field-sizing`, `interpolate-size`
  2. 为以下组件 CSS 在 `-webkit-mask-*` 声明之后**紧跟补齐标准 `mask-*` 声明**（保留 `-webkit-mask-*` 作 Safari 旧版本兼容回退）：
     - [pkg/builder/components/arcgallery/arcgallery.css](../pkg/builder/components/arcgallery/arcgallery.css#L153)
     - [pkg/builder/components/imagecarousel/imagecarousel.css](../pkg/builder/components/imagecarousel/imagecarousel.css#L324-L336)
     - [internal/builder/extensions/articlelist/articlelist.css](../internal/builder/extensions/articlelist/articlelist.css#L524-L536)
- **验收标准**：
  - 在 `pkg/builder/core/` 测试中覆盖上述新增白名单属性的放行测试，并保留 `unsafeDeclProps`（`-moz-binding` 等）拒绝回归。
  - 上述 3 个组件的编译输出 CSS 中同时包含 `-webkit-mask-image`/`-webkit-mask-size` 与标准 `mask-image`/`mask-size`，且全部组件测试及黄金比对测试通过。

---

### M3：静态页减弱动效覆盖跨页转场/滚动与暗色主题 `color-scheme` 自动声明（P1 / S）

- **问题描述**：
  1. [pkg/builder/theme_settings.go](../pkg/builder/theme_settings.go#L45-L59) 中的 `reducedMotionCSS` 只重置了 `*, *::before, *::after`，遗漏了 `html` 平滑滚动（`scroll-behavior: auto !important`）以及 `ViewTransitionsCSS()`（[L61-140](../pkg/builder/theme_settings.go#L61-L140)）输出的 `::view-transition-group(*)` / `::view-transition-old(*)` / `::view-transition-new(*)`。
  2. [ThemeVarsCSS()](../pkg/builder/theme_settings.go#L460-L486) 未根据主题背景色自动声明 `color-scheme`，深色站点的原生滚动条、输入框背景和首帧画布会显示刺眼浅色。
- **涉及文件与修改点**：
  1. [pkg/builder/theme_settings.go](../pkg/builder/theme_settings.go#L45-L140)：
     - `reducedMotionCSS` 内补充 `html { scroll-behavior: auto !important; }` 以及伪元素 `::view-transition-group(*), ::view-transition-old(*), ::view-transition-new(*) { animation-duration: 0.01ms !important; animation-delay: 0ms !important; }`；同时将 `ViewTransitionsCSS()` 里的具体动效规则（`wipe-left` / `clip-reveal` / `scale-fade` / `fade`）包入 `@media (prefers-reduced-motion: no-preference) { ... }`（保留 `@view-transition { navigation: auto; }` 或统一收敛）。
  2. [pkg/builder/theme_settings.go](../pkg/builder/theme_settings.go#L460-L486)：
     - 复用文件内已有的 `parseHexColor` 计算 `t.Colors.Background` 相对亮度；当配置了背景色且亮度低于暗色阈值（例如相对亮度 `< 0.25`）时输出 `:root{ color-scheme: dark; }`，否则输出 `color-scheme: light;`（未配置背景色时不输出，保持零样式侵入）。
  3. 同步完善测试：[pkg/builder/reduced_motion_test.go](../pkg/builder/reduced_motion_test.go) 与 `pkg/builder/theme_view_transitions_test.go`。
- **验收标准**：
  - `ReducedMotionCSS()` 开启或全局输出包含 `scroll-behavior: auto !important` 与 `::view-transition-*` 抑制；`prefers-reduced-motion: reduce` 仿真下跨页转场不再执行长时位移/裁剪动画。
  - 深色背景 Theme 配置编译产物在 `:root` 中输出 `color-scheme: dark`。

---

### M4：静态页无障碍跳过链接（Skip Link）（P1 / S）

- **问题描述**：编译器 [pkg/builder/builder.go](../pkg/builder/builder.go#L580-L592) 已经用 `<main id="main-content">` 包裹了主内容区，但 [pkg/builder/document.jet](../pkg/builder/document.jet#L20-L21) `<body>` 开头缺少对应的 Skip Link，键盘用户每访问新页面均需穿过页眉导航菜单。
- **涉及文件与修改点**：
  1. [pkg/builder/builder.go](../pkg/builder/builder.go#L580-L600,L669-L738) 与 [pkg/builder/document.jet](../pkg/builder/document.jet#L20-L21)：
     - 仅当编译页面输出中存在 `id="main-content"` 且处于访客静态输出或完整预览（按架构约定判断）时，在 `<body>` 首个子元素位置插入 `<a class="sky-skip-link" href="#main-content">{{ .SkipToContentLabel }}</a>`；默认文案通过既有翻译回调获取（遵守 i18n Key 1–15 字符规则，例如 `skipToMain`，兜底 `跳到主内容`）。
     - 样式注入 `@layer sky-base`：平时视觉隐藏（`position: fixed; left: 12px; top: 12px; transform: translateY(-200%); opacity: 0; pointer-events: none; z-index: 9999;` 或同效高可靠方案），在 `:focus-visible` 时显现（高对比度背景、清晰文字与可见焦点环 `outline: 2px solid currentColor`）。
  2. 更新 `public/schema` 中 `sys_i18n` 数据段（补齐新增词条的中英记录）。
  3. 检查并更新受 `<body>` 首元素偏移影响的测试（如 [pkg/builder/structure_slots_test.go](../pkg/builder/structure_slots_test.go)）。
- **验收标准**：
  - 含 `<main id="main-content">` 的编译 HTML 在 `<body>` 紧邻位置输出 `.sky-skip-link` 并指向 `#main-content`；不含 `<main id="main-content">` 的页面不输出无效死链。
  - 浏览器 Tab 键首次聚焦即落入 `.sky-skip-link` 并可见，按 `Enter` 可跳转至主内容区域。

---

## 3. 批 2 任务明细（组件与静态产物架构升级）

### M5：CSS 滚动驱动动画（`animation-timeline`）编译期自动 `@supports` 守卫（P1 / M）

- **问题描述**：[pkg/builder/core/groups.go](../pkg/builder/core/groups.go#L559)、[cardstack.css](../internal/builder/extensions/cardstack/cardstack.css#L52) 等直接使用 CSS Scroll-Driven Animations（`animation-timeline: view()`）。在 Firefox 正式版及旧版本 Safari 上，`animation-timeline` 当前仍属受限特性：直接裸写会导致浏览器丢弃 `animation-timeline` 却保留 `animation: ...`，从而在页面刚加载时就误播完动画或停留在起始 `0%` 透明状态（内容不可见！）。
- **参考模式**：[pkg/builder/core/css.go](../pkg/builder/core/css.go#L318-L341) 对容器查询已有的 `@supports (container-type: inline-size)` 守卫桶设计。
- **涉及文件与修改点**：
  1. [pkg/builder/core/css.go](../pkg/builder/core/css.go) 与 [pkg/builder/core/component_css.go](../pkg/builder/core/component_css.go) / [pkg/builder/core/groups.go](../pkg/builder/core/groups.go)：
     - 方案 A（推荐）：在 `CSSBuckets` 中为滚动驱动声明/规则增加独立桶或输出阶段拆分——把依赖 `animation-timeline` 与 `animation-range` 的声明（以及仅服务于该滚动时间轴、离开时间轴会损坏可见性的 `animation` 规则）自动包裹在 `@supports ((animation-timeline: view()) and (animation-range: 0% 100%)) { ... }` 中输出。
     - 确保**基准规则**（未进 `@supports` 的部分）在不支持 `animation-timeline` 的浏览器中保持元素 `opacity: 1` 及正常布局可读，绝不出现内容永久隐藏。
  2. 检查使用 `animation-timeline: view()` 的组件与入场动画（如 `reveal`、`cardstack.css`、`timeline.css`），同步核对或更新 [pkg/builder/reveal_test.go](../pkg/builder/reveal_test.go)、[pkg/builder/core/animation_tracks_test.go](../pkg/builder/core/animation_tracks_test.go) 及 `pkg/builder/testdata/golden/`（若 golden 输出层包裹发生变化需确认原因后更新）。
- **验收标准**：
  - 任何包含 `animation-timeline:` 的输出 CSS 规则均被 `@supports ((animation-timeline: view()) ...)` 正确守卫。
  - 在禁用或不支持 `animation-timeline` 的浏览器条件下验证：元素保持 `opacity: 1`、内容可见且不误触发进场滚动关键帧。

---

### M6：访客侧弹窗 / 底部抽屉 / 灯箱统一升级原生 `<dialog>` Top Layer（P0 / L）

- **问题描述**：
  1. [dialog.jet](../pkg/builder/components/dialog/dialog.jet#L1-L5) + [dialog/enhance.ts](../pkg/builder/components/dialog/enhance.ts) 与 [bottomsheet.jet](../pkg/builder/components/bottomsheet/bottomsheet.jet#L1-L5) + [bottomsheet/enhance.ts](../pkg/builder/components/bottomsheet/enhance.ts) 当前用 `<details>` 模拟 `role="dialog" aria-modal="true"`，脱离了浏览器 Top Layer，易受祖先 `overflow: hidden` / `transform` 遮挡与裁切，且缺乏原生焦点陷阱与背景页面 `inert`。
  2. [gallery/enhance-lightbox.ts](../pkg/builder/components/gallery/enhance-lightbox.ts#L50-L94) 与 [video/enhance.ts](../pkg/builder/components/video/enhance.ts#L70-L104) 动态插入固定定位 `div`（`z-index: 9999`）并手动改写 `document.body.style.overflow`，其中 `video` 灯箱甚至缺失焦点转移与关闭后焦点返还。
  3. [image.jet](../pkg/builder/components/image/image.jet#L1) 的灯箱将 `<div class="sky-lightbox">` 与整套 `<picture>/<img>` 直接平铺在初始 HTML 中（且灯箱大图未设 `loading="lazy"`），平白拉高 DOM 体积与并发加载。
- **涉及文件与修改点**：
  1. **Dialog & BottomSheet**：
     - 模板结构改为触发按钮（可选）+ 原生 `<dialog class="... sky-dlg" ...>` / `<dialog class="... sky-bs" ...>`。
     - `enhance.ts` 对打开统一调用 `dialog.showModal()`、关闭调用 `dialog.close()`（保留外部 `[data-modal-open="<modalId>"]`、自动延迟/滚动/离屏触发、本地 `sessionStorage`/`localStorage` 频控，以及画布编辑态 `inEditor` 不自动弹窗的既有契约）。
     - CSS 移除多余的手工 `backdrop` DOM 节点，改用原生 `dialog::backdrop`，并加 `overscroll-behavior: contain;` 防止滚动穿透。
     - 打开 `showModal()` 前记录 `opener = document.activeElement`，监听原生 `close` 事件将焦点返还给 `opener`。
  2. **Gallery & Video 灯箱**：
     - [pkg/builder/components/gallery/enhance-lightbox.ts](../pkg/builder/components/gallery/enhance-lightbox.ts) 与 [pkg/builder/components/video/enhance.ts](../pkg/builder/components/video/enhance.ts) 改为创建或复用 `<dialog>`，使用 `showModal()` 打开、`dialog.close()` 关闭；移除对 `document.body.style.overflow` 的直接污染（用 CSS `:root:has(dialog[open]) { overflow: hidden; }` 或 `overscroll-behavior: contain` 替代）。
     - 补齐 `video` 灯箱关闭时暂停/清空视频源避免后台继续出声，并将焦点归还触发按钮。
     - 保留 `dialog.addEventListener('click', (e) => { if (e.target === dialog) dialog.close(); })` 作为点击遮罩关闭兼容实现（不强依赖未全量普及的 `closedby="any"`）。
  3. **Image 灯箱**：
     - [pkg/builder/components/image/image.jet](../pkg/builder/components/image/image.jet) 与对应增强脚本：移除初始 DOM 内未设懒加载的重复 `<picture>/<img>` 节点，改为点击 `[data-sky-lightbox-open]` 时动态生成或延迟加载大图进 `<dialog>` 并 `showModal()`。
- **验收标准**：
  - 画布预览态（`?editor=1`）不阻断正常展示，也不自动弹出营销弹窗。
  - 访客态点击打开 Dialog / BottomSheet / Gallery / Video / Image 灯箱时，元素位于浏览器 Top Layer（不受父容器 `overflow: hidden` / `transform` 裁切），按 `Tab` 焦点锁定在弹窗内部，按 `Esc` 或点击遮罩关闭后焦点精准回到触发按钮。

---

### M7：图片固有 `width`/`height` 输出消除 CLS + 首屏 LCP 预加载（P1 / M）

- **问题描述**：[image.jet](../pkg/builder/components/image/image.jet#L1) 已非常规范地输出 `<picture>` / `srcset` / `sizes` / `fetchpriority` / `loading` / `decoding`，但 `<img>` 缺少固有 `width` 和 `height` HTML 属性，在未设置 `aspect-ratio` 的流式布局中容易造成 CLS 布局抖动；同时首屏 LCP 大图若在 `<picture>` 中未显式 preload，预加载扫描发现时机可进一步提前。
- **已确认现状与口径**：**决策 1 已拍板——历史媒体数据不用管（开发期可直接清空），不做存量历史图片宽高迁移/回填**。[internal/module/media/dto/media_resp.go](../internal/module/media/dto/media_resp.go#L35-L47) 的 `VariantRef` 与 [media_variant_model.go](../internal/module/media/model/media_variant_model.go#L39) 均已具备 `Height` 字段；直接将其透传至前端即可，未探测到有效尺寸时跳过不输出 `width`/`height` 属性。
- **涉及文件与修改点**：
  1. 核对 [internal/module/media/service/media_variant.go](../internal/module/media/service/media_variant.go#L383-L423) 的 `ProbeImageVariants` 已返回 `Height`，在 [pkg/builder/core/render.go](../pkg/builder/core/render.go#L459-L462) 与 [pkg/builder/source_shapes.go](../pkg/builder/source_shapes.go#L4) 的 `AssetVariant` 增加 `Height int`，并在 [internal/builder/publish/compile_site.go](../internal/builder/publish/compile_site.go#L180-L188) 完成 `Height` 映射。
  2. [pkg/builder/components/image/jet.go](../pkg/builder/components/image/jet.go) 与 [image.jet](../pkg/builder/components/image/image.jet)：通过 `probe` 获取主图/变体的正数 `Width`、`Height`（仅在 `Width > 0 && Height > 0` 时输出 `width="{{ .V.Width }}" height="{{ .V.Height }}"`，未获取到尺寸时保持不输出，避免写出 `0`），配合组件 CSS `height: auto;` 防止比例失真。
  3. （增强项）LCP Preload：[pkg/builder/builder.go](../pkg/builder/builder.go) 在页面编译阶段记录首个带 `fetchpriority="high"` 的图片 URL / `srcset` / `sizes`，在 [pkg/builder/document.jet](../pkg/builder/document.jet) `<head>` 内（CSS `<style>` 之前）输出 `<link rel="preload" as="image" href="..." ... fetchpriority="high">`（仅限唯一 LCP 主图，禁止给多图滥加）。
- **验收标准**：
  - 媒体探测返回有效宽高时，编译后的 `<img>` 准确带出正整数 `width`/`height`；无宽高数据时不输出畸形 `0`。
  - 设有首屏 `fetchpriority="high"` 的页面 `<head>` 最多仅生成 1 条对应的 `<link rel="preload" as="image">`。

---

## 4. 批 3 任务明细（编辑器交互与代码卫生）

### M8：画布与大纲树右键菜单现代化（Popover + ARIA + 防泄漏）（P1 / M）

- **问题描述**：
  1. 画布右键菜单（[editor_bridge.ts](../internal/module/workbench/inbound/http/scripts/editor_bridge.ts#L627-L781)）使用 `position: absolute; z-index: 99999;`，易受宿主或滚动容器上下文影响。
  2. 大纲树右键菜单（[nodes.ts](../pkg/builder/editor/src/js/editor/methods/nodes.ts#L245-L288)）和画布右键菜单均缺少 `role="menu"` / `role="menuitem"` 与完整键盘游标控制。
  3. [nodes.ts](../pkg/builder/editor/src/js/editor/methods/nodes.ts#L279-L287) 每次点击菜单项后只调用 `menu.remove()`，没有清理绑定在 `document` 上的 `closer` / `closer2`，反复打开菜单会累积幽灵监听函数。
- **涉及文件与修改点**：
  1. [internal/module/workbench/inbound/http/scripts/editor_bridge.ts](../internal/module/workbench/inbound/http/scripts/editor_bridge.ts#L627-L781) & [pkg/builder/editor/src/js/editor/methods/nodes.ts](../pkg/builder/editor/src/js/editor/methods/nodes.ts#L245-L288)：
     - 菜单根节点按特性检测启用 `popover="auto"` + `showPopover()`/`hidePopover()`（不支持时保留 `position: fixed` + 视口防溢出计算兜底），进入浏览器 Top Layer。
     - 根节点设 `role="menu"`，选项按钮设 `role="menuitem"`（`tabindex="-1"`），带子菜单项设 `aria-haspopup="menu"` 与 `aria-expanded`；打开时聚焦首个可用项。
     - 支持 `ArrowDown`/`ArrowUp` 菜单项移动、`Home`/`End` 跳首尾、`ArrowRight`/`ArrowLeft` 展开与收起子菜单、`Escape` 关闭并将焦点恢复到触发上下文。
     - 使用 `AbortController` 管理菜单打开期间的所有 `document` 全局监听，菜单关闭或重开时统一 `controller.abort()`，彻底消灭监听泄漏。
- **验收标准**：
  - 反复打开与通过点击选项/外部/Esc 关闭大纲树右键菜单 10 次后，`document` 上不残留多余监听器。
  - 纯键盘可完整操作所有一级与二级右键菜单项及 `Esc` 退出。

---

### M9：全仓前端 `innerHTML = ''` 与 `JSON.parse(JSON.stringify())` 批量现代替换（P2 / S）

- **问题描述**：静态扫描与人工核验共确认 **22 个源码文件共 44 处**用 `innerHTML = ''` 清空节点（触发 HTML 解析开销且不兼容 Trusted Types CSP），以及 **4 处**使用 `JSON.parse(JSON.stringify(...))` 深拷贝纯数据对象（而同仓 `geometry-inspector.ts` 已采用原生 `structuredClone`）。
- **精确整改清单（`el.innerHTML = ''` → `el.replaceChildren()`）**：
  - `pkg/view/ui/src/js/ui/`：
    - [ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts#L653)（1 处）
    - [mediafield.ts](../pkg/view/ui/src/js/ui/mediafield.ts#L276)（L276, L396, L440, L444 共 4 处）
    - [transfer_lines.ts](../pkg/view/ui/src/js/ui/transfer_lines.ts#L158)（1 处）
    - [select.ts](../pkg/view/ui/src/js/ui/select.ts#L183)（1 处）
    - [daterange.ts](../pkg/view/ui/src/js/ui/daterange.ts#L450)（1 处）
    - [attachment_pick.ts](../pkg/view/ui/src/js/ui/attachment_pick.ts#L39)（1 处）
    - [media-gallery.ts](../pkg/view/ui/src/js/ui/media-gallery.ts#L76)（1 处）
  - `pkg/builder/editor/src/js/editor/`：
    - [core.ts](../pkg/builder/editor/src/js/editor/core.ts#L563)（1 处）
    - [methods/canvas.ts](../pkg/builder/editor/src/js/editor/methods/canvas.ts#L328)（L328, L498 共 2 处）
    - [methods/controls/text.ts](../pkg/builder/editor/src/js/editor/methods/controls/text.ts#L377)（L377, L549, L550, L693 共 4 处）
    - [methods/controls/dynamic-binding.ts](../pkg/builder/editor/src/js/editor/methods/controls/dynamic-binding.ts#L139)（L139, L149, L164, L177, L192 共 5 处）
    - [methods/controls/gradient.ts](../pkg/builder/editor/src/js/editor/methods/controls/gradient.ts#L204)（1 处）
    - [methods/controls/spacing.ts](../pkg/builder/editor/src/js/editor/methods/controls/spacing.ts#L139)（L139, L301, L410 共 3 处）
    - [methods/controls/corners.ts](../pkg/builder/editor/src/js/editor/methods/controls/corners.ts#L71)（1 处）
    - [methods/inspector.ts](../pkg/builder/editor/src/js/editor/methods/inspector.ts#L631)（1 处）
  - `internal/templates/src/js/`：
    - [icons.ts](../internal/templates/src/js/icons.ts#L133)（L133, L157, L191 共 3 处）
    - [media-admin.ts](../internal/templates/src/js/media-admin.ts#L107)（L107, L189, L229, L326 共 4 处）
    - [editor-app/entity-switcher.ts](../internal/templates/src/js/editor-app/entity-switcher.ts#L72)（1 处）
    - [editor-app/methods/media.ts](../internal/templates/src/js/editor-app/methods/media.ts#L241)（L241, L296 共 2 处）
    - [media-lib.ts](../internal/templates/src/js/media-lib.ts#L65)（1 处）
    - [automation/index.ts](../internal/templates/src/js/automation/index.ts#L163)（L163, L168, L239, L460 共 4 处）
    - [template/index.ts](../internal/templates/src/js/template/index.ts#L113)（L113, L134, L169 共 3 处）
  > **注意**：[admin.ts](../internal/templates/src/js/admin.ts#L585) 命中的是注释文本，切勿误改；另外 [ai-trend.ts](../pkg/view/ui/src/js/ui/ai-trend.ts#L75) 的 `while (svg.firstChild) { svg.removeChild(svg.firstChild); }` 也可一并替换为 `svg.replaceChildren()`。
- **精确整改清单（`JSON.parse(JSON.stringify())` → `structuredClone()`）**：
  1. [pkg/builder/editor/src/js/editor/catalog.ts](../pkg/builder/editor/src/js/editor/catalog.ts#L39)
  2. [pkg/builder/editor/src/js/editor/core.ts](../pkg/builder/editor/src/js/editor/core.ts#L657)
  3. [pkg/builder/editor/src/js/editor/methods/controls/workflow.ts](../pkg/builder/editor/src/js/editor/methods/controls/workflow.ts#L107)
  4. [internal/templates/src/js/template/state.ts](../internal/templates/src/js/template/state.ts#L172)
  > **注意**：若 `v` 可能携带不可克隆字段或旧类型需确认，`structuredClone` 遇到 `undefined` 会安全返回 `undefined`；若原对象内偶然混入函数（理论不应存在，均为 JSON AST/Tree）需保留或清理掉无用函数引用再克隆。
- **验收标准**：
  - 上述列表重新用 `rg` 检查 `innerHTML\s*=\s*['"]['"]` 与 `JSON\.parse\(JSON\.stringify` 均归零。
  - 重新构建资产并通过编辑器相关单元测试与 JS `.test.cjs` 测试。

---

### M10：后台折叠高度动画、AI 输入框自增高渐进增强与静态页 Speculation Rules 开关（P2 / M）

- **问题描述**：
  1. [pkg/view/ui/assets/css/theme.css](../pkg/view/ui/assets/css/theme.css#L1308-L1322) 使用 `max-height: 0` ↔ `max-height: 6000px` 做 `.dash-range-note` / `.stat-grid` / `.grid-split` 折叠动画，当实际内容仅 `300px` 时会导致收起阶段出现明显延迟空等。
  2. [pkg/view/ui/src/js/ui/ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts#L62-L67) 每次输入都把高度置 `auto` 再读 `scrollHeight` 触发同步强制回流。
  3. **决策 2 已拍板**：纯静态输出站点已有 `@view-transition { navigation: auto; }`，**默认开启**同源 Speculation Rules 预取，并在主题设置中提供独立开关字段控制。
- **涉及文件与修改点**：
  1. [pkg/view/ui/assets/css/theme.css](../pkg/view/ui/assets/css/theme.css#L1308-L1322)：在 `@supports (interpolate-size: allow-keywords)` 中使用 `interpolate-size: allow-keywords; height: auto / 0;` 或采用稳定可靠的 CSS Grid `0fr -> 1fr` 方案替代 `6000px` 魔数估值。
  2. [pkg/view/ui/src/js/ui/ai-fab.ts](../pkg/view/ui/src/js/ui/ai-fab.ts#L62-L67) + 对应样式：为 `[data-ai-fab-input]` 添加 `field-sizing: content; max-height: 40dvh;`；JS 的 `autoGrow` 在 `CSS.supports && CSS.supports('field-sizing', 'content')` 时直接跳过强制回流测量。
  3. **主题配置与默认值（防 Go 零值陷阱）**：
     - 参照 [pkg/builder/theme_settings.go](../pkg/builder/theme_settings.go#L29-L39) 中 `ThemeImages.LazyLoad` 字符串开关模式，在 `ThemeMotion` 新增 `SpeculationRules string \`json:"speculationRules,omitempty"\``（允许值 `""` / `"on"` / `"off"`，零值或 `t == nil` 时**默认开启**，仅显式 `"off"` 时关闭），提供 `SpeculationRulesEnabled() bool` 并在 `ValidateThemeSettings` 登记白名单校验。
  4. **静态产物输出**：
     - 在 [pkg/builder/builder.go](../pkg/builder/builder.go) 与 [pkg/builder/document.jet](../pkg/builder/document.jet) 中，当**非预览态（`!PreviewReadOnly`）且 `SpeculationRulesEnabled()` 为真**时，输出保守策略的 `<script type="speculationrules">`：仅启用 `prefetch`（不默认 `prerender`，避免误触发副作用）、`eagerness: "moderate"`、匹配同源路径 `"/*"`，并显式排除 `/api/*`、`/admin/*`、带 `[download]` 或 `[data-no-prefetch]` 的链接。
  5. **主题设置表单与契约同步**：
     - 在 [internal/module/project/dto/theme_req.go](../internal/module/project/dto/theme_req.go) 增加 `MotionSpeculationRules string \`form:"motion.speculationRules"\``；
     - 在 [internal/module/project/service/theme_form.go](../internal/module/project/service/theme_form.go) 映射至 `ThemeMotion.SpeculationRules`；
     - 在 [internal/module/project/inbound/http/project_theme_settings_handle.go](../internal/module/project/inbound/http/project_theme_settings_handle.go) 新增独立开关/下拉项 `motion.speculationRules`（选项：开启（默认）/ 关闭，复用 `images.lazyLoad` 同款形态）；
     - 同步更新契约测试（[theme_settings_form_contract_test.go](../internal/module/project/inbound/http/theme_settings_form_contract_test.go)、[theme_settings_structure_form_test.go](../internal/module/project/inbound/http/theme_settings_structure_form_test.go)），并刷新 `write-contracts.json` 与 `contracts.generated.d.ts`。
- **验收标准**：
  - 主题未配置或默认状态下，静态发布页输出合法 JSON 的 `<script type="speculationrules">`，预览态（`PreviewReadOnly`）不输出；显式配置 `"off"` 时不输出。
  - 主题设置页 `motion.speculationRules` 表单字段可正常回显与保存，且通过 `write-contracts` 与项目模块测试。

---

## 5. 第三方交付与最终统一验收规范

### 5.1 必跑构建、测试与门禁命令（全部 `M1–M10` 完成后统一执行）
研发过程按 `M1 → M10` 连续推进，期间可按需只跑局部单测提速；**所有任务全部编码结束后**，在干净工作区统一执行一次完整验收并汇总贴出关键输出：

```bash
# 1. 前端 TS / CSS 重新构建与一致性校验（改前端源码必跑）
go run ./cmd/assetbuild && go run ./cmd/assetbuild -check

# 2. 全仓 Go 编译与静态检查
go build ./... && go vet ./...

# 3. 涉及包全量单元测试
go test ./pkg/builder/... ./internal/builder/... ./pkg/view/... ./internal/builder/publish/... ./internal/module/workbench/... ./internal/module/media/... ./internal/module/project/...

# 4. 架构与规范门禁全集（无库组）
bash scripts/check-all.sh
```

> 若本次改动涉及 `public/schema`（如 M4 新增 `sys_i18n` 词条），另须在测试库环境加跑 `bash scripts/check-all.sh --with-db` 或 `--db-only`。

### 5.2 统一浏览器实测清单（全部完成后一次核验）
1. **中文输入法测试**：使用拼音输入法（或 CDP `compositionstart` / `isComposing: true`）在下拉搜索框、表单 Tag 输入框、商品选择器搜索框、画布行内文本双击编辑中输入中文并按 `Enter` 选词，确认**均不**提前提交或切词。
2. **无障碍键盘流测试**：在生成静态页按 `Tab` 首个焦点应落入 Skip Link 并高对比可见；触发弹窗 / BottomSheet / Gallery / Video 灯箱后按 `Tab` 循环不逃逸到底层页面，按 `Esc` 关闭后焦点回到原按钮；画布/树右键菜单全键盘可游标导航。
3. **兼容与减弱动效仿真**：
   - 在 DevTools 中开启 `Emulate CSS media feature prefers-reduced-motion: reduce`，验证跨页转场、平滑滚动与组件动画均正确收敛。
   - 验证禁用 `animation-timeline` 支持条件下（或 Firefox）滚动叙事元素内容 `opacity` 可见不消失。

### 5.3 已拍板的正式决策（无需暂停询问）
为保障连续推进不阻塞，项目负责人已就全部选型完成拍板，按以下口径直接落地：

1. **决策 1（M7 历史媒体宽高）**：历史数据不用管（开发阶段可清空），不做历史资产迁移；仅透传探测到的有效宽高，无有效尺寸时跳过不输出 `width`/`height`。
2. **决策 2（M10 Speculation Rules）**：静态发布页**默认开启**保守 `prefetch`（`eagerness: "moderate"`，仅同源且排除 `/api/*`、`/admin/*`、下载与带 `[data-no-prefetch]` 链接），并在主题设置中增加独立开关字段 `motion.speculationRules`（默认开启，可切换 `"off"`）控制。
3. **兜底原则**：仅在发现代码实际情况与任务书冲突且无法按 [AGENTS.md](../AGENTS.md) 规则裁决时，才停止推进并反馈说明。
