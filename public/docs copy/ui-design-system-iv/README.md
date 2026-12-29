# go_wp UI 第四期 · 公共控件与开发体验（返工收口版）

本目录六张 TSV 已按复验包 `原始任务/` **原列、原编号、原问题**完整重建并逐行填写实测证据，**不覆盖** `docs/ui-design-system-iii/` 下任何历史文件。

## 基线与提交映射

- **开工基线 HEAD**：`69368a8af`（保留工作区已有 [enhance.ts](../../pkg/builder/components/matrixdigits/enhance.ts) 两处 `var` → `const` 修复，未覆盖、未夹带提交）。
- **本轮本地提交序列**（均未推送）：
  - `0ad20b9a7` — A 组：`.input-group` / `.form-fieldset` / `.repeat-rows`；`dirty_guard.ts` reset 同步；`order_lines.ts` 克隆行唯一 ID。
  - `50d632ef9` — B 组：新增公共 `upload_queue.html` 与按需懒加载 `upload_queue.ts`。
  - `b38548aa8` — C 组：`daterange.ts` 按 `locale()` 隔离缓存、非法顺序保留输入并提示；`auto_filter.ts` 增加 `refreshSeq` 防迟到覆盖。
  - `3f1064f8c` — D 组：新增 `data_display.html` 与四组合权限真实 Jet 表格渲染夹具。
  - `b49855306` — E 组：对齐 `editor.css` 检查器 2px `:focus-visible` 与 `--sky-c-border-input`，新增真实 `inspector_panel.html` 渲染与零后台泄漏测试。
  - `656a5bdcc` — F 组：扩展 `cmd/ui-showcase` 六个第四期交互场景、剪贴板降级、最小源码编译测试与 17 条 `common.json` 短词条种子。
  - `acbee260d` — 门禁修复：`--sky-c-primary` 兜底统一为浅色真值 `#3d444f` 并登记 19 个新增公共类至 `cssUnusedAllowed`。
  - `d9fdfe446` — 初版六张 TSV 与 README。
  - `4d50f9b83` — **复验必修 B/F**：
    - `upload_queue.ts`：默认传输严格对齐 `request.ts` `readJSON`（同源、`redirect: 'error'`、拒 `X-UI-Action`、要求 `application/json`、`body.code === resp.status`、字符串 `message`、对象 `data`、可选 `data.id`）；每次尝试动态读取 `data-uq-action` / 字段名（不篡改在途请求）；所有入口统一校验 `maxBytes`（超限 1 字节零请求、`retryable=false` 禁重试，仅可移除）。
    - `upload_queue.html`：`fieldName` 留空默认跟随原生 `input[name]`，新增可选 `requireId`。
    - `cmd/ui-showcase/main.go`：模拟上传端点改用限量流式 `r.MultipartReader()`（5 MiB 上限、零落临时文件），拒绝空 POST（415）、缺文件/非法字段（400）、超限（413），严格返回 JSON `{code, message, data}`。
    - `compile_iv_test.go`：扩为 19 项 `minimal` + 19 项 `source` 全量独立编译渲染校验，并重测空上传拒绝与 5 MiB 边界。
    - `.gitignore`：仅暂存并提交 `assetbuild` 托管的 `upload_queue.js` 与 `upload_queue.js.gz` 两行。
  - `e6f6586a0` — **复验 E 组补证**：补充 `inspector_panel.html` 空选中态、条件隐藏 `hidden`、分段单选 `role="radiogroup"` 渲染校验。

## 六张 TSV（严格对齐 `原始任务/`）

- [组件盘点.tsv](组件盘点.tsv)（74 行 × 14 列，U01–U66 + M01–M08）
- [研究验证.tsv](研究验证.tsv)（14 行 × 13 列，R01–R14）
- [分组交付.tsv](分组交付.tsv)（6 行 × 14 列，A–F）
- [回归矩阵.tsv](回归矩阵.tsv)（44 行 × 11 列，A01–G08）
- [资产与性能.tsv](资产与性能.tsv)（10 行 × 16 列，P01–P10）
- [迁移候选.tsv](迁移候选.tsv)（6 行 × 12 列，M01–M06）

## 复现入口与关键数据

- **启动展示页**：`go run ./cmd/ui-showcase -addr 127.0.0.1:18080`
- **复验上传脚本**：`node --test <解压目录>/upload.test.cjs`（针对 `127.0.0.1:18947` 已 **4/4 通过**）
- **资产字节**：
  - `admin-ui.bundle.min.js.gz`：`88,844 B` → **`89,251 B`（+407 B，预算 ≤ +3,072 B，占比 13.2%）**
  - `upload_queue.js.gz`（按需懒加载，无控件页 0 B）：`3,139 B`
  - `ui.min.css.gz`：`15,865 B` → `17,239 B`（+1,374 B）
  - `editor.css.gz`：`23,084 B` → `23,395 B`（+311 B）
- **迁移判断**：**修复上传并核对真实 `/api/media/upload` 适配器（`data.id` / `category_id` / CSRF）前，暂缓 `media_upload.html` 迁移**。其余 A/C/D/E 公共能力按单文件边界分批启动。

## 遗留阻塞与跳过项

- **G06（跨浏览器）**：本机 Playwright 未安装 Firefox / WebKit 二进制（`Executable doesn't exist`），仅 Chromium 151 完成实测。
- **E04 / P07 / P10（隔离 DB 工作台与整站离线发布包）**：按任务边界禁止连接现有业务库，未启动完整工作台 DB 会话与 `L10n slot_list` 联调。
- **P09**：6 个第四期场景各 10 轮重挂功能与无泄漏已验证通过，未单独采集耗时基线。
