# Motion Prompt 中文库融合可行性分析

> 状态：研究/分析文档，仅做结论与方案，不含产品代码改动。
> 分析日期：2026-11-29。
> 证据来源：`https://sadjjk.github.io/motion-prompt-zh/` 在线页面实读、`https://github.com/sadjjk/motion-prompt-zh` 仓库主页与 README 实读、本地 `/home/sky/project/go/wp` 源码与 `AGENTS.md` 实读。
> 约定：本文只引用 `AGENTS.md` 作为唯一规则源；不复制其判据、不派生第二份规范。

---

## 0. 本地项目实况与依赖方向（先于一切结论）

**本项目的正确依赖方向是：全局 UI 基座 → 可视化基础功能 → 具体组件/编辑器面板。** 可视化基础功能调用全局 UI，而不是反过来。这是用户明确纠正过的方向，下文所有方案都按此重排。

实读得到的事实：

| 层 | 真实位置 | 现在有什么 | 角色 |
|---|---|---|---|
| 全局 UI 基座 | `pkg/view/ui/`：`assets/css/ui.css`、`assets/css/theme.css`、`src/js/ui/*.ts` → `assets/js/ui/*.js`、`templates/partials/ui_scripts.html` | `--ui-*` token（`ui.css:487-552`）、`--sky-*` 别名与 `--motion-*` 时长（`theme.css:80-170`）、`WBUI.register` 控件体系、toast/busy/confirm/modal/drawer/hovercard、关键帧 `wb-ui-enter` 等 | **唯一来源**：动效 token、基础控件、交互反馈都先沉淀到这里 |
| 可视化基础功能 | `pkg/builder/core/groups.go:74-140`（`InteractionProps`：入场/滚动/悬浮/循环/按压及各白名单）、`core/keyframes/{builtin,animate}.css`（61 个 `sky-*` 词汇）、`core/effects.go`（surface/focus/glow/flow） | 把动效编译成目标 CSS 并按名下发关键帧（`KeyframeCSS`）；组件通过 `AdvancedProps.Interaction` 消费；编辑器 `methods/controls/misc.ts:679-711` 的 `interactionPanel` 是它的检查器面板 | **消费者**：调用全局层的 token/词汇语义，产出静态站点样式 |
| 可视化组件 | `pkg/builder/components/`（35 个 `core.Atom` 组件：按钮/卡片/进度条/计数器/倒计时/跑马灯/轮播等） | 组件 CSS 消费 `--sky-*` 变量（`theme.css` 注释明确：组件样式可与后台共用，无主题页面走兜底值）；产物侧用 `--sky-dur-*` 等 | 末端消费方，不定义全局 token |
| 编辑器壳 | `pkg/builder/editor/`：外壳 CSS `editor.css` 直接引用 `var(--ui-fs-*)`；JS 源 → `assets/js/editor/` 产物 | 已经直接调用全局 UI 的字号 token；动效面板目前是硬编码 select 列表 | 调用方：既用全局 UI，也驱动可视化 schema |

**构建期调用关系**：`pkg/builder/ui_script.go:20-67` 的 `uiBlocks`/`uiBaseClasses` 与 `ui_css_split.go:34-77` 的段表，把 `pkg/view/ui` 的 CSS/JS 按页面实际用到的能力**内联进静态产物**；`theme.css:80-90` 的注释写明 `--sky-*` 与后台主题一一对应、兜底值保证纯静态产物视觉一致。这就是“全局 UI → 可视化基础功能 → 产物”的实际通道。

**因此正确的研发顺序是**：

1. 先把 Motion Prompt 的提示词提炼成**全局 UI 基座能力**（token、词汇、基础控件、反馈形态），落在 `pkg/view/ui`。
2. 再让**可视化基础功能**（`core/groups.go` 的 interaction 词汇、`core/keyframes`、编辑器动效面板）去调用这些全局能力。
3. 最后具体到 35 个组件与页面模板只做选用，不重新定义效果。

---

## 0.1 结论先行

**能融合，而且值得融合，但只能融合“结构与词汇层”，不能融合“实现层”；最不该做的是把它的 622 个 Canvas 预览直接搬进后台或访客页面。**

具体结论：

1. **可提取的最大价值不是动画代码，而是它把动效拆成一套“专业名称 + 短描述 + 长描述 + 运动规格 + 示例 Prompt + 参考实现”的六字段结构。** 这套结构正好补齐本项目目前缺的一环：现有 `keyframes` 只有“名字 + CSS”，缺“什么时候用、运动规格是什么、如何交给 AI 生成/实现”的语言层。
2. **第一步必须落在全局 UI 基座（`pkg/view/ui`）**：把提示词里的运动规格（尺寸、周期、分段时刻、缓动、触发、循环）与名称—语义对照，先提炼成 `ui.css` 的 token/微动效和 `WBUI` 基础控件能力；**先全局，后可视化**。
3. **第二步才是可视化基础功能调用它**：`core/groups.go` 的 interaction 词汇、`core/keyframes` 的 61 个 `sky-*` 关键帧、编辑器 `interactionPanel` 的下拉项，改为引用全局层沉淀的语义与节奏，不另造第二套。
4. **操作反馈同理**：从提示词抽出的时间语法（点击 ~0.9s、展开 ~0.45–1.4s、逐字 ~0.18s/字、收回 ~3.3–3.95s）先成为全局 token 注释与 `WBUI` 反馈节奏，再供 toast/busy、编辑器右键菜单、拖拽落点复用。
5. **不能抄的部分**：第三方效果代码（即便 MIT）带着各自版权行、字体、纹理、WebGL/Canvas 2D 求解逻辑，与本项目的“Jet + 原生 JS、无动画库、确定性静态发布”方向冲突；案例帖与媒体不在 MIT 范围，更不能抄。
6. **推荐方式**：先抓全量提示词并按“全局 UI / 可视化基础 / 编辑器操作”三个归属分类，再按“全局 UI 基座 → 可视化基础功能 → 组件”顺序逐条落地；最后才评估编辑器里的“效果库面板”。
7. **风险提示**：`AGENTS.md` 明令“不为兼容保留旧形状”“前端 JS 是产物，改 `.ts` 后走 assetbuild”“token 兜底链与 hover 分桶有门禁”。融合必须顺着这些既有边界走，不另起第二套动效系统。

---

## 1. 对方项目拆解

### 1.1 它是什么

`motion-prompt-zh` 是 `showheyohtaki/motion-prompt` 的非官方简体中文版（后者作者 Shohei Ohtaki），中文本地化由 `rainman016/motion-prompt-zh` 起步，当前仓库由 `sadjjk` 维护，**MIT License**。仓库自述：**144 个可预览动效**，网站现网展示 **622 个效果**（README 的版本号与网站计数不同步，说明网站是滚动发布、README 是旧摘要；分析以现网 622 为准）。

产品定位一句话：**用专业名称向 AI 说清你要的动效**。它不是动画库，也不是组件库，而是一个“动效名称词典 + 可复制 Prompt + 参考实现”的检索工具，主消费者是 AI Agent。安装方式：

```
npx skills add sadjjk/motion-prompt-zh --skill motion-prompt-zh
```

安装后 AI 通过 Skill 读取效果库，在网页里挑选，点“发送给 AI”，把真实规格与参考代码带入实现。这个“**给 AI 用的视觉语言层**”是它最独特的设计。

### 1.2 分类体系

现网四大类、17 个小类（截图分类栏计数与 README 一致）：

| 大类 | 现网数量 | 小类 | 对本项目的适配度 |
|---|---:|---|---|
| #1 界面与网页 | 265 | 组件、页面、指针交互、反馈、文字与数据 | **最高**：直接对应后台/编辑器 UI 与操作反馈 |
| #2 动态图形 | 139 | 运动原理、文字动画、图形与物件、特效与转场 | 中：适合运营产物、演示模板、首屏，非控制面 |
| #3 剪辑与摄影 | 112 | 镜头与剪辑、景别与构图、光线与色彩、镜头效果与后期 | 低：主要服务视频/图片生成提示词，与 CMS 主链弱相关 |
| #4 审美风格 | 106 | 动画画风、艺术流派、工艺与纹样、东方传统 | 中低：可做模板主题/画风预设，不能进控制面基础 |

编号格式 `#大类-序号`，如 `#1-260`。同一主版本编号不变，新增顺着大类往后排——这点对本项目的“词汇表 ID 稳定性”有直接借鉴价值。

### 1.3 单个效果的数据结构（实读样本）

以 `#1-260 流体墨迹` 与 `#1-034 展开搜索框` 为例，每条效果有稳定字段：

| 字段 | 示例（#1-034） | 用途 |
|---|---|---|
| 编号 | `#1-034` | 稳定 ID，不随版本漂移 |
| 层级路径 | `界面与网页 / 组件 / 选择与输入` | 三维筛选 |
| 中文名 / 英文名 | 展开搜索框 / Expanding search | 专业名称，中英对照 |
| 画布尺寸 | `542 × 191 px` | 参考实现的绘制边界 |
| 周期 | `4.5 秒` | 循环时长 |
| 一句话解释 | 圆形放大镜按钮横向展开成搜索框 | 快速筛选 |
| 长描述 | 光标点圆形放大镜按钮…占位字出现后逐字输入… | 行为说明 |
| 示例 Prompt | 顶栏搜索做成展开搜索框：点放大镜后 0.45 秒向左展开输入框 | 交给 AI 的短指令 |
| 运动规格 | `44×44 圆形放大镜按钮，光标 0.9 秒点击。右缘固定，0.95–1.4 秒（easeInOut 3 次方）向左展开成 320×44 搜索框…` | **最有价值字段**：时间点、时长、缓动、几何、触发条件、循环衔接 |
| 参考代码 | Canvas 2D 预览实现，首行带版权行 | 可运行参考，非生产组件 |
| 版权/来源 | 每个代码包注明原作者与 License | 合规边界 |

`#1-260` 的规格还给出更硬的工程参数：网格 180 格、每步 1/30 秒、印章间隔 0.018、压力乘 0.8、10 次 Jacobi 迭代、最后 0.6 秒渐变衔接循环。**这说明它的“规格”不是形容词，而是可验证的运动参数**——这正是本项目动效词汇表目前缺失的部分。

### 1.4 技术形态

- 纯静态站：`index.html` + `found.html` + `api/v1` + `packs/*` + `assets/*` + `skills/motion-prompt-zh`。
- 预览实现是 **Canvas 2D 逐帧重画**（部分从 WebGL/shader 改写而来），每个效果固定在小画布里按周期回放，可暂停/上一个/下一个。
- 没有依赖前端框架，也没有通用运行时库——这点与本项目“原生 JS”的表面相似，但本质不同：它的 JS 是“效果演示载体”，本项目的 JS 是“控制面行为”。

### 1.5 许可证边界（必须遵守）

- 仓库主许可 **MIT © 2026 Shohei Ohtaki**；中文翻译与本地化另有署名，`sadjjk` 原创效果为 MIT © 2026 sadjjk。
- **使用参考代码时保留版权行**，每款代码首行（`e/<编号>.txt`）带署名，`Skill.get` 会一并取回。
- 多个包改写自第三方：WebGL Fluid Simulation（Pavel Dobryakov，MIT）、liquid-glass（Sam Asante）、Lucian UX/UI Prompt（Seokwoooo，MIT）、React Bits（David Haz）、Paper Shaders（Apache-2.0）、motionface/ui2v 等；部分只参考思路、未复制源码，仍保留署名。
- **案例帖子及其媒体归原作者所有，不在 MIT 内**；`THIRD-PARTY-NOTICES.md` 逐条列出。

> 结论：即使 MIT 允许使用代码，**直接复制效果代码也会把一堆异质版权行、Canvas 运行时和无关视觉带进本仓**。对本项目的正确姿势是“提取术语、规格表达法与分类法”，必要时参考其行为时间线**自行用 CSS/原生 JS 重写**，并在注释里写清“参考自 Motion Prompt #x-xxx”，不复制其代码文本。

---

## 2. 本项目现状（能力盘点）

### 2.1 前端形态

`AGENTS.md:19-21` 定义：Go 是后端，**Jet 模板 + HTML/JS 是前端**；`package.json` 只有 TypeScript 类型检查，无前端框架、无动画库。三套源→产物：

- 公共 UI 基座：`pkg/view/ui/src/js/ui/*.ts` → `pkg/view/ui/assets/js/ui/*.js`；`ui.css` / `theme.css` 是唯一 CSS 源。
- 后台/模板层：`internal/templates/src/js/**` → `internal/templates/static/js/**`。
- 编辑器内核：`pkg/builder/editor/src/js/editor/**` → `pkg/builder/editor/assets/js/editor/**`。

入口装配：公共控件加载清单 `pkg/view/ui/templates/partials/ui_scripts.html`；构建期按能力裁剪 `pkg/builder/ui_script.go`；工作台外壳 `internal/templates/workbench/layout.html`。

### 2.2 已有的全局效果基础

| 层 | 现状 | 位置 |
|---|---|---|
| 样式 token | `--ui-sp-*`、`--ui-r-*`、`--ui-shadow-*`、`--ui-fs-*`、`--ui-duration-fast/base`、`--ui-ease-out/spring`、`--ui-motion-fast/base`、`--ui-tr-fast/base` | `pkg/view/ui/assets/css/ui.css:487-552` |
| 主题真值 | 亮/暗 `--c-*`、`--sky-*`、`--motion-unit/fast/normal/slow` | `theme.css:8-170` |
| UI 微动效 | `wb-ui-enter`、`wb-busy-spin`、`hx-progress-slide` + 大量 transition | `ui.css:341,461-466,1436-1439` |
| 控件注册 | `WBUI.register` + MutationObserver 重扫，不依赖 htmx 事件 | `src/js/ui/index.ts:18-94`、`_util.ts:45` |
| 产物组件动效词汇 | 63 个 `sky-*` 关键帧，`KeyframeCSS(names)` 按名下发；入场名含 `in`、循环名 `sky-loop-*` | `pkg/builder/core/keyframes/builtin.css`、`animate.css`、`keyframes_query.go:9-36` |
| 缓动词表 | spring/soft/bouncy、circ-out/back-out/quint-in-out 等 | `core/effects.go`、`core/groups.go:128-131` |
| 无障碍降级 | 时长压到 0.01ms 而非 `animation:none`；hover 必须包 `@media (hover: hover)` | `editor-a11y.css:76-156`、`ui.css` 局部 |

### 2.3 已有的操作反馈基础

- 选择/右键：`showNodeMenu` 单例，含 disabled、is-danger、视口边界收拢、点击外部关闭（`nodes.ts:239-291`）。
- 状态/提示：`saveState`（saved/dirty/error）、`notice`、`setNotice`（6 秒自动消失）、`statusText`（`editor/index.ts:60-103`）。
- 忙碌/进度：`WBUI.busy`（aria-busy + Promise 收尾）、`hx-progress`（全局 `[data-hx-progress]`，引用计数）。
- 拖拽落点：`data-drop-placement` + `.is-drop-target/before/after/inside`（`tree.ts:120-135`）。
- 模态/轻提示：`confirm.js`（原生 dialog + 焦点陷阱）、`modal.js`、`toast.js`（info/success/error，role=status/alert，同屏最多 4）、`hovercard.js`。

### 2.4 门禁与边界（融合时的硬约束）

- `ui.css` 的 token 兜底链、`--sky-*` 别名、hover 分桶、动效降级均有定向测试：`internal/templates/ui_css_test.go`、`ui_token_fallback_test.go`、`ui_css_split_test.go`、`frontend_native_abilities_test.go:41-60`。
- 新增 CSS 段必须同步 `pkg/builder/ui_css_split.go:34-77` 的 `uiCSSSections()` 段表，否则构建期切分丢样式。
- 新增 JS 控件必须：`WBUI.register` + 补 `globals.d.ts` + 补 `ui_scripts.html` + 同步产物 JS；需要构建期内联的还要登记 `pkg/builder/ui_script.go:45-67`。
- `keyframes_vocab_boundary_test.go:23-35` 盯着 61 个词汇与命名边界；组件私有 keyframes 不得撞 `sky-*` 名。
- 前端 JS 是产物：改 `src/js/*.ts` 后跑 assetbuild，不手改 `static/js`（项目记忆 `edit-ts-not-generated-js`）。
- 工作台 CSS 顺序（theme.min → ui.min → trix → rich-editor → editor → editor-a11y）不可动，`editor-a11y.css` 最后覆盖。

---

## 3. 能否融合：逐类判定

判定尺度：**语义可借鉴 / 结构可提取 / 代码可重写 / 代码可照搬**（最后一档本文一律不建议）。

| 对方内容 | 语义可借鉴 | 结构可提取 | 代码可重写 | 建议动作 |
|---|:---:|:---:|:---:|---|
| 六字段条目结构 | ✅ | ✅ | — | **提取**：作为本项目动效词汇表的条目模式 |
| 编号 + 大类/分类/小类三维筛选 | ✅ | ✅ | — | **提取**：`sky-*` 词汇表加稳定 ID 与层级标签 |
| 运动规格（时刻/时长/缓动/几何/触发/循环） | ✅ | ✅ | — | **重点提取**：补进 `keyframes/builtin.css` 注释与 token 说明 |
| 界面与网页 · 组件（展开搜索框、胶囊按钮组等） | ✅ | ✅ | ✅ | **重写**：少量高价值微动效进 `ui.css` / `WBUI` |
| 界面与网页 · 反馈（表情回应、配色重排、分段进度） | ✅ | ✅ | ✅ | **重写**：补 toast / busy / 状态反馈的节奏与形态 |
| 界面与网页 · 文字与数据（上下文量条、动态数字） | ✅ | ✅ | ✅ | **重写**：数据展示反馈，注意 WCAG 与取词边界 |
| 页面背景类（流体墨迹、颗粒渐变、烟雾光环） | ✅ | ⚠️ | ❌ | **只借鉴视觉语言**：不进控制面；访客端如需用，走发布产物与性能预算 |
| 指针交互 / 悬停 / 光标 | ✅ | ⚠️ | ⚠️ | 只在 `@media (hover: hover)` 内做轻量 CSS；不引 JS 跟随 |
| 动态图形 / 剪辑与摄影 / 审美风格 | ⚠️ | ⚠️ | ❌ | 不进全局基础；仅在模板/运营内容侧按需使用 |
| Canvas/WebGL 预览代码 | ❌ | ❌ | ❌ | **不复制**：版权行 + 运行时 + 性能三重负担 |
| 社区案例与媒体 | ❌ | ❌ | ❌ | 不复制（不在 MIT 内） |
| Skill 的“挑效果→发给 AI”交互范式 | ✅ | ✅ | — | 可借鉴为编辑器内“动效选择器”的交互模型（远期） |

**一句话判定**：融合的是“语言层与节奏层”，不是“渲染层”。

---

## 4. 提取清单：对我项目真正有用的东西

### 4.0 全量提示词数据集（抓取方式与字段）

已确认站点公开静态 API，可完整抓取 622 条：

- `assets/catalog.js` → `window.MP_CATALOG.elements`：622 条索引，字段 `id / group / section / category / pack / name{zh-Hans,en,ja} / meaning{...} / summary{...} / tags / added / width / height / cycle`。
- `api/v1/d/<id>.json`：每条的 `ask{zh-Hans,en,ja}`（**提示词**）、`spec{zh-Hans,en,ja}`（**运动规格数组**）、`use{...}`（使用场景）。三个语种齐全。
- 配套但**不抓**的：`api/v1/zh-Hans/e/<id>.txt`（参考代码，含第三方版权行）、`packs/*/pack.js`（Canvas 演示实现）。

**抓取方式**：用 Node `fetch` 并发 12、每条重试 3 次，结果按 ID 落盘再汇总；只访问公开静态文件，不触碰登录/受限内容。抓取产物为分析输入，是否入库由用户决定。

**逐条研发判定规则**（抓完后按此给每条提示词定归属）：

| 判定 | 条件 | 落点（按依赖方向） |
|---|---|---|
| 采纳为全局 UI 能力 | 形态小、纯 CSS/原生 JS 可表达、与 `wb-btn`/`form-input`/toast/busy 同族、无需字体纹理素材 | 第一层 `pkg/view/ui`（token / 微动效 / `WBUI` 控件） |
| 采纳为可视化基础词汇 | 能表达成触发+时刻+时长+缓动+几何+循环的术语，且不与现有 61 个 `sky-*` 撞名 | 第二层 `core/groups.go` 白名单 + `core/keyframes` 规格注释 + 编辑器 `interactionPanel` |
| 仅记录不实施 | 需要 WebGL/Canvas/粒子/3D/外部素材，或属于剪辑摄影/审美风格大类 | 只进词汇规格文档，不进产物 |
| 明确放弃 | 触屏无 hover 等价形态、无法无障碍降级、或会破坏确定性构建 | 记录原因，不实施 |

判定顺序严格按“全局 UI → 可视化基础 → 组件”走：一条效果即使可视化侧很想要，只要全局层没有对应 token/控件支撑，就先补全局层。

### 4.1 直接可用（零运行时风险）

1. **条目结构模板**：`ID / 层级路径 / 中英名 / 一句话解释 / 长描述 / 运动规格 / 示例 Prompt / 参考实现`。
   - 落点：`pkg/builder/core/keyframes/` 旁的词汇文档或 `builtin.css` 段注释；**不改产物 CSS 语义**，只补可读元数据。
2. **运动规格写法**：把每个关键帧补成“触发 → 时刻 → 时长 → 缓动 → 几何 → 循环/收尾”的规格句。
   - 例：`sky-fade-in-up`：进入视口/挂载 → 0ms opacity 0 translateY(16px) → 240ms ease-out 归位 → 不循环。
   - 价值：AI 生成组件动画、人工 review、无障碍降级都有同一份可核对依据。
3. **稳定编号思维**：`AGENTS.md` 不要求编号，但“同一主版本内编号不变”适合词汇表——新增词汇追加，不重命名已发布名（现有 `sky-fade-*` 别名历史说明为什么改名代价高）。
4. **四维节奏基线**：从样本抽出常用节奏档：
   - 点击确认 ~0.3–0.9s（对应现有 `--ui-duration-fast: 120ms` 偏快，交互反馈可另设 `base` 档）
   - 展开/收起 ~0.45–1.4s
   - 逐字输入 ~0.18s/字
   - 状态收回 ~3.3–3.95s（与现有 notice 6 秒自动消失同属“状态生命周期”）
   - 落点：作为 token 注释与 `WBUI` 反馈统一节奏的参考，不照抄具体数值到样式。

### 4.2 重写可用（受控范围）

**判定标准修正（2026-11-29）**：本项目的可视化构建器产出的是**访客看到的网站页面**，不是后台管理界面（见 `goal-and-requirements.md`：运营方用可视化构建器编排页面，发布后静态文件对外服务）。因此**不能以“后台用不上”筛掉组件**——Dock 放大菜单、弧面画廊、3D 轮播这类视觉组件恰恰是建站交付方最需要的。唯一有效的排除理由是：需要 WebGL/Canvas 实时计算、需要外部素材，或无法在静态产物中确定性复现。

按“访客页面价值 / 实现成本 / 复用度”重排（均以对方编号为锚，**按行为说明自行重写，不取代码**）：

| 优先级 | 条目 | 编号 | 说明 |
|---|---|---|---|
| P1 高视觉冲击 | Dock 放大菜单 | #1-049 | 光标邻近放大并推开邻居，纯 CSS/JS 可做 |
| P1 | 弧面画廊 | #1-226 | 卡片沿圆弧排布并弯折，适合作品集/产品展示 |
| P1 | 流动菜单 | #1-227 | 大字导航行色带滑入 + 横向滚动 |
| P1 | 液体晃荡滑块 | #1-250 | 填充滞后与回摆，适合价格/音量选择 |
| P1 | 磁力选项 | #1-243 | 蜂窝排列 + 选中放大推挤 |
| P2 常用交互 | 开关 / 分段控制器 / 数字步进器 | #1-021/022/025 | 表单与筛选基础件 |
| P2 | 区间滑块 / 筛选标签 / 标签输入 | #1-024/023/039 | 商品筛选常用 |
| P2 | 分页器 / 前后对比滑块 / 拖拽排序 | #1-026/027/028 | 列表与展示常用 |
| P2 | 滑动删除 / 输入框浮动标签 / 勾选框打勾 | #1-035/033/038 | 细节质感 |
| P2 | 价格方案切换 / 下拉刷新 / 骨架屏 / 空状态 | #1-031/057/051/053 | 电商与内容页常用 |
| P3 导航 | 汉堡菜单 / 大型下拉菜单 / 侧栏收合 / 树状菜单 | #1-043/045/048/050 | 站点导航形态 |
| P3 特殊形态 | 弧形输入框 / 头像叠入选择 / 等面积画幅切换 / 币种兑换翻转 | #1-224/244/245/242 | 特定场景，成本较高 |
| P3 | 叠放提示展开 / 灵动岛展开 / 通知铃铛开关 | #1-236/238/042 | 反馈类形态 |
| P4 缓做 | 彗尾旋钮 / 波浪尾迹滑块 / 水滴单选 | #1-040/041/032 | 视觉亮点但复用度低 |

**仍然排除**：流体模拟、WebGL/Canvas 实时粒子（#1-260 流体墨迹等）、3D 全息卡、需要字体/纹理素材的画风类。原因只有一个——静态产物无法确定性复现或引入不可控运行时，不是"用不上"。

### 4.3 远期可借鉴（需单独立项）

- **编辑器内“动效选择器”**：借鉴 Skill 的“筛选 → 选效果 → 把规格交给 AI/实现”流程，做成编辑器里的动效面板。但必须先回答：它服务谁（开发者排版还是运营可视化）、数据从哪来（本地词汇表还是远程库）、是否进入发布产物。按 `AGENTS.md`，这三问没答案不能动工。
- **访客端页面动效预设**：只有在“性能预算按受众分档”（项目记忆 `perf-by-audience`）框架下才评估，且必须走静态产物、确定性构建。

---

## 5. 按依赖方向排的三层融合方案

**顺序不可颠倒**：先全局 UI 基座，再可视化基础功能，最后组件选用。

### 5.1 第一层：全局 UI 基座（`pkg/view/ui`）——先把提示词沉淀成能力

**目标**：把 Motion Prompt 提示词里“名称 / 运动规格 / 时间语法 / 形态语义”提炼成**全局唯一**的 token、微动效与基础控件，供上层调用。

- **token 与节奏**：在 `ui.css:487-552` 既有 token 段补节奏档位的语义注释（如点击 ~0.3–0.9s、展开 ~0.45–1.4s、逐字 ~0.18s/字、状态收回 ~3.3–3.95s）；若现有 `--ui-duration-fast/base`、`--ui-ease-out/spring` 够用就**不新增 token**，只补注释与词汇映射。`theme.css:80-170` 已有 `--motion-*` 与 `--sky-*` 别名层，可视化侧直接沿用。
- **全局微动效 / 控件**：从 4.2 候选里选 2–3 个做成全局能力，优先“分段进度”和“展开搜索框”——它们形态小、可完全 CSS 化、与 `wb-btn`/`form-input` 同族。若需要 JS 行为，源在 `src/js/ui/<新控件>.ts`，走 `WBUI.register` + `globals.d.ts` + `ui_scripts.html` + 产物 JS 同步；若需要构建期内联，登记 `ui_script.go` 的 `uiBlocks`。
- **操作反馈节奏**：toast（6s）、busy、confirm、hovercard 的时长/曲线统一引用 `ui.css` token 注释里的节奏档，不重写组件。
- **词汇规格文档**：把每条被采纳的提示词按“ID / 名称 / 触发 / 时刻 / 时长 / 缓动 / 几何 / 循环 / 降级 / 对应 token 或控件”记成全局动效词汇表（先文档化，不进产物）。

**验证**：`ui_css_test.go` / `ui_token_fallback_test.go` / `ui_css_split_test.go` / `frontend_native_abilities_test.go` 绿；hover 全在 `@media (hover: hover)`；`prefers-reduced-motion` 降级保留状态反馈；新 CSS 段同步 `ui_css_split.go` 段表。

### 5.2 第二层：可视化基础功能（`pkg/builder/core`）——调用全局能力

**目标**：让 `InteractionProps` 与关键帧词汇**引用**第一层沉淀的语义与节奏，而不是各写一套。

- `core/groups.go:74-140` 的 `InteractionProps`（入场/滚动/悬浮/循环/按压）与白名单，逐项对照全局词汇表：已有对应能力的，把 `entranceDurationCSS`、hover/loop 时长改为引用 `--ui-*` / `--motion-*` 的语义档；没有对应的新语义（expand/collapse、stagger、typewriter 等），**先在第一层有 token/控件支撑后**才加入白名单。
- `core/keyframes/{builtin,animate}.css` 的 61 个 `sky-*` 词汇，补一份结构化规格注释（触发→时刻→时长→缓动→几何→循环）；不改关键帧名与数量，`keyframes_vocab_boundary_test.go:23-35` 仍绿。
- `core/effects.go` 的 surface/focus/glow/flow 能力若与全局控件形态重合，优先复用全局实现思路，不新增重复 CSS。
- 编辑器 `src/js/editor/methods/controls/misc.ts:679-711` 的 `interactionPanel`：下拉项名称与语义对齐全局词汇表；它仍是硬编码 select 列表，新增项须同步 `groups.go` 白名单与 `check-frontend-naming.sh`。

**验证**：`go test ./pkg/builder/core/...` 相关包绿；确定性构建输出字节不变；`editor` 侧动效项与 CLI 白名单一致；`reveal_test.go`、`reduced_motion_test.go` 绿。

### 5.3 第三层：具体组件与编辑器壳——只做选用

- 35 个 `core.Atom` 组件只在各自 `Props` 里设置 `advanced.interaction`，不重新定义 keyframes 或 token；组件 CSS 继续消费 `--sky-*` 变量（`theme.css` 已保证有主题/无主题视觉一致）。
- 编辑器外壳 `editor.css` 已直接引用 `var(--ui-fs-*)`，继续保持：外壳样式调用全局 UI，动效面板只呈现第二层提供的词汇。
- 编辑器 `showNodeMenu`（`nodes.ts:239-291`）、拖拽落点（`.is-drop-target/before/after/inside`）等壳内交互，只引用第一层节奏 token；不改事件与几何逻辑。

**验证**：编辑器相关定向测试绿；`editor-a11y.css` 最后覆盖；键盘路径（焦点、Esc、Enter）不受动效影响。

---

## 6. 实施路线（按全局 → 可视化的顺序分批）

| 批次 | 内容 | 触及文件（预期） | 验收 |
|---|---|---|---|
| P0 抓提示词 + 分类 | 下载全量提示词，按“全局 UI / 可视化基础 / 编辑器操作”三归属分类成表 | `docs/` 内数据/清单（如需） | 每条提示词有归属与采纳判定 |
| P1 全局 UI 基座原型 | 分段进度 + 展开搜索框（CSS 优先）+ 节奏 token 注释 | `pkg/view/ui/assets/css/ui.css`、`ui_css_split.go`、`ui_scripts.html`（如需控件） | CSS 门禁绿 + 浏览器目视 |
| P2 可视化基础接入 | `core/groups.go` 白名单、`keyframes` 规格注释、编辑器动效面板对齐 | `pkg/builder/core/*`、`pkg/builder/editor/src/js/editor/methods/controls/misc.ts` | core 定向测试 + 构建产物字节不变 |
| P3 操作反馈节奏统一 | toast/busy/notice 时长与曲线对齐全局 token | `src/js/ui/toast.ts`、`busy.ts`、编辑器 notice（仅时长来源） | 定向测试 + 键盘/降级验证 |
| P4 编辑器效果库面板（可选） | 本地词汇数据 + 筛选面板，只展示名称/规格/Prompt | `pkg/builder/editor/` 与模板层 | 单独立项、单独验收 |

每批都按 `AGENTS.md` 流程：层归属表 → 一次改完 → 统一改测试 → 定向验证 → 中文提交。

---

## 7. 风险与反模式

1. **把演示代码当生产组件**：对方代码是固定画布、固定周期的演示；本项目控件要响应真实数据、焦点、语言、主题、无障碍——直接搬会全盘失配。
2. **引入动画库**：项目无 GSAP/Framer 是有意为之；加库会破坏“原生 JS + 确定性构建 + 无额外运行时”的基线。
3. **版权行丢失**：若真的使用其代码（不建议），必须保留首行版权；案例帖媒体绝不可用。
4. **第二套 token/词汇**：在 `ui.css` 之外另建动效变量文件、或在 `sky-*` 之外另建 `mp-*` 前缀，会撞门禁并制造双真值。
5. **动效越过性能预算**：后台/编辑器优先体验，访客产物才追求极致性能（项目记忆 `perf-by-audience`）；页面级 Canvas/WebGL 背景不要进控制面，也不要默认进访客产物。
6. **取词越界**：动效名称是中英专业术语，不是界面词条；若要做界面文案，按 `AGENTS.md` 走 Jet 全局 `t`/`tf`，不在 JS 里拼成品句。
7. **无障碍退化**：`animation:none` 会丢状态反馈；按现有做法把时长压到 0.01ms，保留状态可见性。

---

## 8. 最终判定

| 问题 | 判定 |
|---|---|
| 能不能“抄”进项目？ | **不能照搬代码**；可提取术语、规格表达法与分类法 |
| 能不能融入“全局效果基础”？ | **能**：补动效词汇的规格层，不改产物语义 |
| 能不能融入“UI 基础”？ | **能，但限 2–3 个轻量候选**：CSS 化、token 化、可降级 |
| 能不能融入“操作基础”？ | **能**：统一节奏与曲线来源，复用现有反馈组件 |
| 是否值得投入？ | **值得**：成本主要在文档与少量 CSS，收益是动效语言统一与 AI 协作接口 |
| 最大前提 | 不破坏 `AGENTS.md` 的层边界、门禁与“无新运行时”基线 |

---

## 参考链接

- 在线效果库：https://sadjjk.github.io/motion-prompt-zh/
- 开源仓库：https://github.com/sadjjk/motion-prompt-zh
- 原项目：https://github.com/showheyohtaki/motion-prompt
- 中文来源：https://github.com/rainman016/motion-prompt-zh

（本文所有外部结论均来自上述页面实读；本地结论均来自本仓源码与 `AGENTS.md` 实读。）
