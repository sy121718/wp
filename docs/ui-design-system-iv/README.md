# go_wp UI 第四期 · 公共控件与开发体验

本目录交付第四期六张 TSV 台账与验收导航。**不覆盖** `docs/ui-design-system-iii/` 下任何历史文件。

> 注：任务书提及「复制本包六张 TSV 后原位填写」，本会话工作区未附带外部附件压缩包；本目录六张 TSV 依据 `docs/ui-design-system-iii/组件与微交互.tsv`（74 行）与第四期任务要求独立初始化并按实测证据完整填写。

## 基线与提交映射

- **开工基线 HEAD**：`69368a8af`（保留工作区已有未暂存修复 `pkg/builder/components/matrixdigits/enhance.ts` 两处 `var` → `const`，未覆盖、未夹带提交）。
- **本轮本地提交序列**（均未推送）：
  - `0ad20b9a7` — A 组：`.input-group` / `.form-fieldset` / `.repeat-rows` 令牌化样式；修复 `dirty_guard.ts` 表单 `reset` 后未同步脏状态与增强下拉；`order_lines.ts` 克隆行自动重写唯一 `id`/`for`/`aria-describedby`。
  - `50d632ef9` — B 组：新增公共 `upload_queue.jet` 与按需懒加载 `upload_queue.ts`（2,537 B gz，无 `[data-upload-queue]` 页面零请求）。
  - `b38548aa8` — C 组：`daterange.ts` 按 `locale()` 隔离月份/星期缓存、修复初始及变更非法顺序（`from > to`）静默交换并改为保留输入 + `aria-invalid` + `role="alert"`；`auto_filter.ts` 增加 `refreshSeq` 防迟到覆盖。
  - `3f1064f8c` — D 组：新增 `data_display.jet`（实体摘要、确定/不定进度、键盘展开长文、零值与缺失区分）与刷新/局部错误样式，补四组合权限真实 Jet 表格渲染夹具。
  - `b49855306` — E 组：对齐 `editor.css` 检查器焦点环（统一 2px `:focus-visible`）与边框令牌，补真实 `inspector_panel.html` 四类共享控件渲染与零后台 `data-write` 泄漏测试。
  - `656a5bdcc` — F 组：扩展 `cmd/ui-showcase` 六个第四期交互场景、本机模拟上传端点 `/showcase/mock-upload`、剪贴板拒绝降级、全部 `Minimal` 片段真实 Jet 编译测试，并补齐 17 条 `common.json` 短词条种子。
  - `acbee260d` — 门禁修复：将新增 `--sky-c-primary` 兜底统一为浅色真值 `#3d444f`（满足 `TestPrimaryFallbacksUseLightThemeValues`）并登记 19 个第四期新增公共类至 `cssUnusedAllowed`。

## 复现与演示入口

- 启动离线展示中心（零登录、零业务库、零外网）：
  ```bash
  go run ./cmd/ui-showcase -addr 127.0.0.1:18080
  ```
- 六个第四期独立交互场景：
  - `/?item=scenario-iv-input-group`（A · 组合字段与成组帮助）
  - `/?item=scenario-iv-repeat-rows`（A · 动态重复行）
  - `/?item=scenario-iv-upload-queue`（B · 文件选择与按需上传队列）
  - `/?item=scenario-iv-date-filter`（C · 日期范围、非法顺序与防旧响应）
  - `/?item=scenario-iv-data-states`（D · 数据展示与六种列表状态）
  - `/?item=scenario-iv-shared-controls`（E · 后台与画布检查器四类控件对照）

## Jet 可读性前后对照线索（示例）

| 组别 | 优化前常见写法 | 本期推荐写法 | 非空行/参数/跳转变化 |
|---|---|---|---|
| A | 手写散装外层 div + 重复 label/错误 ID + 手动拼克隆行后缀 | `.input-group` + `.form-fieldset` + `order_lines.ts` 自动重写唯一 ID | 无需业务层手写 ID 重映射脚本 |
| B | 业务页独立维护 `media_upload.js`（缺取消/重试/不定进度） | `{{yield uploadQueue(...)}}`（按需加载） | 模板 1 次 yield 调用，JS 0 侵入 |
| C | 外部 URL 非法顺序被静默对调，需各页自查 | `<div x-date-range>` 原生声明 + 统一 `data-wb-invalid-msg` | 0 新增模板包裹，减少业务重复校验 |
| D | 悬停截断长文、空值与 `0` 混淆、手写进度动画 | `{{yield entitySummary(...)}}` / `progressBar` / `expandableText` / `metricValue` | 纯 Jet + 原生 `<details>`/`<progress>`，0 JS 必需 |
| E | 后台与检查器焦点环/边框兜底色不统一 | 共享 `--sky-c-border-input`、`--sky-c-primary`（浅色真值 `#3d444f`）与 2px `focus-visible` | 无新增包装层 |

## 六张 TSV 索引

- [组件盘点.tsv](组件盘点.tsv)（74 行，U01–U66 + M01–M08）
- [研究验证.tsv](研究验证.tsv)（12 题：Ant Design / shadcn/ui / DawnUI / WAI-ARIA / MDN / React Aria / Carbon / Semi / Fusion Next）
- [分组交付.tsv](分组交付.tsv)（A–F 六组汇总）
- [回归矩阵.tsv](回归矩阵.tsv)（20 项回归与受阻说明）
- [资产与性能.tsv](资产与性能.tsv)（开工与交付字节及 Chromium 5 样本冷/暖中位数）
- [迁移候选.tsv](迁移候选.tsv)（业务模板只读盘点与下一轮迁移边界）

## 资产预算与验证汇总

- **通用后台主包 `admin-ui.bundle.min.js.gz`**：`88,844 B` → `89,251 B`（**+407 B**，占 3 KiB 预算的 13.2%）。
- **按需懒加载 `upload_queue.js.gz`**：`2,537 B`（实测 6 场景仅上传队列页请求，其余 5 场景零请求）。
- **样式 `ui.min.css.gz`**：`15,865 B` → `17,239 B`（+1,374 B）；**`editor.css.gz`**：`23,084 B` → `23,395 B`（+311 B）。
- **全量指定门禁均退出 0**：`assetbuild -check`（371 项）、`check-assets-fresh.sh`、`jet-html-data -check`、`check-jetcheck.sh`、`check-ts-typecheck.sh`、`check-js-controls.sh`（73 文件 / 390 用例全过）、`check-write-attributes.sh`、`check-write-fields.sh`、`check-write-combinations.sh`、`check-i18n-keys-seeded.sh`、`git diff --check`。
- **Go 定向测试全过**：`pkg/view/...`、`cmd/ui-showcase`、`cmd/jetcheck`、`cmd/jet-html-data`、`internal/templates`、`pkg/builder/editor`、`pkg/builder/components/matrixdigits`。
- **Playwright Chromium 151 矩阵**：6 个第四期场景 × 5 种环境（320 / 768 / 1440 浅色 / 1440 暗色减动效 / 200% 缩放）= **30/30** 零横向溢出、零 JS 报错、零 4xx/5xx。

## 遗留风险与受阻项

- **跨浏览器**：本机 Playwright 未安装 Firefox / WebKit 二进制（`Executable doesn't exist`），未标通过。
- **真实工作台端到端与隔离数据库**：按任务边界未连接现有业务库，未启动带隔离 DB 的完整后台/工作台真实写入与撤权读回。
- **业务模板迁移**：本期按边界只读盘点，未批量替换业务模板，候选范围见 [迁移候选.tsv](迁移候选.tsv)。
- **三期历史待办**：独立跟踪，未在本期返工。
