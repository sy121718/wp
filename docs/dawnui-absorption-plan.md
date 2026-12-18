# DawnUI 借鉴重写与全量吸收规划

> 状态：规划文档（指导 5 批实施；本文引用 [AGENTS.md](../AGENTS.md) 作为唯一架构判据，不复制其规则）。  
> 分析基线：`/home/sky/下载/dawnui-main.zip`（8 个合集共 205 个条目，实读提取）。  
> 配套参考：[motion-prompt-fusion-analysis.md](motion-prompt-fusion-analysis.md)、[frontend-typescript.md](frontend-typescript.md)、[ui-components.md](ui-components.md)。

---

## 1. 合规边界与路线原则

1. **版权与重写红线**：`dawnui-main.zip` 内 `LICENSE.md` 为 **PolyForm Noncommercial License 1.0.0**（非商用许可，仅 `set-12` 流体玻璃附带 Apache-2.0、`set-04` 注明参考 MIT 的 SVG Spinners）。因此本仓**严禁复制粘贴原源码或原样式文件**，只借鉴其物理数学模型、状态机设计、边界防 bug 经验与交互手感，全部按 `go_wp` 规范用严格 TypeScript 与主题令牌体系独立重写。
2. **单向依赖路线（不可逆流）**：

```text
1. 基础 UI 底座（pkg/view/ui）—— 唯一底层源
   ├── pkg/view/ui/src/js/ui/*.ts       （经典脚本 IIFE、WBUI.* 原语与控件、严格 TS）
   ├── pkg/view/ui/assets/css/ui.css    （--ui-* / --sky-* 令牌与兜底链）
   └── pkg/view/ui/assets/css/theme.css （后台亮暗主题映射）
          │
          ▼
2. Jet 组件层（pkg/view/ui/templates & pkg/view/engine）
   ├── admin/partials/*.html + <x-...> 声明式标签（后台高频控件）
   └── ui/*.jet（纯控件片，不带后台表单壳）
          │
          ├──────────────────────────────┬──────────────────────────────┐
          ▼                              ▼                              ▼
3a. 后台直接消费                 3b. 编辑器检查器消费           3c. 可视化画布消费
    internal/templates/admin/        pkg/builder/editor/            pkg/builder/core + components/*
    WBUI + HTMX 4 写基座            高阶数值/滑块/比例锁控件         按需经 ui_script.go / ui_css_split.go 内联
```

3. **工程约束**：
   - `pkg/view/ui/src/js/ui/*.ts` 保持经典脚本 IIFE 形态（不写 ESM `import`/`export`），确保后台单 bundle 打包与访客静态产物按需内联两条出口同源复用。
   - 不直接使用 `htmx.*`（由 `MutationObserver` + `WBUI.scan` + `WBUI.mount` 对称生命周期驱动）。
   - 全仓严格 `tsc`（`go tool tsgo -p tsconfig.json --noEmit`），禁止 `any` / `as any` / `@ts-nocheck`。
   - 所有交互与动效必须遵守 `prefers-reduced-motion` 直达终态、`@media (hover: hover)` 隔离悬停态、Pointer Capture 防拖出失焦、帧率无关物理步进与 DOM 卸载自动 `AbortController` 停帧。

---

## 2. 四大核心 TS 底座原语与防 Bug 守则

205 个组件看似庞杂，但拆解到底层，90% 的“活人感”集中在 4 组通用底座原语（全部沉淀在 `pkg/view/ui/src/js/ui/`）：

### 2.1 阻尼弹簧求解器（`WBUI.spring`，对应 `spring.ts`）
- **核心模型**：UIKit / SwiftUI 口径的 `response`（响应周期，秒）与 `damping`（阻尼比），内部转为角频率 $\omega = 2\pi / \text{response}$、刚度 $k = \omega^2$、阻尼系数 $c = 2 \zeta \omega$。
- **防 bug 要点**：
  1. **打断继承速度**：`to(target, velocity?)` 随时改变目标时保留当前位置与速度，杜绝快速连续切换时瞬移回零或速度清零的顿挫感。
  2. **240Hz 固定子步进**：将单帧 `dt` 按 `Math.ceil(dt * 240)` 切分，确保 60Hz、120Hz、144Hz 屏幕物理轨线完全一致。
  3. **异常 `dt` 钳制**：单帧 `dt` 上限截断在 `0.064s`，防止浏览器切后台切回或主线程短暂卡顿后弹簧数值发散成 `NaN`/`Infinity`。
  4. **声明周期与降级**：`animate()` 支持 `AbortSignal`，DOM 被 HTMX 或抽屉移除时自动 `cancelAnimationFrame`；`prefers-reduced-motion: reduce` 或无 rAF 环境直接 `jump(target)` 到达终态。

### 2.2 领跑/拖尾滑块原语（`WBUI.motion.stretch`，对应 `spring.ts` + `segmented.ts`）
- **核心思路**：胶囊/下划线从 A 滑到 B 时，计算方向与位移，写入 `--<prefix>-x`、`--<prefix>-w`、`--<prefix>-dir`，结合 CSS 弹簧曲线呈现“前缘先冲、后缘弹跟”的弹性流动感。
- **防 bug 要点**：`offsetWidth === 0`（隐藏在折叠面板或未打开抽屉中）时**不置 ready 标记**，保留静态选中兜底样式；挂载 `ResizeObserver` 同步字体加载与窗口变化后的几何尺寸，杜绝滑块错位。

### 2.3 按住确认回卷 & 安全三角 & 意图计时器（`WBUI.motion.holdConfirm` / `inTriangle` / `createIntent`）
- **按住确认 + 弹簧回卷（`holdConfirm`）**：按住期间 `0 → 1` 线性/擒纵充能；未满松手、失焦或 `pointercancel` 时用 `WBUI.spring.animate` 物理弹回 `0`，避免误触危险删除；键盘 `Space`/`Enter`（屏蔽 `repeat`）完全等价，无 JS 时退化为普通点击/确认框。
- **安全三角（`inTriangle`）**：二维向量叉积同号判定，支持顺/逆时针点序与零面积退化保护，防止用户从主菜单斜划向子菜单途中误关菜单。
- **意图计时器（`createIntent`）**：统一 `enterDelay` / `leaveDelay` 与 `AbortSignal` 回收，让 Tooltip 与 HoverCard 在鼠标高速掠过时不乱闪、悬停移入面板时不闪烁关闭。

### 2.4 节拍器与字符/数字滚动器（批 3–5 复用扩展）
- **错峰节拍器**：基于固定 `staggerMs` 与 `IntersectionObserver` 视口激活，控制多元素依次弹入/波浪跳动，支持中途打断反向退场。
- **里程表数字 & 解码文本**：逐位带弹簧或等幅滚动的 `Odometer` 数字，以及带随机字符锁定节奏的 `Scramble` 文本，统一守卫 `prefers-reduced-motion`（直接展示终值文本，不影响读屏与 SEO）。

### 2.5 基础 UI 10 大交互形态速查目录（逻辑分类 · 物理扁平不变）

> 为了不破坏 `pkg/builder/ui_script.go` 按 `/static/js/ui/<name>.js` 裁剪内联的静态产物路径，**源码与生成资产保持扁平文件布局不动**；日常开发与调用统一按以下 10 大交互形态检索复用：

| 分类 | `pkg/view/ui` 核心控件 / 原语 | 纯净 Jet 原子（`ui/*.jet`）与 `<x-...>` 调用 | 落地状态 |
|---|---|---|---|
| **1. 按钮与操作** | `busy.ts`、`copy.ts`、`spring.ts`（`holdConfirm`）、`split_button.ts` | `ui/hold_button.jet`（`<x-hold-btn>`）、`ui/split_button.jet`（`<x-split-btn>`）、`[data-copy]` | **已全落（批 1 + 批 3）** |
| **2. 开关与勾选** | `segmented.ts`、`check_count.ts`、`swipe_check.ts`、`guarded_switch.ts`、`toggle_target.ts`、`showif.ts` | `ui/segmented.jet`（`<x-segmented>`）、`ui/checkbox.jet`、`ui/guarded_switch.jet`（`<x-guarded-switch>`）、`[data-wb-opt-switch]`、`[data-selectable]` | **已全落（批 1 + 批 3）** |
| **3. 滑块与旋钮** | `scrub.ts`（拖拽+步进+算式）、`vernier.ts`（游标精细+倾斜气泡）、`push_range.ts`（推挤双滑块）、`aspect_lock.ts`（比例锁） | `ui/stepper.jet`（`<x-stepper>`）、`ui/vernier_range.jet`（`<x-vernier>`）、`ui/push_range.jet`（`<x-push-range>`）、`ui/aspect_lock.jet`（`<x-aspect-lock>`） | **已全落（批 2 + B 波）** |
| **4. 输入与表单** | `select.ts`、`daterange.ts`、`colorfield.ts`、`iconfield.ts`、`form-a11y.ts`、`reset_dot.ts`、`count_ring.ts`、`inline_edit.ts`、`token_search.ts`（胶囊+幽灵补全）、`privacy_mask.ts`（拖放+脱敏）、`password-toggle.ts` | `ui/select.jet`、`ui/textarea.jet`、`ui/reset_dot.jet`（`<x-reset-dot>`）、`ui/count_ring.jet`（`<x-count-ring>`）、`ui/inline_edit.jet`（`<x-inline-edit>`）、`ui/token_search.jet`（`<x-token-search>`） | **已全落（批 2/3 + B 波）** |
| **5. 菜单与导航** | `tabs.ts`、`dropdown.ts`、`spring.ts`（`inTriangle`）、`hovercard.ts`、`shortcuts.ts`（长按键帽提示）、`priority_toolbar.ts`（溢出菜单） | `tabs_shell`、`dropdown_menu_shell`、`admin-command-palette`、`[data-wb-priority-bar]` | **已全落（批 1/3 + B 波）** |
| **6. 卡片与列表** | `auto_filter.ts`、`tree-table.ts`、`hovercard.ts`、`inline_edit.ts`（可撤销移除标签） | `<x-list-card>`、`<x-table>`、`<x-card>`、`ui/dismiss_chip.jet`（`<x-dismiss-chip>`） | **已全落（批 3）** |
| **7. 加载与进度** | `htmx-progress.ts`、`sse_zone.ts`、`requires_js.ts`、`micro_charts.ts`（扫描状态环） | `skeleton.html`、`[data-sse-zone]`、`ui/scan_ring.jet`（`<x-scan-ring>`） | **已全落（C 波）** |
| **8. 状态与反馈** | `toast.ts`、`modal.ts`、`drawer.ts`、`confirm.ts`、`spring.ts`（`createIntent`）、`themetoggle.ts`、`dirty_guard.ts`、`micro_charts.ts`（实时任务计数） | `<x-drawer>`、`<x-modal>`、`badge`、`alert_shell`、`.wb-toast`、`[data-wb-live-tasks]` | **已全落（批 1 + B/C 波）** |
| **9. 文字与数字** | `scrub.ts`（单位换算与算式求值）、`reset_dot.ts`、`privacy_mask.ts`（脱敏眼） | `ui/private_value.jet`（`<x-private-val>`）+ 画布组件 `counter`（里程表）、`scramble`（解码）、`matrixdigits`（点阵） | **已全落（批 2/4/5 + B/D 波）** |
| **10. 图表与数据** | `ai-trend.ts`（末端最新点）、`compare-chart.ts`、`analytics-view.ts`、`micro_charts.ts` | `ui/budget_gauge.jet`（`<x-budget-gauge>`）、`ui/spending_donut.jet`（`<x-spending-donut>`）、`ui/dot_bars.jet`（`<x-dot-bars>`）、`ui/forecast_band.jet`（`<x-forecast-band>`） | **已全落（C 波）** |

> **画布组件统一获取约定**：任何 `pkg/builder/components/<名>/<名>.jet` 只需 `{{ import "/ui/<控件>.jet" }}` 即可直接调用原子 block；构建期由 [pkg/builder/ui_script.go](../pkg/builder/ui_script.go) 与 [pkg/builder/ui_css_split.go](../pkg/builder/ui_css_split.go) 自动识别产物中的 `data-*` 钩子并按需裁剪内联进访客静态页（未用到则 0 字节）。

---

## 3. 205 项全量吸收映射表

归属分类说明：
- **底座原语**：进入 `pkg/view/ui/src/js/ui/` + `ui.css` / `theme.css`，服务全站。
- **后台/编辑器**：经 `pkg/view/ui` + Jet partial / `<x-...>` 或 `pkg/builder/editor` 落地。
- **现有画布升维**：直接增强 `pkg/builder/components/*` 既有组件的默认交互或动效变体，不增加组件面板数量。
- **新增画布组件**：经 `cmd/make-component` 新增的高辨识度展示型 `core.Atom` 组件。
- **暂缓演示**：纯机械玩具/拟物装饰（如牛顿摆、拍频调音、敲击解锁等），对 CMS/建站场景价值低，暂不投入维护成本。

### 3.1 `set-04` 弹性（Elastic，36 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 融合水滴 / Merge Drops | 两颗水滴环绕、融合、再分离（粘滞滤镜） | 暂缓演示 | — | — | — |
| 02 | 橡皮搜索框 / Rubber Search | 搜索框像橡皮一样弹性展开 | 后台/编辑器 | `.wb-search` 聚焦微弹动效（`theme.css`） | CSS spring | 批 3 |
| 03 | 翘板开关 / Rocker Switch | 实体翘板开关在 I 与 O 之间透视倾斜 | 现有画布升维 | `form` 开关变体 | CSS spring | 批 4 |
| 04 | 数据标签页 / Leaf Tabs | 切换时间范围，柱状图以错落弹簧重新生长 | 后台/编辑器 | AI / 分析面板切换过渡 | `spring` + 错峰 | 批 3 |
| 05 | 潮汐进度 / Tide Progress | 以起伏的液面表示进度 | 现有画布升维 | `progress` 组件 `tide` 变体 | CSS / Canvas | 批 4 |
| 06 | 滑动确认 / Swipe Confirm | 将滑块拖到轨道尽头以确认操作 | 现有画布升维 | `button` 组件滑动确认模式 | `spring` + Pointer | 批 4 |
| 07 | 圆点公转 / Dot Revolve | 一个圆点沿粗圆环公转 | 底座原语 | `busy.ts` 加载态可选图标 | CSS keyframes | 批 3 |
| 08 | 方块缩放 / Blocks Scale | 四个方块按顺时针波浪式呼吸缩放 | 暂缓演示 | — | — | — |
| 09 | 蠕虫指示点 / Worm Dots | 页码指示器像蠕虫一样在圆点间爬行 | 现有画布升维 | `imagecarousel` / `slider` 分页指示器 | `stretch` | 批 4 |
| 10 | 抛硬币 / Flip Coin | 硬币被抛起、空中翻转后落地 | 暂缓演示 | — | — | — |
| 11 | 半月蚀 / Eclipse Half | 一弯新月旋转，作为轻量加载指示 | 暂缓演示 | — | — | — |
| 12 | 待办清单 / Checklist | 任务依次被勾选并划线 | 现有画布升维 | `list` / `faq` 清单交互态 | CSS + 错峰 | 批 4 |
| 13 | 磁力点阵 / Magnet Grid | 点阵被移动的磁点吸引并放大 | 暂缓演示 | — | — | — |
| 14 | 下载进度环 / Download Ring | 按钮收缩成进度环，完成后以对勾确认 | 现有画布升维 | `button` 动作完成态反馈 | CSS + 状态机 | 批 4 |
| 15 | 挤压播放 / Squash Play | 厚实按钮按下时被挤压，并切换播放与暂停 | 现有画布升维 | `button` / `video` 播放按钮挤压感 | `spring` | 批 4 |
| 16 | 涟漪面板 / Ripple Pad | 同心涟漪在面板上不断扩散 | 暂缓演示 | — | — | — |
| 17 | 书签收藏 / Bookmark | 点击收藏，图标弹出填充；再次点击取消 | 现有画布升维 | `button` / `articlelist` 收藏微交互 | `spring` | 批 4 |
| 18 | 拉伸开关 / Stretch Toggle | 开关滑块在移动中拉长，到位后回弹 | 现有画布升维 | `pricingtoggle` / 表单开关 | `stretch` | 批 4 |
| 19 | 弹性琴弦 / Elastic String | 被拨动的琴弦振动，并在阻尼下逐渐平息 | 暂缓演示 | — | — | — |
| 20 | 卵石评分 / Pebble Rating | 评分变化时，卵石逐个弹出点亮 | 现有画布升维 | `rating` 组件弹性评分与逐个弹亮 | `spring` + 错峰 | 批 4 |
| 21 | 径向菜单 / Radial Menu | 操作按钮沿弧线从加号中展开 | 现有画布升维 | `fabmenu` 径向展开变体 | `spring` + 错峰 | 批 4 |
| 22 | 网格吸附 / Snap Grid | 方块在九宫格间跳跃，以弹簧回弹吸附到位 | 暂缓演示 | — | — | — |
| 23 | 波形拖动 / Scrub Wave | 播放头移动时，波形逐段点亮 | 暂缓演示 | — | — | — |
| 24 | 景深堆叠 / Depth Stack | 窗口卡片在不同景深层之间轮换 | 现有画布升维 | `cardstack` 景深轮换效果 | `spring` | 批 4 |
| 25 | 粘滞标签栏 / Gooey Tab Bar | 选中胶囊先向目标拉伸，尾部随后跟上 | 底座原语 | `segmented.ts`（`stretch` 滑块核心） | `stretch` | **批 1** |
| 26 | 多米诺 / Domino Row | 竖条从左到右依次倒下、相互倚靠，再重新立起 | 暂缓演示 | — | — | — |
| 27 | 果冻按钮 / Jelly Pad | 软糖按钮左右跳跃，伴随挤压与拉伸 | 现有画布升维 | `button` 果冻按压变体 | CSS spring | 批 4 |
| 28 | 条形渐隐 / Bars Fade | 三根竖条依次闪亮、渐隐，极简的加载节奏 | 底座原语 | `ai-fab` / `sse_zone` 轻量加载指示 | CSS keyframes | 批 3 |
| 29 | 菜单变形 / Menu Morph | 汉堡菜单线条变形为关闭图标和箭头 | 现有画布升维 | `hamburger` / `sidebarcollapse` 线条变形 | CSS transform | 批 4 |
| 30 | 花开开关 / Bloom Toggle | 花瓣从花苞中弹性绽放，再旋转收拢 | 暂缓演示 | — | — | — |
| 31 | 铃铛通知 / Bell Toggle | 新通知到来时铃铛摇摆、角标弹出 | 后台/编辑器 | 后台顶栏通知按钮微交互 | CSS spring | 批 3 |
| 32 | 档位旋钮 / Detent Dial | 旋钮按档位跳动，附近刻度随之点亮 | 后台/编辑器 | 编辑器旋转/角度调节辅助 | `spring` + Pointer | 批 2 |
| 33 | 墨水开关 / Ink Switch | 打开时，墨水从滑块处向整个轨道晕开 | 现有画布升维 | `pricingtoggle` 扩散切换效果 | CSS clip/scale | 批 4 |
| 34 | 滚轮计数器 / Odometer | 数字像机械计数器一样滚动 | 现有画布升维 | `counter` / `countdown` 滚动数字模式 | `spring` / 节拍器 | 批 4 |
| 35 | 卡片扇形 / Card Fan | 一叠卡片围绕同一支点扇形展开，再收拢 | 现有画布升维 | `cardstack` 扇形展开效果 | `spring` | 批 4 |
| 36 | 纸飞机 / Paper Plane | 点击发送，纸飞机掠过按钮飞出，状态变为已发送 | 现有画布升维 | `form` / `userforms` 提交按钮发送动效 | CSS + 状态机 | 批 4 |

### 3.2 `set-05` 瞬间（Instant，36 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 轨道圆点 / Orbit Dots | 三颗卫星以各自的速度环绕跳动的核心 | 暂缓演示 | — | — | — |
| 02 | 爱心迸发 / Heart Burst | 点赞时爱心弹出，伴随光环与粒子，计数加一 | 新增画布组件 | 与连击点赞合并进互动反应组件 | `spring` + 粒子 | 批 5 |
| 03 | 形状变换 / Shape Morph | 同一元素在方形、圆形、菱形、胶囊与竖条之间弹性变换 | 暂缓演示 | — | — | — |
| 04 | 正在输入 / Typing Bubble | 输入中的跳动圆点变为回复气泡，并弹性撑开 | 后台/编辑器 | `ai-fab` AI 回复流式等待气泡 | CSS spring | 批 3 |
| 05 | 分段圆环 / Segment Ring | 进度增长时，十二段圆环逐段点亮 | 现有画布升维 | `progress` 分段圆环样式 | CSS / SVG | 批 4 |
| 06 | 沙漏 / Hourglass | 沙粒流尽后，沙漏自动翻转开始下一轮 | 暂缓演示 | — | — | — |
| 07 | 倾斜滑块 / Tilt Slider | 数值气泡随滑块速度倾斜，再以弹簧回正 | 现有画布升维 | `slider` 与检查器滑块速度倾斜气泡 | `spring` | 批 2 / 批 4 |
| 08 | 通知堆叠 / Toast Stack | 新通知从上方落入，把旧通知推向后层 | 底座原语 | `toast.ts` + `ui.css`（悬停暂停 + 堆叠索引） | CSS spring | **批 1** |
| 09 | 密码输入 / PIN Entry | 逐位填充圆点；输错时摇晃，输对时跳动 | 现有画布升维 | `userforms` 验证码/PIN 输入增强 | CSS + 错峰 | 批 4 |
| 10 | 折叠面板 / Accordion | 各分区依次展开，箭头随之翻转 | 现有画布升维 | `accordion` / `faq` 平滑高度与箭头过渡 | `spring` / CSS | 批 4 |
| 11 | 加入购物车 / Cart Drop | 商品沿弧线飞入购物袋，角标数字递增 | 现有画布升维 | `minicart` / `carticon` + `site-commerce.ts` 飞入反馈 | `spring` | 批 4 |
| 12 | 骨架加载 / Skeleton Load | 闪烁的骨架占位逐渐替换为真实内容 | 底座原语 | `skeleton.html` + `ui.css` 渐显衔接 | CSS | 批 3 |
| 13 | 下划线标签 / Underline Tabs | 下划线在标签间拉伸滑动，并贴合每个文字的宽度 | 底座原语 | `tabs.ts` + `tabs` 画布组件 `stretch` 升级 | `stretch` | 批 4 |
| 14 | 电池充电 / Battery Charge | 电量逐渐充满，闪电图标脉动；低电量时显示为暗色 | 暂缓演示 | — | — | — |
| 15 | 信号扫描 / Signal Scan | 信号弧线从源点向外依次点亮 | 暂缓演示 | — | — | — |
| 16 | 均衡器 / Equalizer | 各柱以独立节奏跳动，如同实时音频 | 新增画布组件 | 与语音脉冲合并进音频脉冲组件 | 节拍器 | 批 5 |
| 17 | 时钟扫动 / Clock Sweep | 指针扫过极简表盘，秒针逐格跳动 | 暂缓演示 | — | — | — |
| 18 | 翻页日历 / Flip Date | 翻页卡片翻折到下一天 | 现有画布升维 | `countdown` 翻页卡片模式 | CSS 3D | 批 4 |
| 19 | 星标闪耀 / Star Spark | 收藏时星星旋转到位，尖角迸出火花 | 现有画布升维 | `rating` / `badge` 星标闪耀反馈 | CSS spring | 批 4 |
| 20 | 日夜切换 / Day Night | 太阳滑向另一侧并被遮成月亮，星星随之浮现 | 底座原语 | `themetoggle.ts` 日夜图标变形切换 | SVG + CSS | 批 3 |
| 21 | 挂锁解锁 / Padlock | 锁梁弹起解锁，再咔哒一声锁上 | 后台/编辑器 | 权限/锁定状态切换微图标 | SVG + CSS | 批 3 |
| 22 | 密码可见 / Eye Reveal | 眼睛眨动、斜线收回，密码随之显示 | 底座原语 | `password-toggle.ts` 眨眼过渡增强 | SVG + CSS | 批 3 |
| 23 | 指纹扫描 / Fingerprint | 扫描线自下而上扫过，点亮指纹纹路 | 暂缓演示 | — | — | — |
| 24 | 云端上传 / Cloud Upload | 箭头上升、进度条填充；完成后云朵被填满 | 后台/编辑器 | 媒体库上传区微动效 | SVG + CSS | 批 3 |
| 25 | 拖入删除 / Trash Drop | 文件落入垃圾桶，桶盖开合，桶身晃动 | 后台/编辑器 | 媒体库 / 列表删除反馈 | SVG + CSS | 批 3 |
| 26 | 复制完成 / Copy Done | 图标与文字滚动为对勾，并弹出提示确认 | 底座原语 | `copy.ts` + `ui.css`（`is-copied` 微弹状态） | CSS spring | **批 1** |
| 27 | 双弧旋转 / Twin Arcs | 两段弧线反向旋转，长度随呼吸伸缩 | 暂缓演示 | — | — | — |
| 28 | 滚动提示 / Scroll Mouse | 滚轮圆点向下滚动，提示页面可以滚动 | 现有画布升维 | `icon` / `button` 首屏滚动引导变体 | CSS keyframes | 批 4 |
| 29 | 卡片滑动 / Swipe Deck | 顶部卡片被左右滑走，下方卡片依次上移 | 现有画布升维 | `cardstack` 拖拽滑动切卡（增强 `enhance-drag.ts`） | `spring` + Pointer | 批 4 |
| 30 | 步骤进度 / Step Progress | 连线填充到下一步，每完成一步就打勾 | 现有画布升维 | `stepper` 连线进度 + 节点打勾弹性 | `spring` + 错峰 | 批 4 |
| 31 | 文字解码 / Text Scramble | 随机字符逐个落定，解码出下一个词 | 新增画布组件 | `scramble`（或 `heading` 动效模式） | 字符节拍器 | 批 5 |
| 32 | 语音脉冲 / Voice Pulse | 麦克风向外扩散波纹，实时音量条跳动 | 新增画布组件 | `voicepulse` 音频/播客脉冲展示组件 | 节拍器 | 批 5 |
| 33 | 头像堆叠 / Avatar Stack | 重叠的头像展开，并依次波浪式跳动 | 新增画布组件 | `avatarstack` 团队/活跃用户堆叠组件 | `spring` + 错峰 | 批 5 |
| 34 | 标签多选 / Chip Select | 标签被选中时，对勾滑入展开 | 现有画布升维 | `filterchips` + 后台多选标签挤入过渡 | `stretch` / CSS | 批 4 |
| 35 | 立方旋转 / Cube Spin | 线框立方体每次翻转四分之一圈 | 暂缓演示 | — | — | — |
| 36 | 无限轨迹 / Infinity Path | 一束光沿 8 字轨迹无尽穿行 | 暂缓演示 | — | — | — |

### 3.3 `set-06` 机制（Mechanisms，36 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 齿轮配对 / Gear Pairing | 像齿轮啮合一样配对设备 | 暂缓演示 | — | — | — |
| 02 | 天平投票 / Balance Poll | 用天平做二选一投票：横梁倾斜晃动停在票数位置 | 新增画布组件 | `balancepoll` 交互式二选一/对比投票 | `spring` | 批 5 |
| 03 | 擒纵确认 / Escapement Hold | 按住时进度一拍一拍前进，松手后发条倒卷回去 | 底座原语 | `spring.ts` 的 `holdConfirm`（`[data-hold-confirm]`） | `spring` + `holdConfirm` | **批 1** |
| 04 | 槽轮翻页 / Geneva Pager | 主动轮每转一圈恰好拨动一页，起停平顺随后锁定 | 新增画布组件 | `genevapager` 创意翻页指示（或 `slider` 变体） | 节拍器 + `spring` | 批 5 |
| 05 | 按压弹出 / Push Latch | 像柜门按压弹出锁：按一下弹出托盘，再按收回锁住 | 现有画布升维 | `fabmenu` / 编辑器抽屉弹锁手感 | `spring` | 批 4 |
| 06 | 棘轮刷新 / Ratchet Refresh | 下拉棘轮咔哒转动，越过棘爪锁定刷新，提前松手倒转 | 暂缓演示 | — | — | — |
| 07 | 折页菜单 / Concertina Menu | 像折页纸一样展开，折到一半反向也能连贯衔接 | 现有画布升维 | `treemenu` / `accordion` 可打断折叠 | `spring` | 批 4 |
| 08 | 揭开贴纸 / Peel Reveal | 揭开贴纸看到优惠码，揭过一半整张脱落 | 现有画布升维 | `announcementbar` / 优惠券揭开变体 | Pointer + `spring` | 批 4 |
| 09 | 盖章批准 / Rubber Stamp | 按下蓄势，松手落下盖章，按越久印泥越浓 | 后台/编辑器 | 审批通过按钮仪式感变体 | `holdConfirm` | 批 3 |
| 10 | 立体卡片 / Pop-up Card | 翻开卡片把场景立起，松手按角度和速度决定开合 | 现有画布升维 | `card` / `cardstack` 3D 翻开效果 | `spring` + Pointer | 批 4 |
| 11 | 小票打印 / Receipt Print | 纸张随步进电机逐行送出，打完撕下 | 现有画布升维 | `orderlist` 订单完成回执可选展示 | 节拍器 | 批 4 |
| 12 | 穿线排序 / Threaded Select | 按顺序挑选站点，一根线依次穿过 | 现有画布升维 | `timeline` 连线高亮联动 | SVG + `spring` | 批 4 |
| 13 | 液态日期 / Liquid Dates | 选中相邻日子融合成胶囊，取消中间则掐成两段 | 后台/编辑器 | `daterange.ts` 区间跨度胶囊联动高亮 | CSS + 状态机 | 批 3 |
| 14 | 磁力吸附 / Magnetic Dock | 靠近文件夹磁力吸附张开，上锁则推开 | 现有画布升维 | `dockmenu` 磁力吸附响应 | `spring` + Pointer | 批 4 |
| 15 | 设备同步 / Device Sync | 耦合逐渐增强，闪光慢慢对齐 | 暂缓演示 | — | — | — |
| 16 | 分享送达 / Relay Share | 选好联系人发送，数据包飘出与回执状态演进 | 暂缓演示 | — | — | — |
| 17 | 力导排序 / Force Reorder | 拖动标签把别的软体挤开再落入新顺序 | 后台/编辑器 | 编辑器结构树/标签拖拽挤让排序 | `spring` + Pointer | 批 2 |
| 18 | 鸟群筛选 / Flock Filter | 符合条件的项目聚到中央，其余退到边缘并支持中途改向 | 现有画布升维 | `filterchips` + `datalist` 连续坐标筛选 | `spring` | 批 4 |
| 19 | 对焦搜索 / Rack Focus Search | 按匹配程度依次对焦，清空后均匀失焦 | 后台/编辑器 | 命令面板搜索结果景深聚焦过渡 | CSS filter + 错峰 | 批 3 |
| 20 | 隐私光圈 / Privacy Iris | 六叶光圈旋转收拢，中途悬停窥看可无缝回转 | 暂缓演示 | — | — | — |
| 21 | 放大镜预览 / Loupe Preview | 放大 2.6 倍带曲面玻璃边缘并轻轻吸附最近照片 | 现有画布升维 | `image` / `gallery` 放大镜预览模式 | `spring` + Pointer | 批 4 |
| 22 | 摇晃显影 / Shake Develop | 拍立得照片显影等待 | 暂缓演示 | — | — | — |
| 23 | 对焦识别 / AF Scanner | 相机对焦框先过冲再回找锁定 | 暂缓演示 | — | — | — |
| 24 | 棱镜分账 / Prism Split | 拖动滑块把总数拆成 1–4 条比例份额且整数总和恒对得上 | 后台/编辑器 | 编辑器栅格列宽比例拆分控制 | Pointer + 整数分配 | 批 2 |
| 25 | 拍频调音 / Beat Tuner | 弦与标准音叠加拍频调音 | 暂缓演示 | — | — | — |
| 26 | 节奏解锁 / Knock Unlock | 暗号敲击五线谱解锁 | 暂缓演示 | — | — | — |
| 27 | 拉弓发送 / Bowstring Send | 往后拉蓄力决定紧急度，太短松手取消 | 暂缓演示 | — | — | — |
| 28 | 队形切换 / Formation Switch | 网格和列表切换时每个方块沿弧线错峰移动，可中途返回 | 后台/编辑器 | 列表页「表格/卡片」视图 FLIP 切换过渡 | `spring` + 错峰 | 批 3 |
| 29 | 包络对讲 / Envelope Talk | 按住说话左滑取消 | 暂缓演示 | — | — | — |
| 30 | 唱片搓碟 / Vinyl Scrub | 转盘加速/摩擦刹停与拖动搓碟 | 暂缓演示 | — | — | — |
| 31 | 连击鼓掌 / Combo Clap | 时间窗内连续点击倍数升高，停止结算总数 | 新增画布组件 | `reaction` 点赞/鼓掌连击反应组件 | `spring` + 计时窗 | 批 5 |
| 32 | 回溯撤销 / Rewind Undo | 拖动进度条回溯删除状态，过半恢复 | 后台/编辑器 | 危险删除后的 Toast 撤销确认思路 | `holdConfirm` 思路 | 批 3 |
| 33 | 存档旗帜 / Checkpoint Save | 有修改时闪烁提示未保存，保存中与已保存明确区隔 | 后台/编辑器 | `dirty_guard.ts` + 编辑器顶部保存状态指示 | 状态机 + CSS | 批 2 |
| 34 | 冷却重发 / Cooldown Resend | 环形倒计时冷却，太早点击轻抖拒绝，多次递增冷却 | 现有画布升维 | `userforms` 验证码重发冷却按钮 | SVG + `spring` | 批 4 |
| 35 | 残影余量 / Ghost Meter | 数值下降时释放段以浅色残影停留片刻再流走 | 现有画布升维 | `progress` / `statcard` 变化残影反馈 | CSS transition | 批 4 |
| 36 | 连续打卡 / Streak Flame | 每日打卡火苗等级变化 | 暂缓演示 | — | — | — |

### 3.4 `set-07` 仪器（Instruments，36 项——后台 & 检查器核心资产）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 游标滑块 / Vernier Slider | 指针拖离轨道越远精度越高（0.1 级游标尺微调） | 后台/编辑器 | `pkg/view/ui` 数值滑块控件 + 编辑器检查器 | Pointer + `spring` | 批 2 |
| 02 | 拖拽数值 / Number Scrub | 按住数值框左右滑动调节，单击进入输入且支持算式 | 后台/编辑器 | `pkg/view/ui` 数字输入框增强 + 编辑器检查器 | Pointer Capture | 批 2 |
| 03 | 推挤区间 / Push Range | 双滑块互相推挤不卡死、不交换身份 | 后台/编辑器 | 价格/数值区间筛选控件 | Pointer | 批 3 |
| 04 | 对数时长 / Log Duration | 一根滑块覆盖 1m–1M 对数刻度并吸附常用档 | 后台/编辑器 | 编辑器动画时长/缓存 TTL 调节 | Pointer + 吸附 | 批 2 |
| 05 | 卷尺选择 / Tape Picker | 固定指针下甩动卷尺惯性滑行并精确停在整数刻度 | 后台/编辑器 | 编辑器字号/旋转角精细滚轮 | `spring` + 动量 | 批 2 |
| 06 | 环形区间 / Ring Range | 24h 环形跨午夜时间段拖拽调整与整体平移 | 后台/编辑器 | 自动化/发布定时窗口选择器 | Pointer + 极坐标 | 批 3 |
| 07 | 鱼眼列表 / Fisheye List | 长选项放进紧凑视口，指针附近放大、远处缩成刻线 | 后台/编辑器 | 编辑器/长列表快速检索辅助 | 数学缩放 | 批 2 |
| 08 | 安全三角菜单 / Safe-Triangle Menu | 斜划向子菜单经过其他行不误切 | 底座原语 | `dropdown.ts` + `spring.ts` 的 `inTriangle` | `inTriangle` | 批 3 |
| 09 | 拆分按钮 / Split Button | 默认操作与备选项合并，选中的动作可切换为新默认 | 后台/编辑器 | 后台 `<x-split-btn>` 导出/保存组合按钮 | `popover` + `layer` | 批 3 |
| 10 | 三态勾选 / Tri-state Check | 父复选框按比例填充并记住部分组合，循环切换 | 后台/编辑器 | `table_shell` / `product-category-tree.ts` 增强 | 状态机 | 批 3 |
| 11 | 划选勾选 / Swipe Check | 按住一笔划选一串行，回划撤销，批量条实时计数 | 后台/编辑器 | `check_count.ts` 表格批量勾选划选增强 | Pointer | 批 3 |
| 12 | 排序表头 / Sort Header | 叠加多列次级排序，行换位时动画提示谁动了 | 后台/编辑器 | 后台列表排序表头 + FLIP 行位移 | FLIP / CSS | 批 3 |
| 13 | 格式化输入 / Format Mask | 分组排版不是字符，粘贴自动落格 | 后台/编辑器 | 后台表单手机号/卡号/日期输入掩码 | 光标映射 | 批 3 |
| 14 | 幽灵补全 / Ghost Complete | 无下拉框灰字预填补全，Tab 接受、↑↓切候选 | 后台/编辑器 | 编辑器 CSS 值 / 搜索框内联提示 | 键盘事件 | 批 2 |
| 15 | 范围搜索 / Token Search | 输入 `in:`/`status:` 自动转胶囊标签，退格先选中后删除 | 后台/编辑器 | 后台 `.wb-search` 高级筛选词条标签化 | 状态机 + `popover` | 批 3 |
| 16 | 快捷键录制 / Hotkey Recorder | 按键下沉实时展示，全松手保存，冲突点出占用命令 | 后台/编辑器 | 后台快捷键设置/命令面板配置 | 键盘状态机 | 批 2 |
| 17 | 字数环 / Count Ring | 圆环随输入填充，近限倒数、超限标红超出部分 | 后台/编辑器 | SEO 标题/摘要字数环（`<x-field>` 计数环） | SVG | 批 3 |
| 18 | 就地编辑 / Inline Edit | 点击数值原地编辑，Enter 打勾保存，Esc 逐字撤销 | 后台/编辑器 | 后台表格行内快速改价/改排序 | 状态机 | 批 3 |
| 19 | 意图提示 / Intent Tooltip | 指针放慢时才弹出，出现后沿工具栏平滑跟随 | 底座原语 | `hovercard.ts` + 编辑器工具条提示（`createIntent`） | `createIntent` | 批 3 |
| 20 | 树形展开 / Tree Branch | 展开时分支线长向子项，收起折回且记住子级展开态 | 后台/编辑器 | `tree-table.ts` 与编辑器结构树增强 | CSS + 状态记忆 | 批 2 |
| 21 | 查找栏 / Find Bar | 侧条刻线定位匹配，透镜滑动切换 | 后台/编辑器 | 编辑器源码/诊断清单页内定位 | 滚动映射 | 批 3 |
| 22 | 索引滑条 / Index Scrubber | 拖动 A–Z 索引条跳转并气泡提示当前字母 | 后台/编辑器 | 媒体库/图标选择器侧边快速索引 | Pointer | 批 3 |
| 23 | 省略分页 / Ellipsis Pager | 横向拖动页码窗口或悬停省略号预览隐藏页数 | 后台/编辑器 | `pagination.html` 分页栏增强 | Pointer | 批 3 |
| 24 | 旁支路径 / Sibling Crumbs | 面包屑每级就地展开同级项并记住分支访问历史 | 后台/编辑器 | 编辑器路径面包屑与后台层级导航 | `popover` | 批 2 |
| 25 | 档位步进 / Detent Stepper | 按住 `+` 自动换挡（×1/×5/×25），到限顶住回弹 | 后台/编辑器 | 检查器数值步进按钮与商品库存步进 | `spring` + 计时 | 批 2 |
| 26 | 比例锁 / Aspect Lock | 宽高链环解锁断开，拖动角点吸附常用比例 | 后台/编辑器 | 编辑器图片/容器宽高比例锁定控件 | 数学比例 | 批 2 |
| 27 | 单位换算 / Unit Toggle | 切换单位时数字里程表滚动而实际尺寸不变 | 后台/编辑器 | 编辑器间距/字号 `px/rem/%` 无损切换 | `spring` | 批 2 |
| 28 | 恢复默认 / Reset Dot | 改动项出现蓝点，悬停变撤销箭头单点复位 | 后台/编辑器 | 编辑器检查器属性覆盖点与一键重置 | CSS + 状态对比 | 批 2 |
| 29 | 乐观开关 / Optimistic Switch | 立即切换，慢响应才转圈，失败弹簧回弹并可重试 | 后台/编辑器 | 后台列表状态行内开关（配合 HTMX） | `spring` | 批 3 |
| 30 | 保险开关 / Guarded Switch | 危险开关先掀保护翻盖再拨动，数秒自动合盖 | 后台/编辑器 | 站点发布/高危配置保护开关 | CSS 3D + 计时 | 批 3 |
| 31 | 优先级工具栏 / Priority Toolbar | 变窄按优先级把低优先按钮收进「⋯」，开启项标红点 | 后台/编辑器 | 编辑器顶部工具栏与富文本工具栏自适应 | `ResizeObserver` | 批 2 |
| 32 | 快捷键浮现 / Shortcut Reveal | 长按 `⌘/Ctrl` 升起工具对应键帽，熟练秒按不打扰 | 后台/编辑器 | 编辑器与后台顶部快捷键引导浮层 | `shortcuts.ts` | 批 2 |
| 33 | 预览链接 / Peek Link | 按住链接弹出预览卡，松手收回、上滑打开 | 后台/编辑器 | `hovercard.ts` 站点页面/文章快览模式 | `holdConfirm` + `popover` | 批 3 |
| 34 | 移除标签 / Dismiss Chip | 移除后先留同宽占位供点击撤销，鼠标移开再合拢 | 后台/编辑器 | 筛选条件已选标签 & 多选 chips 防误移合拢 | CSS + `mouseleave` | 批 3 |
| 35 | 聚光提示 / Spotlight Hint | 引导光圈先收拢移动再按目标形状张开，目标可直接使用 | 后台/编辑器 | 工作台新手引导 / 诊断定位聚光灯 | `spring` | 批 3 |
| 36 | 稍后提醒 / Snooze Picker | 非线性时间标尺拖拽吸附常用时间与阴影夜间时段 | 后台/编辑器 | 定时发布 / 任务延期选择器 | Pointer + 吸附 | 批 3 |

### 3.5 `set-08` 精简（Essentials，36 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 关注按钮 / Follow Button | 加号变对勾，按钮宽度随新文字弹性收放 | 现有画布升维 | `button` 关注/订阅切换模式 | `spring` | 批 4 |
| 02 | 牛顿摆 / Newton Dots | 两端圆点轮流摆出撞击 | 暂缓演示 | — | — | — |
| 03 | 密码强度 / Password Strength | 强度条逐段填满并由弱到强变亮 | 现有画布升维 | `userforms` 注册密码强度条 | CSS | 批 4 |
| 04 | 角标 / Badge | 来通知时角标弹大，读过消失 | 底座原语 | `badge.html` / 通知计数微弹类 | CSS spring | 批 3 |
| 05 | 底部弹层 / Bottom Sheet | 弹层从底部升起，支持半屏/全屏两段吸附 | 现有画布升维 | `bottomsheet` 拖拽半屏/全屏阻尼吸附 | `spring` + Pointer | 批 4 |
| 06 | 麦克风静音 / Mic Mute | 斜线划过麦克风，音量条落下 | 暂缓演示 | — | — | — |
| 07 | 地图选点 / Pin Drop | 移动时图钉抬起，停下落下并泛起涟漪 | 暂缓演示 | — | — | — |
| 08 | 故事进度 / Story Bars | 分段依次填满，新项轻跳出现 | 现有画布升维 | `imagecarousel` 自动轮播分段进度条 | CSS / rAF | 批 4 |
| 09 | 表情回应 / Emoji Reactions | 表情波浪弹出，悬停放大，选中落到消息上 | 新增画布组件 | 与连击鼓掌合入 `reaction` 组件 | `spring` + 错峰 | 批 5 |
| 10 | 描边加载 / Edge Chase | 线沿边框奔跑追逐 | 现有画布升维 | `card` / `button` 焦点描边动效可选 | CSS | 批 4 |
| 11 | 输入校验 / Field Check | 输入下划线填充；有效打勾，无效轻摇 | 后台/编辑器 | `.form-input` 校验报错轻摇 & 成功反馈 | CSS keyframes | 批 3 |
| 12 | 在线状态 / Presence Dot | 状态点在在线/离开/离线间平滑变形 | 底座原语 | `badge` 状态点过渡 | CSS | 批 3 |
| 13 | 搜索中 / Searching | 放大镜沿文字行查找并点亮匹配行 | 暂缓演示 | — | — | — |
| 14 | 单选跳跃 / Radio Hop | 选中圆点沿弧线跳到下一项，空中拉长、落地压扁 | 现有画布升维 | `form` 单选组弹簧指示态 | `stretch` | 批 4 |
| 15 | 面容识别 / Face ID | 扫描线扫过收拢成对勾 | 暂缓演示 | — | — | — |
| 16 | 展开全文 / Show More | 底部渐隐随展开下移，箭头翻转 | 现有画布升维 | `articlecontent` / `text` 折叠全文变体 | CSS | 批 4 |
| 17 | 顶 / Upvote | 箭头先蹲后跳填满，计数向上滚动加一 | 现有画布升维 | `entitycomments` 评论点赞/顶交互 | `spring` | 批 4 |
| 18 | 音量 / Volume | 音量条逐格点亮，声波出现 | 暂缓演示 | — | — | — |
| 19 | 回顶部 / Back to Top | 滚动进度环填满，点击箭矢向上返回顶部 | 现有画布升维 | `button` / `fabmenu` 置顶进度环动作 | 滚动监听 + SVG | 批 4 |
| 20 | 拖放上传 / Drop Zone | 文件靠近虚线加快走动，落下变实线 | 后台/编辑器 | 后台媒体上传拖放区微交互 | CSS | 批 3 |
| 21 | 翻面开关 / Flip Knob | 滑块像硬币边移动边翻面 | 暂缓演示 | — | — | — |
| 22 | 同步 / Sync | 箭头追逐旋转最后合成对勾 | 后台/编辑器 | 同步/发布状态按钮反馈 | SVG + CSS | 批 3 |
| 23 | 签名板 / Signature | 签名一笔写成回放与清空 | 暂缓演示 | — | — | — |
| 24 | 图片渐显 / Blur-up Image | 模糊占位渐显清晰图片 | 现有画布升维 | `image` 组件 Blur-up 渐进加载支持 | CSS filter | 批 4 |
| 25 | 警示 / Warning | 三角形晃动、感叹号落入弹跳 | 后台/编辑器 | `alert_shell.html` / `confirm` 警告图标弹入 | CSS spring | 批 3 |
| 26 | 全屏切换 / Fullscreen | 四角依次外推收回 | 后台/编辑器 | 编辑器画布全屏预览按钮微交互 | SVG + CSS | 批 2 |
| 27 | 满意度 / Satisfaction | 五级面孔表情连贯过渡 | 现有画布升维 | `rating` 表情量表变体 | SVG 形态过渡 | 批 4 |
| 28 | 新消息提示 / New Messages | 带数字提示滑入，点击滚到最新 | 后台/编辑器 | `ai-fab` 对话框底部未读直达胶囊 | `spring` | 批 3 |
| 29 | 线性加载 / Progress Bar | 双段变速不定长进度条 | 底座原语 | `htmx-progress.ts` 顶部进度条细腻度升级 | CSS keyframes | 批 3 |
| 30 | 置顶 / Pin to Top | 图钉钉住某项并平滑升至顶部 | 后台/编辑器 | 后台置顶操作 FLIP 位移动画 | FLIP / CSS | 批 3 |
| 31 | 亮度 / Brightness | 光芒逐根伸长收短 | 暂缓演示 | — | — | — |
| 32 | 侧栏收起 / Sidebar Toggle | 侧栏收成图标列，按钮图标同步变化 | 后台/编辑器 | 后台侧栏收起/展开平滑过渡 | CSS spring | 批 3 |
| 33 | 下一首 / Next Track | 封面叠着滑入切歌 | 暂缓演示 | — | — | — |
| 34 | 拖动排序 / Drag Reorder | 拖动行经过半格时邻居让开空位 | 后台/编辑器 | 编辑器结构树 & 后台排序列表让位手感 | `spring` + Pointer | 批 2 |
| 35 | 定位 / Locate Me | 准星脉动收拢填满 | 暂缓演示 | — | — | — |
| 36 | 取色器 / Eyedropper | 滴管吸色挤入色块 | 后台/编辑器 | `colorfield.ts` 取色视觉反馈 | CSS | 批 2 |

### 3.6 `set-09` 仪表盘（Dashboard，7 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 运行计数 / Run Counters | 运行中与失败任务并排数字滚动 | 后台/编辑器 | `admin/ai/` 运行状态统计卡 | `Odometer` | 批 3 |
| 02 | 成功率 / Success Rate | 成功率滚动 + 阶梯折线重描 + 斜纹柱升起 | 后台/编辑器 | `admin/ai/` 调度成功率面板 | SVG + `spring` | 批 3 |
| 03 | 智能体走势 / Agent Sparkline | 新点右侧滑入，圆点标出最新值 | 后台/编辑器 | `ai-trend.ts` 智能体走势微动画增强 | SVG + `spring` | 批 3 |
| 04 | 预算仪表 / Budget Gauge | 点状弧线攀升，越预警线转琥珀色 | 后台/编辑器 | `admin/ai/` 额度消耗弧形仪表 | SVG | 批 3 |
| 05 | 实时任务 / Live Tasks | 运行转圈→打勾上移→下一个启动 | 后台/编辑器 | `sse_zone.ts` + 后台任务队列实时列表 | `spring` + FLIP | 批 3 |
| 06 | 运行延迟 / Run Latency | 延迟中位数滚动，差值逐格翻转 | 后台/编辑器 | `admin/ai/` 延迟分布指标卡 | `Odometer` | 批 3 |
| 07 | 今日花费 / Spend Today | 花费跳动与柱条右侧推入 | 后台/编辑器 | `admin/ai/` 费用趋势迷你卡 | `Odometer` + CSS | 批 3 |

### 3.7 `set-11` 网页组件（Web Widgets，17 项）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 智能温控器 / Thermostat | 半度调节环形刻度逐格亮 | 暂缓演示 | — | — | — |
| 02 | 用电柱状图 / Energy Bars | 七日柱状图点选读数 | 现有画布升维 | `barlist` 点选高亮柱条与数值微弹 | `spring` | 批 4 |
| 03 | 点阵收入图 / Dot Revenue | 点阵柱参考线跟随所选日期 | 后台/编辑器 | 后台财务/订单概况统计微图表 | SVG / Canvas | 批 3 |
| 04 | 套餐选择卡片 / Plan Picker | 切换月付/年付比较并勾选套餐 | 现有画布升维 | `pricingtoggle` + `multicard` 联动套餐卡片 | `stretch` + `spring` | 批 4 |
| 05 | 支出分布环形图 / Spending Donut | 环形图与图例双向悬停高亮联动 | 后台/编辑器 | 后台订单/财务分布环形图 | SVG + `spring` | 批 3 |
| 06 | 储蓄目标 / Savings Goals | 目标进度条与剩余金额实时更新 | 现有画布升维 | `statcard` / `progress` 目标达成卡 | `spring` | 批 4 |
| 07 | 隐私账户卡片 / Private Balance | 隐私开关遮罩/揭开敏感数字 | 后台/编辑器 | 后台密钥/敏感数值脱敏眼按钮联动 | CSS blur | 批 3 |
| 08 | 点阵数字 / Matrix Digits | 点阵屏逐点刷新切换读数 | 新增画布组件 | `matrixdigits` 科技感展示数字板 | 节拍器 | 批 5 |
| 09 | 日程时间轴 / Day Timeline | 切换时间轴事项并标记/撤销完成 | 现有画布升维 | `timeline` 可交互完成态时间轴变体 | `spring` | 批 4 |
| 10 | 双序列区间图 / Paired Ranges | 两组区间对比与日期标签跟随 | 后台/编辑器 | `compare-chart.ts` 对比图表跟随标尺增强 | SVG | 批 3 |
| 11 | 扫描状态环 / Scan Pulse | 扫描扇面、脉冲与外圈同步进度 | 后台/编辑器 | SEO 全站体检扫描状态环 | SVG + rAF | 批 3 |
| 12 | 多通道波形 / Signal Monitor | 切换波形并支持暂停查看细节 | 暂缓演示 | — | — | — |
| 13 | 预测区间图 / Forecast Band | 实线延展为虚线与预测阴影带 | 后台/编辑器 | 后台销量/流量预测趋势图可选带 | SVG | 批 3 |
| 14 | 命令搜索 / Command Search | 关键词筛选、方向键选择与回车执行 | 后台/编辑器 | `admin-command-palette.ts` 搜索弹性手感升级 | `roving` + `spring` | 批 3 |
| 15 | 审批队列 / Approval Queue | 展开抽屉查看明细，通过/退回平滑退场 | 后台/编辑器 | 后台审核/评论队列列表动画 | `spring` + FLIP | 批 3 |
| 16 | 导出面板 / Export Panel | 选择字段与格式触发真实下载 | 后台/编辑器 | 后台通用导出抽屉模板与字段选择体验 | `drawer` + `segmented` | 批 3 |
| 17 | 亚克力环形卡片 / Acrylic Orbit | 半透明卡片环形排列并聚焦切换阅读进度 | 新增画布组件 | `cardstack` `orbit` 变体或独立画廊组件 | `spring` + 3D | 批 5 |

### 3.8 `set-12` 流体玻璃（Fluid Glass，1 项 · Apache-2.0）

| # | 中文名 / 英文名 | 简介 | 归属层 | 目标落位 | 依赖内核 | 批次 |
|---|---|---|---|---|---|---|
| 01 | 流体玻璃卡片 / Glass Metrics | 独立配色、流动轨迹与指针高光响应的流体玻璃卡片 | 新增画布组件 | `glassmetrics` 独立展示指标卡（保留 Apache-2.0 声明） | Pointer + CSS 光影 | 批 5 |

---

## 4. 分批实施路线与验收准则

| 批次 | 核心目标 | 交付物范围 | 验收标准 |
|---|---|---|---|
| **批 1（已完成）** | 建好 `pkg/view/ui` 物理与交互原语 TS 内核，升级首批全站高频微交互 | `globals.d.ts`、`spring.ts`（Spring + Stretch + SafeTriangle + Intent + HoldConfirm）、`segmented.ts`、`copy.ts`、`toast.ts`、`ui.css`、`theme.css`、`admin-ui-bundle.ts`、行为单测 | `go run ./cmd/assetbuild`、`check-ts-typecheck.sh`、`check-assets-fresh.sh`、`check-controls-no-htmx.sh`、`check-js-controls.sh`、`go test ./pkg/view/ui/... ./pkg/builder/... ./internal/templates/... ./cmd/assetbuild/...` 全绿（已通过） |
| **批 2（已完成）** | 滑块与旋钮原子控件 + 编辑器检查器手感升级 | `scrub.ts`、`vernier.ts`、`reset_dot.ts`、`segmented.ts` 兼容编辑器 `.wb-seg-btn`、`responsive.ts` 无损单位换算与 `base.ts` 检查器接线 + 5 个纯净 `ui/*.jet` 原子与 `<x-...>` 短标签 | `go run ./cmd/assetbuild`、`check-ts-typecheck.sh`、`check-assets-fresh.sh`、`check-controls-no-htmx.sh`、`go build ./...` 全部通过 |
| **批 3（已完成）** | 后台高频效率交互 + Jet 原子封装全线贯通 | `hovercard.ts` 意图延时与安全三角、`swipe_check.ts`（划选勾选+三态记忆）、`guarded_switch.ts`（保险翻盖+乐观开关）、`count_ring.ts`（字数环+校验轻摇）、`inline_edit.ts`（行内就地编辑+可撤销标签）、`split_button.ts` + 5 个 `/ui/*.jet` + `<x-...>` 短标签 + 自动内联管道 | `go run ./cmd/assetbuild`、`check-ts-typecheck.sh`、`check-assets-fresh.sh`、`check-controls-no-htmx.sh`、`go build ./...` 全部通过 |
| **批 4（已完成）** | 可视化画布高频组件灵动升维 | `segmented.ts` 兼容 `.sky-tabs-nav`、`filterchips` 对勾滑入挤入、`stepper` 描边打勾与当前节点脉冲、`tabs` 下划线/胶囊弹簧滑块、`dockmenu` 弹簧放大上浮、`button` 果冻按压与 `[data-hold-confirm]` 按住确认、`counter` 里程表滚轮数字（Odometer） | `gen-components`、`workbench-contracts`、`assetbuild`、`check-ts-typecheck.sh`、`check-assets-fresh.sh`、`check-controls-no-htmx.sh`、`check-frontend-naming.sh`、`check-component-colors.sh`、`go build ./...` 全部通过（已通过） |
| **批 5（已完成）** | 精选高辨识度新画布组件（5 个） | `balancepoll`（天平投票 · 自包含弹簧）、`avatarstack`（头像堆叠 · 纯 CSS 波浪错峰展开）、`scramble`（文字解码 · 视口触发逐字符解码）、`reaction`（连击表情回应 · 倍率徽章与散射粒子）、`glassmetrics`（流体玻璃指标卡 · 指针光影与 3D 微倾，含 Apache-2.0 致敬声明） | `gen-components`（80 个内置组件）、`workbench-contracts`、`assetbuild`、`check-ts-typecheck.sh`、`check-assets-fresh.sh`、`check-controls-no-htmx.sh`、`check-frontend-naming.sh`、`check-component-colors.sh`、`go build ./...` 全部通过（已通过） |
| **A 波（已完成）** | 现有可视化画布组件大升维（13 个） | `bottomsheet`（拖拽把手 + 半/全屏阻尼吸附）、`accordion`/`hamburger`/`barlist`（弹性过渡与悬停焦点高亮）、`countdown`（3D 翻页卡片 `FlipCard`）、`rating`（卵石 `pebble` + 五级笑脸 `satisfaction`）、`progress`（潮汐液面 `tide` + 十二段圆环 `segments`）、`pricingtoggle`（弹性滑块）、`fabmenu`（径向扇形 `radial` + 滚动进度环 `scrollRing`）、`imagecarousel`（蠕虫点 `worm`）、`announcementbar`（揭开优惠码贴纸）、`image`（Blur-up 渐显）、`articlecontent`（长文折叠展开） | `gen-components`、`workbench-contracts`、`assetbuild`、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
| **B 波（已完成）** | 后台 & 编辑器剩余仪器控件补全 | `push_range.ts`、`aspect_lock.ts`、`priority_toolbar.ts`、`token_search.ts`、`privacy_mask.ts`；升级 `shortcuts.ts`（长按键帽浮现）、`themetoggle.ts`、`password-toggle.ts`、`dirty_guard.ts`；新增 `/ui/*.jet` + 4 个 `<x-...>` 短标签与自动内联接线 | `assetbuild`（341 资产一致）、`tsgo` 零诊断、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
| **D 波（已完成）** | 剩余高颜值独立画布组件（4 个） | `matrixdigits`（5×7 LED 点阵数字屏）、`genevapager`（马耳他十字槽轮翻页）、`voicepulse`（扩散波纹 + 15 柱均衡器）、`acrylicorbit`（3D 亚克力环形轨道聚焦卡） | `gen-components`（84 个内置组件）、`workbench-contracts`、`assetbuild`（345 资产一致）、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
| **C 波（已完成）** | AI 与运营仪表盘微图表体系 | `micro_charts.ts`（点状预算弧仪表、双向占比环、点阵收入柱、实虚预测区间带、体检扫描环、实时任务计数）、`ai-trend.ts` 末端最新点、新增 5 个 `/ui/*.jet` 原子与 `<x-budget-gauge>`/`<x-spending-donut>`/`<x-dot-bars>`/`<x-forecast-band>`/`<x-scan-ring>` 短标签并接通按需裁剪 | `gen-components`、`workbench-contracts`、`assetbuild`（347 资产一致）、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
| **E 波（已完成）** | 后台与编辑器批量换装落地 | AI 概览页与任务监控、SEO 体检仪表、订单概览微图表、媒体拖拽区、商品字数环，以及可视化编辑器图片尺寸面板等比例锁（`attachAspectLockIfPresent`） | `assetbuild`、`tsgo` 0 错、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
| **F 波（已完成 · 全量收官）** | 通用灵动与物理画布组件（3 个组件族 / 22 种动效变体） | `motionart`（10 种纯 CSS/SVG 几何与加载动效）、`interactivepad`（6 种指针/触控物理微互动装置）、`statusbadgefx`（6 种齿轮/生物识别/充能/信号/连击状态微件） | `gen-components`（87 个内置组件）、`workbench-contracts`、`assetbuild`、5 项静态门禁与 `go build ./...` 全部通过（已通过） |
