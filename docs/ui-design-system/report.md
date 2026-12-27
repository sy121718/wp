# go_wp 公共 UI 设计系统与微交互专项报告

- 启动基线提交：`7436198a57f81516c8334b3e8ef2c6f3d812aeac`（`main` 分支）
- 验证浏览器：`Chrome/158.0.8127.88`（Puppeteer Core，headless）
- 源 TSV 说明：任务书提及“随附两份 TSV”，但本会话与仓库均未附带源 TSV 文件。已按本仓真实路径、消费者、运行入口与五项核验补建：[shadcn-66-audit.tsv](shadcn-66-audit.tsv) 与 [dawnui-audit.tsv](dawnui-audit.tsv)。

## 1. 展示页启动命令

```bash
go run ./cmd/ui-showcase
# 默认仅监听回环地址：http://127.0.0.1:18080/
```

- 零数据库、零生产路由挂载、不引入第三方运行时；`showcase.css` 与 `showcase.js` 独立于生产 `staticRoots`。
- 支持 `?q=` 搜索、`?cat=` 分类、`?beh=` 行为、`?item=` 单项预览、`?theme=light|dark`、`?palette=mono|olive|cobalt|amber|violet`、`?lang=zh-CN|en-US`、`?motion=auto|reduce`，以及可复制的分享链接与同源 HTML/Jet 源码。

## 2. 拆包与首包决策

- `internal/templates/src/js/admin-ui-bundle.ts` 直接导入 57 个模块；10 个微交互单文件源码体积仅约 `1.2–2.4 KB gz`（如 `split_button` 1,938 B、`guarded_switch` 1,963 B、`reset_dot` 1,987 B、`push_range` 1,301 B、`aspect_lock` 1,330 B、`privacy_mask` 1,230 B）。
- 决策：**保留现状打包，不将 1–2 KB 小模块拆成额外冷启动 HTTP 请求**；大体积低频控件继续走既有 `WBUI.lazy`。
- 产出体积对比（`go run ./cmd/assetbuild`）：
  - `theme.min.css`：`155,650 B / 27,392 B gz`（基本持平，较基线 `-10 B gz`）
  - `ui.min.css`：`91,160 B / 15,838 B gz`（较基线 `+825 B gz`，来源：新增 `.radio`、`.ui-switch`、`.ui-separator`、`.ui-spinner`、`.wbs:has(...)` 尺寸继承与交互边框/减动效样式）
  - `admin-ui.bundle.min.js`：`268,376 B / 80,582 B gz`（较基线 `+1,808 B gz`，来源：弹层栈/popover 清理、四个微交互取消/禁用/乱序/touch 保护加固）

## 3. 五样本中位数性能前后对比（Chrome/158.0.8127.88）

测量方法：固定同机、同浏览器、同测试夹具（`scripts/browser-perf/fixture.go.tmpl` 临时覆盖修复 `/workbench/outline` 缺失 `BindViews()` 的既有问题，不修改仓内脚本），每种场景冷/热各测 5 次取中位数。

| 场景 | 请求数（前→后） | 传输 gzip 字节（前→后） | readyMs（前→后） | longTasks | 说明 |
|---|---:|---:|---:|---:|---|
| `list-cold` | 5 → 5 | 135,248 → 137,891（+2,643 B） | 120.8 → 135.6 | 0 → 0 | 请求数不变；字节增量来自新增控件 CSS 与 4 个场景边界加固 |
| `list-warm` | 1 → 1 | 6,422 → 6,404（-18 B） | 114.1 → 101.7 | 0 → 0 | 缓存复访基本持平 |
| `drawer-cold` | 1 → 1 | 1,459 → 1,462 | 55.7 → 59.6 | 0 → 0 | `nodesDelta=0`, `listenersDelta=0`（无泄漏） |
| `drawer-warm` | 1 → 1 | 1,459 → 1,462 | 57.2 → 57.1 | 0 → 0 | `nodesDelta=0`, `listenersDelta=0`（无泄漏） |
| `canvas-cold` | 32 → 32 | 719,067 → 721,727（+2,660 B） | 363.3 → 335.7 | 0 → 0 | `previewStarts=1`, `previewAborts=0` |
| `canvas-warm` | 8 → 8 | 135,210 → 135,209 | 283.9 → 283.3 | 0 → 0 | 基本持平 |
| `edit-cold` | 3 → 3 | 20,434 → 20,433 | 385.9 → 389.8 | 0 → 0 | 基本持平 |
| `plain-cold`（无交互访客页） | 1 → 1 | 1,411 → 1,411（+0 B） | 33.8 → 41.9 | 0 → 0 | 0 脚本、0 后台专用资产 |
| `plain-warm` | 1 → 1 | 1,411 → 1,411（+0 B） | 35.4 → 36.6 | 0 → 0 | 0 脚本、0 后台专用资产 |
| `gallery-cold` | 3 → 3 | 6,347 → 6,345 | 58.8 → 51.7 | 0 → 0 | 基本持平 |

> 本次改动为视觉与交互可靠度补齐，未作“性能大幅提升”宣称；所有数值为实测 5 次中位数，增量来源已列出。

## 4. WCAG 2.1 对比度测量（Python 相对亮度脚本，共 97 项，失败 0）

- 浅色 mono：正文/卡片 `17.56:1`，辅助文字 `5.71:1`，输入边框 `--c-border-input`（`#89898e`）`3.48:1`（≥3.0），主色 `15.30:1`，危险 `5.63:1`，成功 `6.47:1`，警告 `6.73:1`。
- 暗色 mono：正文/卡片 `14.93:1`，辅助文字 `6.88:1`，输入边框（`#85858c`）`4.44:1`（背景 `5.02:1`），主色 `10.62:1`，危险 `7.67:1`，成功 `8.21:1`，警告 `8.75:1`。
- 浅色/暗色色板主色文字对浅底：`olive` `5.85 / 6.87`，`cobalt` `6.25 / 6.27`，`amber` **`5.04`（原 `4.34` 已修复）`/ 6.93`**，`violet` `6.03 / 6.58`。
- `ui.css` 浅色兜底值：边框 `#89898e` `3.48:1`，危险 `#b42328` on `#f7eded` `5.70:1`，已保存 `#08633e` `7.33:1`，占位符 `#66666b` `5.71:1`，提示 `#59595e` on `#f4f5f6` `6.38:1`。
- 例外记录：`--c-border-strong`（浅 `1.67:1` / 暗 `2.06:1`）仅作非交互装饰分隔线使用，交互控件边界已统一迁至 `--sky-c-border-input`。

## 5. 既有问题单列（不在本专项范围，未修改）

1. `bash scripts/check-ts-typecheck.sh`：在基线 `7436198a5` 已存在 2 处错误：`pkg/builder/components/matrixdigits/enhance.ts:139-140`（`TS18047: 'topB'/'botB' is possibly 'null'`）。`tsconfig.declarations.json` 与本专项编辑的全部 TS 文件零错误。
2. `scripts/browser-perf/fixture.go.tmpl`：未给 `/workbench/outline` 绑定 `.Fragment()` / 重调 `BindViews()`，直接运行会返回 500。测量时使用 scratch 临时 overlay 修复，未改动仓内脚本。
3. 未修改业务页面模板目录（保留工作区启动前与并行会话的 `internal/templates/admin/**` 及 `.gitignore` 变更）。

## 6. 未完成项与原因

- 未对现有业务页面批量替换为新 `ui/*.html` 块（任务书明确无需批量替换，且避免与并行会话冲突）。
- 仅在 `cmd/ui-showcase` 与回归测试中验证了 4 个微交互场景（采用回环内存模拟端点，未连接真实业务数据库写入）。
- 冷门目录项（Avatar / Breadcrumb / Command / Context Menu / Kbd / Charts / 3D 等）已按任务书要求在对照表中明确标为 `暂缓` 或 `不适用`。

## 7. 第一期复验整改记录（基于 bb73c3026）

1. **乐观开关终态锁定（`pkg/view/ui/src/js/ui/guarded_switch.ts`）**
   - 复现：旧实现仅比对 `detail.seq !== activeSeq`，未记录 `inFlight` 状态，也未阻止显式序号请求被无序号回调结算，导致 `pending(31) -> cancel(31) -> ok(31, true)` 会重新选中并置 `data-switch-state="ok"`。
   - 修复：新增 `inFlight` 与 `activeExplicitSeq` 状态；仅当前在途请求允许一次终态结算（`cancel`/`ok`/`fail` 或 `dispose` 后均置 `inFlight=false`）；显式序号请求拒绝无序号或非有限数值序号回调。
   - 核查全仓发送方：仅 `cmd/ui-showcase/templates/showcase.js` 与测试文件派发 `wbui:switch-*`，无业务代码发送方；保留原生 checkbox 表单提交语义。
   - 回归验证：已在 `pkg/view/ui/assets/js/ui/design-system-browser.test.cjs` 先复现失败再修复通过（覆盖 `cancel->ok` 同序号、A 慢 B 快、`ok->fail` 重复、显式序号拒无序号、销毁重挂、无序号重复及正常重试）。

2. **`.gitignore` 受管区漂移（`/pkg/view/ui/assets/js/ui/vernier.js.gz`）**
   - `vernier.ts` 改动后预压缩产物达到阈值，`go run ./cmd/assetbuild` 在 `# BEGIN assetbuild` / `# END assetbuild` 受管区新增 `/pkg/view/ui/assets/js/ui/vernier.js.gz`；已单独暂存提交该受管区改动，未提交任何 `.gz` 压缩产物。
   - 通过隔离 `git archive` 新检出验证 `go run ./cmd/assetbuild && go run ./cmd/assetbuild -check && git status --short` 零漂移。

3. **展示页英文补齐与最小/组合源码**
   - `cmd/ui-showcase/{catalog.go,main.go}` 与全部 12 个 `demos/*.html`、`drawer_demo.html`、`showcase.html`、`showcase.js` 完成中英文切换（`?lang=en-US` 经 `cmd/ui-showcase/main_test.go` 全项零中文泄漏验证，剔除源码展示块本身与语言切换选项“中文”）。
   - 每项新增独立可复制的“最小写法”代码块（`Minimal`），与“实时组合源码（与上方示例同源）”并列展示。

4. **对照表结构修订**
   - `shadcn-66-audit.tsv` 严格按 66 项交回（含 `Direction`、`Toast` ← `Sonner` 显式映射，及 `Attachment`、`Bubble`、`Code Block`、`Marker`、`Message`、`Message Scroller`、`Questionnaire`、`Trace` 评估）；8 个额外自有控件拆至 [extra-gowp-controls.tsv](extra-gowp-controls.tsv)。
   - `dawnui-audit.tsv` 明确区分“附表 8 模块”、“核心运行时”、“其余微模块”与“11 类”，补齐测试路径、真实生产消费者、加载入口，并区别真实页面与展示夹具。

5. **性能夹具临时修正（本次复验未重跑性能基准）**
   - 原始样本路径：`/home/sky/.gemini/antigravity/brain/80bd1a90-edd9-4e21-b97f-772cf3729f88/scratch/perf-before-real/raw.json` 与 `.../scratch/perf-after/raw.json`。
   - 复现命令：`python3 .../scratch/measure-baseline.py` 与 `python3 .../scratch/measure-after.py`（通过 `go test -overlay=... ./internal/module/workbench/inbound/http -run '^TestBrowserPerf$' -v -count=1` 注入临时覆盖）。
   - `scripts/browser-perf/fixture.go.tmpl` 临时修正差异：

```diff
--- scripts/browser-perf/fixture.go.tmpl
+++ fixture-fixed.go.tmpl
@@ -82,7 +82,8 @@
     r.GET("/api/content/collections", func(c *web.Ctx) {
         c.JSON(200, map[string]any{"code": 200, "data": map[string]any{"collections": []any{}}})
     })
-    r.POST("/workbench/outline", (&Handle{}).OutlineTree)
+    r.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
+    must(r.Group("/workbench").BindViews())
     r.GET("/canvas", func(c *web.Ctx) {
```
