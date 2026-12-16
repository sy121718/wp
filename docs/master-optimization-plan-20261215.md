# go_wp 全栈与核心构建器升级执行总方案（第三方交付版 · 2026-12-15）

> **用途**：本方案书直接面向第三方研发团队或编码 Agent 执行。所有架构取舍已由项目负责人拍板定案，**执行方无需自行猜测或重新设计方向**，严格按任务卡（`W1-01` ～ `W5-02`）逐卡开发、逐卡验收、逐卡独立提交。
> **全仓唯一架构规则源**：`AGENTS.md`（动手前必通读）。

---

## 一、已拍板的四项核心架构决策（执行方不得偏离）

1. **执行批次顺序**：先做 **第一批（P0 安全/正确性/卡顿止血）** → **第二批（性能减重、管线合一与 CWV）** → **第三批（组件体系与画布体验升级）** → **第四批（主题系统现代化升级）** → **第五批（后台全局交互与架构债务收口）**。
2. **访客静态页资产架构（兼顾 Google 单次抓取完整性与真实访客 CWV）**：
   - 采用 **「HTML + 关键视觉 CSS 内联，交互运行时 JS 内容寻址外链 `defer`」混合架构**：
     - **保持内联**：完整 SSR HTML 正文、`<head>` SEO 元信息、JSON-LD 结构化数据、`ThemeVarsCSS` 与当前页组件 `CSS`（通常仅 3~15KB）**继续 100% 内联在 HTML 中**。确保 Googlebot 仅需 **1 次 HTTP 请求**即可拿到全部文本、链接、结构化数据与完整首屏视觉布局（零 FOUC、零额外渲染阻塞请求）。
     - **改为外链 `defer`**：正式发布（`CompileModePublish`）时，将与 SEO 内容无关的交互运行时脚本（`htmx.min.js` + `wp-htmx.js` + `site-data.js` + `site-commerce.js` + `track.js` + `enhance.js`，约 81KB）按内容 SHA-256 写出至发布存储公共池 `/_assets/js/<sha256-16>.js`（同步生成 `.gz`/`.br`），HTML 底部仅输出 `<script defer src="/_assets/js/<sha256-16>.js"></script>`（纯静态无交互页不输出 `<script>`），响应头配 `Cache-Control: public, max-age=31536000, immutable`。
     - **预览态保持单文件**：编辑器/只读预览（`PreviewReadOnly == true`）仍保持脚本内联，确保 `iframe` 预览单响应自包含。
3. **后台预览脚本安全策略**：在 `PreviewReadOnly`（所有后台画布与只读预览编译）模式下，**直接剥离站点级自定义 `HeadScripts` 与 `BodyScripts`**（置空，不输出到预览 HTML），并将站点自定义脚本写入权限从普通 `project:update` 拆分为独立高权限码。
4. **产品力演进优先级**：止血与性能收敛完成后，**先升级组件体系与画布编辑体验（Wave 3），再升级主题系统（Wave 4）**。
5. **已先行就绪的模板引擎与契约底座（第三方直接复用，切勿重复造轮子）**：
   - `pkg/view/engine`（`tag_sugar.go` / `eval.go` / `funcs_view.go`）已完成编译期 1:1 保行号语法糖升级并接通 `cmd/jetcheck` 与全部 i18n 门禁：支持 `<x-list-filter>` / `<x-list-card>` / `<x-card>` / `<x-table>` / `<x-form>` / `<x-drawer>` / `<x-field>` / `<x-modal>` / `<x-bulk-bar>` / `<x-search>` / `<x-segmented>` / `<x-multiselect>` / `<x-select>` / `<x-filter-reset>` 与块级 `<x-slot:...>`（无需手写 `{{import}}`、`*Open/*Close` 或 `slotRaw(sprintf(...))`），支持 `:attr="expr"`（`:href/:src/:action` 自动包 `safeURL`）、`t="key"` 与 `t:attr="key|中文兜底"`、`x-if="cond"` 以及缺键安全的 `??`。
   - `internal/module/admin/contract` 已新增 `AdminBasicReader.AdminsByIDs` 批量轻量读口；黄金样板页 `internal/templates/admin/ai/sessions.html` 与 `docs/ui-components.md` 第零节已落地验收通过，后续涉及后台模板编写或迁移（尤其是 `W5-01`、`W5-03`）一律以该样板为准。

---

## 二、第三方执行红线与交付规范（每张任务卡强制适用）

1. **严禁双轨与兼容层**：旧形状有问题直接改掉并同步更新调用方与测试，**禁止**留下 `Legacy*`、`V2`、适配包装或注释掉的死代码。
2. **严守分层边界（`AGENTS.md`）**：
   - **Jet 定义界面，Go 不写界面**：禁止在 Go 中用 `strings.Builder`/`fmt.Sprintf` 拼接 HTML 标签、内联 `style` 或中文 UI 句子；禁止从 Controller 向 Service 传递翻译闭包。
   - **取词唯一维护源**：新增或迁移系统词条只准写入 `public/lang/{zh-CN,en-US}/<module>.json`（**严禁写 SQL 种子**）；词条 key 必须是 **1–15 位纯 ASCII 字母数字（首字符字母，禁含 `.`、`_`、`-`）**。
   - **请求绑定唯一入口**：只准走 `pkg/binding` 的 `Form/JSON/Query` 或 `ParseForm/ParseJSON/ParseQuery`（上传除外）。
   - **前端资产构建**：凡修改 `pkg/builder/editor/src/**`、`internal/templates/src/**`、`pkg/view/ui/assets/**` 或任何组件 `.ts`/`.css`/`.jet`，提交前**必须运行** `go run ./cmd/assetbuild`（涉及组件增改还需跑 `go run ./cmd/gen-components` 与 `go run ./cmd/workbench-contracts`）。
3. **测试与门禁服务于代码，严禁「代码迁就简陋测试」**：
   - **生产代码的可读性与人体工学优先**：当某个存量测试（例如粗糙正则计数、漏扫 `pkg/view/ui/templates` 目录的词条测试、或手搓残缺 `map[string]any` 的假测试夹具）迫使生产代码写成反人类形态（如拆成 `Open/Close` 宏、在生产模板塞 `isset(...)` 伺候假 `map`、或在每个调用点重复传固定默认 `t(...)` 文案）时，**必须去升级测试和扫描器（改用真实 AST 解析、补齐扫描目录、改用真实强类型 DTO 结构体夹具），绝不允许扭曲生产代码去迁就简陋测试**（但不得删减测试原本要守护的真实业务/安全断言）。
4. **提交与门禁纪律**：
   - 每张任务卡独立 1 个（或按子项拆分的独立）Git Commit，Commit Message 带任务卡编号（例：`fix(builder): W1-01 补齐主题按钮字段安全校验并修复动效单位拼接`）。
   - **禁止**使用 `git add -A` 或 `git add .`（防止误提交本地二进制或临时文件）；**禁止**修改历史提交。
   - 每张卡提交前必须通过该卡的专属验收命令，且不得破坏全仓公共门禁：
     ```bash
     go build ./... && go vet ./...
     bash scripts/check-all.sh
     ```

---

## 三、任务总览与并行依赖矩阵

| 批次 | 任务卡 | 主题 | 工作量 | 前置依赖 | 可并行组 | 状态 |
|---|---|---|---|---|---|---|
| **Wave 1** | `W1-01` | 主题 `<style>` 闭合存储型 XSS 封堵与 `200msms` 修复 | S (0.5d) | 无 | A | ✅ 已完成 (754cc8c50) |
| **Wave 1** | `W1-02` | 预览剥离自定义脚本、脚本独立权限与 `JsonSafe` 修复 | S (0.5d) | 无 | A | ✅ 已完成 (e12dff9bc) |
| **Wave 1** | `W1-03` | 访客静态面私密页 `public` 缓存泄漏与内部 JSON 暴露封堵 | S (0.5d) | 无 | A | ✅ 已完成 (d03afd654) |
| **Wave 1** | `W1-04` | `Presentation` 补 `guard.json`、先账本后切链与废除 `Publisher.pages` | M (1.5d) | 无 | A | ✅ 已完成 (dc8b7643c) |
| **Wave 1** | `W1-05` | 组件 DOM/崩溃/安全止血（`container` / `collectionloop` / `mobileToolbar` / `globalref` / `button`） | M (1.5d) | 无 | A | ✅ 已完成 (4d4a67459) |
| **Wave 1** | `W1-06` | 画布卡顿风暴切断（`geometryField`）、`navPanel` 丢修改与参考线丢失修复 | M (1d) | 无 | A | ✅ 已完成 (6124aafd6) |
| **Wave 1** | `W1-07` | 后台与全局安全止血（批量改价越权 / mock 支付 / `dev-login` / 限流 / 可信代理 / MCP / SSRF） | M (1.5d) | 无 | A | ✅ 已完成 (7a6cfcfc0) |
| **Wave 2** | `W2-01` | 访客页「HTML+CSS 内联 + 运行时 JS 内容寻址外链 `defer`」与 `/static` 缓存修复 | M (2d) | `W1-03`,`W1-04` | B | ✅ 已完成 (f390fa734) |
| **Wave 2** | `W2-02` | 访客页 CWV / SEO / A11y / `@global` CSS 合并修复 | M (2d) | `W1-05` | B | ✅ 已完成 (f7feeeb4f) |
| **Wave 2** | `W2-03` | 产物定时 GC、全局块精准失效、多语 `stale`、异步 Sitemap/Feed 与 `NodeCache` 前移 | M–L (2.5d) | `W1-04` | B | ✅ 已完成 (4c57b361d) |
| **Wave 2** | `W2-04` | 数据库索引、`ListDrafts` 下推、页面 SQL 分页、访客未命中索引与打点批量写 | M (2d) | 无 | B | ✅ 已完成 (0bdddbbd7) |
| **Wave 3** | `W3-01` | 81 组件契约统一 `Atom[P]`、Palette 元数据驱动、脚手架重写与轮播/灯箱合并 | L (3.5d) | `W1-05`,`W2-02` | C | ✅ 已完成 (5c1604d9f) |
| **Wave 3** | `W3-02` | 全局块升级真组件（Variants / 类型化 Props / Slots）与 `collectionLoop` 自由卡片 | L (4d) | `W3-01` | D | ✅ 已完成 (4924b34d2) |
| **Wave 3** | `W3-03` | 画布单节点编译、增量撤销栈、全实体乐观锁与离开未保存守卫 | M–L (3d) | `W1-06` | C | ✅ 已完成 (2c40cd9e3) |
| **Wave 3** | `W3-04` | 画布多选对齐、`rAF` 手势、视口拉宽缩放、`inspector.go` 迁回 Jet 与 TS 取词 | L (3.5d) | `W3-03` | D | ✅ 已完成 (95f529ccb) |
| **Wave 4** | `W4-01` | 主题派生色阶链、站点 `space/fs` 令牌输出、WCAG 对比度校验与去除逐页写快照 N+1 | M (2d) | `W1-01`,`W3-01` | E | ✅ 已完成 (e7b13a9e1) |
| **Wave 4** | `W4-02` | 站点原生暗色模式（`colors.dark` + 切换器）与自托管流体排版字体 | M–L (2.5d) | `W4-01` | F | ✅ 已完成 (01794b078) |
| **Wave 4** | `W4-03` | 8+ 精品主题预设、完整恢复默认、JSON 导入导出与主题面板去 Go 化 | M (2d) | `W4-01` | F | ✅ 已完成 (7b911b30c) |
| **Wave 5** | `W5-01` | 后台 `Ctrl/⌘+K` 命令面板、导航 A11y、常驻脚本合并与 `form_shell`/`table_shell` 收敛 | M (2.5d) | 无 | G | ✅ 已完成 (a540a8c73) |
| **Wave 5** | `W5-02` | 分层违规新门禁（`*PageResp`）、MCP 复用 DTO、上帝 Service 拆分与薄弱模块补测 | L (4d) | 无 | G | ✅ 已收口 (c18306e23) |
| **Wave 5** | `W5-03` | 后台模板人体工学治理与「代码迁就测试」历史债清退（废 `Open/Close`、清 `isset`、补 `ByIDs`） | M–L (3d) | `W5-01` | G | ✅ 已收口 (c18306e23) |

> **Commit SHA 勘误**：W1-06、W1-07、W2-01、W2-03、W2-04 五个历史「标记完成」提交说明括号内误写了相邻标记提交 SHA；对应**代码提交**以总表登记为准：W1-06 `6124aafd6`、W1-07 `7a6cfcfc0`、W2-01 `f390fa734`、W2-03 `4c57b361d`、W2-04 `0bdddbbd7`。

---

## 四、分批详细实施规格书

---

### 第一批（Wave 1）：P0 止血与正确性/安全闭环

#### `W1-01`｜主题 `<style>` 闭合存储型 XSS 封堵与动效令牌修复
- **定位与根因**：
  1. `pkg/builder/theme_settings.go:605-614` 的 `ValidateThemeSettings` 漏验 `Button.{BorderWidth, BorderStyle, BorderColor, Shadow}`，而 `:362-365` 的 `themeVars()` 原样输出到 `document.jet:15` `{{ .ThemeVarsCSS | unsafe }}` 的 `<head><style>` 内；且 `pkg/builder/settings.go:214-218` 的 `validateSettings` 只验了 `s.ThemeOverride` 未验 `s.Theme`。传入 `red;}</style><script>...` 即可触发存储型 XSS。
  2. `theme_settings.go:402-404` 对 `m.TransitionDuration` 无条件拼接 `+"ms"`，而预设 `internal/module/project/service/theme_presets.go:30,38` 与后台选项本身已存 `"200ms"`/`"300ms"`，产出非法 `--sky-tr-duration: 200msms`；`ThemeMotion.ReducedMotion`（`:249`）为无消费死字段。
- **修改步骤**：
  1. 在 `ValidateThemeSettings` 补齐 `Button.BorderWidth`、`Button.BorderStyle`、`Button.BorderColor`、`Button.Shadow` 的校验（其中 `Shadow` 若允许档位名或安全 CSS 值，统一过 `isSafeCSS`）。
  2. 在 `pkg/builder/settings.go` 的 `validateSettings` 中补齐 `if s.Theme != nil { ValidateThemeSettings(s.Theme) }`。
  3. 在 `themeVars()` 的 `add := func(name, val string)` 内部增加防御性兜底：若 `!isSafeCSS(val)`（`shadowValueOf` 展开后的多段阴影走专用安全白名单校验或拆段 `IsSafeCSSValue`），拒绝写入输出切片，确保任何绕过校验的脏数据都不可能拼出 `</style>`。
  4. 修复 `TransitionDuration`：若值已以 `"ms"` 或 `"s"` 结尾则原样使用，仅纯数字时补 `"ms"`；删除无用的 `ThemeMotion.ReducedMotion` 字段（保留 `ReducedMotionCSS()` 恒输出）。
- **验收**：
  - 新增单测：向 `Button.BorderColor` 与 `PageSettings.Theme.Button.Shadow` 注入 `red;}</style><script>alert(1)</script>`，`ValidateThemeSettings`、`ValidatePage` 必须返回错误，且直接调 `ThemeVarsCSS` 也绝不包含 `</style>`；预设套用后输出合法 `--sky-tr-duration: 200ms`。
  - 命令：`go test -race -count=1 ./pkg/builder/... ./internal/module/project/...`

---

#### `W1-02`｜后台预览剥离自定义脚本、站点脚本独立权限与 `JsonSafe` 修复
- **定位与根因**：
  1. `pkg/builder/builder.go:821-824,851-852` 在 `c.PreviewReadOnly` 时清空了 `tracking` 和 `ga4Head`，却保留了 `HeadScripts` 和 `BodyScripts`；工作台画布 `/workbench/preview` 等在后台同源无 `sandbox` 渲染，低权限运营写入脚本后可在超管预览时同源执行提权。
  2. `pkg/utils/json_safe.go:7` 将 `<!--` 替换为 `<\!--`，而 `\!` 在 JSON 规范中是非法转义，文档含 `<!--` 时前端 `JSON.parse` 直接崩溃；同时 `internal/module/workbench/inbound/http/canvas_preview_handle.go:252-254` 的实例编辑页漏调 `utils.JsonSafe`。
- **修改步骤**：
  1. 在 `pkg/builder/builder.go` 的 `RenderDocument` 中，当 `c.PreviewReadOnly` 为 `true` 时，将 `HeadScripts` 与 `BodyScripts` 一并置为 `""`（按决策 3 彻底剥离）。
  2. 将工程站点自定义脚本（`headScripts` / `bodyScripts`）的修改从普通 `project:update` 拆出独立高权限码（在 `public/schema/tables/sys_permission.sql` 与 `sys_casbin_rule.sql` 登记新权限码并默认仅赋超管角色，遵循 `.agents/skills/auth-and-site-face/SKILL.md`）。
  3. 修改 `pkg/utils/json_safe.go`：废除非法 `<\!--` 替换，改为合法 JSON Unicode 转义（将 `<` 转为 `\u003c` 或将 `</` → `<\/`、`<!--` → `\u003c!--`），并在 `canvas_preview_handle.go:252-254` 对 `Document` / `Meta` / `Schemas` 统一包裹 `utils.JsonSafe`。
- **验收**：
  - 单测验证：① `PreviewReadOnly=true` 编译含 `HeadScripts`/`BodyScripts` 的页面时输出不含自定义脚本，正式发布（`CompileModePublish`）正常输出；② 含 `</script>` 与 `<!-- comment -->` 的 JSON 经 `utils.JsonSafe` 后可被标准 `json.Unmarshal` 100% 还原且不含裸 `</script>` 或 `<!--`。
  - 命令：`go test -race -count=1 ./pkg/utils/... ./pkg/builder/... ./internal/module/workbench/... ./public/test/workbench/...`

---

#### `W1-03`｜访客静态面私密页 `public` 缓存泄漏与内部 JSON 暴露封堵
- **定位与根因**：
  1. `internal/middleware/builtin/access_guard.go:147-149` 在 `GuardAllows` 放行会员页/密码页时未设置 `Cache-Control`，导致下游 `site_cache.go:36-53` 写入 `public, max-age=60, stale-while-revalidate=300`，CDN 会缓存私密页并泄露给未登录访客。
  2. `access_guard.go:102-105` 黑名单只拦了 `guard.json`/`guard.html`，导致产物目录内的 `manifest.json`（含内部 UUID、依赖清单、表单契约）和 `redirect.json` 可被外网直读；且 `site_cache.go:52` 对未命中的 404 请求也提前写了 `public, max-age=60`；明文与 `.gz` 预压缩响应共用了同一强 ETag（违反 RFC 9110）。
- **修改步骤**：
  1. 在 `access_guard.go:147` 的 `if GuardAllows(c, guard, entry)` 分支内，在 `c.Next()` 之前立即设置 `c.SetHeader("Cache-Control", "private, no-store")` 与 `c.SetHeader("Vary", "Cookie")`。
  2. 将静态产物目录访问由黑名单改为**白名单**：页面产物目录下仅允许对外服务 `index.html`（及其预压缩伴生读取）和后续 `W2-01` 的 `/_assets/**` 公开静态资源，直接请求 `/<page>/manifest.json`、`redirect.json`、`guard.*` 等内部元数据文件一律拦截返回 404 + `Cache-Control: private, no-store`。
  3. 修改 `site_cache.go`：仅当 `target.dir != ""` 且定位到合法公开产物时才设置 `public` 缓存头与弱 ETag `W/"<hash>"`（或按实际 `Content-Encoding` 区分 `"-gz"` 后缀）；未命中路径（404）不得写 `public` 缓存。
- **验收**：
  - 新增中间件单测覆盖：① 密码/会员页携带有效凭据放行时响应头必为 `Cache-Control: private, no-store`；② 请求 `/<page>/manifest.json` 返回 404；③ 请求不存在路径返回 404 且无 `public` `Cache-Control`；④ 公开页命中返回合法 `ETag` 与 `public` 缓存。
  - 命令：`go test -race -count=1 ./internal/middleware/... ./public/test/...`

---

#### `W1-04`｜发布管线合一补齐 `guard.json`、先账本后切链与废除 `Publisher.pages`
- **定位与根因**：
  1. `internal/module/presentation/service/presentation_render.go:360` 与 `presentation_publish.go:372-389` 未走 `Publisher` 而直调 `publish.NewArtifact`，跳过了 `pkg/publish/publisher.go:801-806` 的 `PageGuardEntries`——导致模板或实例覆写文档设了密码/会员守卫却**不生成 `guard.json` 裸奔公开**（违背 `AGENTS.md` 不变量 2）；且事务循环内先调 `s.activate` 切磁盘软链、后调 `s.registerRouteTx` 验路由冲突，回滚时产生半发布。
  2. `pkg/publish/publisher.go:326-328` 的单例内存表 `Publisher.pages` 仅按 `pageID` 索引（不区分 `lang` 且永不淘汰），多语种同页或人工与后台 worker 并发发布时互相覆盖 `StagedHash/Path/Version`。
- **修改步骤**：
  1. 在 `pkg/publish` 抽离**无状态产物封包函数**（统一接收编译输出 + `PageSettings.Access` 守卫元数据 → 自动生成 `index.html`、`guard.json`、`guard.html`、`manifest.json` 并落盘 `ArtifactStore`），让手工 `Page` 与自动 `PresentationInstance` 100% 共用同一封包逻辑；同时补齐实例侧漏传的 `HeaderOverride` 与手工页侧漏传的 `WithCommerceSettings`。
  2. 彻底移除 `Publisher.pages` 内存 map 状态机，将 `pkg/publish.Publisher` 改为无状态编译/封包服务，所有版本与激活状态唯一以 PostgreSQL 行锁账本与 `publication_receipts` 为准。
  3. 调整 `presentation_publish.go:372-390` 顺序（对齐 `detail_batch.go`）：先在数据库事务内完成全部语种的 `registerRouteTx`、`MarkPublishedLangTx` 与回执登记并提交事务，**事务成功后再执行磁盘软链原子激活 `activate`**（若切链中途异常由既有 `publication_receipts` 对账收敛）。
- **验收**：
  - 新增集成测试：① 配置了密码/会员访问守卫的 `ContentTemplate` / `PresentationInstance` 发布后，产物目录必含 `guard.json` 且匿名访问被 `AccessGuard` 拦截；② 同一 `pageID` 并发开启 `zh-CN` 与 `en-US` 双语种构建发布，`-race` 下零串扰、零假冲突；③ 双语种中第二语种路由冲突时，第一语种磁盘软链绝不被提前切换。
  - 命令：`go test -race -count=1 ./pkg/publish/... ./internal/builder/publish/... ./internal/module/page/... ./internal/module/presentation/...`

---

#### `W1-05`｜组件 DOM 破损、脚本崩溃与构建器输入安全止血
- **定位与根因**：
  1. `pkg/builder/components/container/container.jet:1` 在 `{{ if layer.Poster }}<img ...></div>{{ end }}` 多写了一个 `</div>`，配置视频背景封面即提前闭合外层容器，所有子组件掉出容器外部。
  2. `pkg/builder/components/collectionloop/collectionloop.go:121` 未实现 `ValidateSelf`，导致循环体内所有子节点绕过 `ValidatePage`；`internal/builder/extensions/articlelist/articlelist.go:258` 漏调 `ValidateAdvanced` 且未拒收 `Children`。
  3. `pkg/builder/mobile_toolbar.go:346-348` 漏登记 `features.UseAttr("data-site-read")`，同页无其他读组件时漏注入 `site-data.js` 抛 `TypeError`；且 `mobile_toolbar.css:126` 在默认 `AutoHide=true` 时未给页面留底部 `64px` 安全内边距遮挡页脚。
  4. `pkg/builder/core/render.go:224` `MaxBlockExpandDepth=32` 无跨分支累计节点上限，无环 DAG 全局块引用可指数级放大节点致 OOM；`pkg/builder/components/button/button.go:80-85` 的 `Normal`/`Hover` 漏标 `ct:"group"` 跳过校验且异常输入在 `:491` 触发 `panic`；`pkg/builder/core/repeater.go` 未对运行时切片元素做 URL/CSS 校验（`product_gallery.jet:6,10,16` 裸出 `data-pg-src`、`video.jet:1` `poster` 漏 `safeURL`、`productselector.go:200` `safeSwatchColor` 未调 `IsSafeCSSValue`）。
- **修改步骤**：
  1. 删除 `container.jet:1` 中 `Poster` 分支多余的 `</div>`；补一个带视频+封面+子节点的 DOM 层级断言单测。
  2. `collectionloop` 改实现 `ValidateSelf` 递归校验 `node.Children`；`articlelist` 补 `core.ValidateAdvanced` 与叶子节点 `len(node.Children) > 0` 拒绝校验；`dialog.jet:2` 与 `bottomsheet.jet:2` 在 `RepeatedCopy`（非主副本）下为 `ModalID` 拼接 `DOMID` 防撞 ID。
  3. `mobile_toolbar.go:346` 补 `features.UseAttr("data-site-read")` 并把 `mobile_toolbar.jet` 纳入 `ui_feature_crosscheck_test.go`；`mobile_toolbar.css` 在启用底栏时恒留底部安全内边距。
  4. 增加单文档总节点数上限（`MaxDocumentNodes = 1500`）与渲染期/动作图跨分支累计展开节点计数器（`MaxExpandedNodes = 3000`），将 `MaxBlockExpandDepth` 收紧至 `6`。
  5. `button.Props` 的 `Normal`/`Hover` 补 `ct:"group"`，`component_css.go` 单值变量禁含 `;`，并将编译错误改为优雅降级/返回错误而非 `panic`。
  6. `ValidateSpec` 对 `AlignedRepeater` 运行时切片元素递归执行 URL/CSS tag 校验；`ControlMedia` 与 `core.IsSafeURL` 统一拦截 `//` 协议相对外链与 `javascript:`/`data:`；`product_gallery.jet` 的 `data-pg-*`、`video.jet` 的 `poster` 全部包 `safeURL`；`safeSwatchColor` 统一走 `core.IsSafeCSSValue` 并禁 `url(`。
  7. 运行 `go run ./cmd/assetbuild && go run ./cmd/workbench-contracts`。
- **验收**：
  - 单测逐项覆盖上述 6 类回归场景。
  - 命令：`go test -race -count=1 ./pkg/builder/... ./internal/builder/...`

---

#### `W1-06`｜画布卡顿风暴切断、`navPanel` 丢修改与参考线丢失修复
- **定位与根因**：
  1. `pkg/builder/editor/src/js/editor/geometry-inspector.ts:242-249` 的 `geometryField(path)` 把所有 `path.startsWith("props.")` 均判为真；每次改普通文本/链接/开关都会发起 2~6 次全页预览 POST 并在主线程串行建毁 6~8 个隐藏 `iframe[srcdoc]` 全表测量 `Range.getClientRects()`。
  2. `pkg/builder/editor/src/js/editor/methods/controls/repeater.ts:767-861` 的 `navPanel` 直接修改 `get(ctx, "props.items")` 原数组引用后再 `commit`，导致 `before` 与 `next` 相同被 `difference` 丢弃（改导航菜单不标 `dirty`、不入撤销栈、不刷画布）。
  3. `internal/builder/publish/theme_merge.go:187-208` 的 `mergeSettingsKey` 只反序列化 `{settings, root}`，每次保存页面/模板都把顶层 `editor`（画布参考线 `EditorMetadata`）静默抹掉。
  4. `pkg/builder/editor/src/js/editor/methods/controls/text.ts:47-55,255-259` 富文本 `trix-change`（且漏调 `unbindBoundProp`）与数字框逐字压整页快照并重载 iframe；`app-panels.ts:378` 套用主题预设漏调 `snapshot()` 且未标 `dirty`。
- **修改步骤**：
  1. 收窄 `geometryField(path)`：仅当路径命中真实几何/布局属性（`props.advanced.{width,height,minWidth,minHeight,maxWidth,maxHeight,aspectRatio,position,offsetX,offsetY,offsetXDir,offsetYDir,margin,padding,display,grid,flex}...`、容器布局行列间距、`hidden`）时返回 `true`；普通文案、颜色、URL、业务属性跳过隐藏多断点 `iframe` 几何测量。
  2. 修改 `navPanel`：读取 `props.items` 时先做 `structuredClone`，所有增删改排序在副本上进行后再 `commit(ctx, "props.items", clonedItems)`。
  3. 修改 `mergeSettingsKey`：反序列化为 `map[string]json.RawMessage` 保留文档全部顶层键值（含 `editor`），仅更新 `settings[key]` 后重序列化。
  4. 为富文本 `trix-change` 与数字输入加 300ms 防抖合并历史快照，富文本补调 `unbindBoundProp` 并走局部 `patchCanvas`；套用主题预设前补调 `snapshot()` 并置 `dirty = true`。
  5. 运行 `go run ./cmd/assetbuild`。
- **验收**：
  - 补充 `.test.cjs` 与 Go 单测：① 验证普通文案属性 `geometryField("props.text") === false`、几何属性 `geometryField("props.advanced.width") === true`；② `navPanel` 修改菜单文字后 `dirty === true` 且 `undoStack` 增长；③ 含顶层 `"editor":{"guides":[...]}` 的文档经 `MergeActiveThemeIntoDocument` / `SaveDraft` 后 `editor` 字段完整保留。
  - 命令：`go test -race -count=1 ./pkg/builder/editor/... ./internal/builder/publish/... ./internal/module/page/... && bash scripts/check-ts-typecheck.sh && bash scripts/check-assets-fresh.sh`

---

#### `W1-07`｜后台与全局安全止血（越权 / 默认配置 / 限流 / 可信代理 / MCP / SSRF）
- **定位与修改清单**：
  1. **商品变体批量改价跨工程越权**（`internal/module/product/service/product_variant.go:416-425` 并排查 `product_pricing.go:479`）：事务内改用已有的 `s.m.GetVariantScopedTx(ctx, tx, vid, pid)`，并强校验 `before.ProductID == req.ProductID`，任一不匹配整事务拒绝回滚。
  2. **Mock 支付与密钥加固**（`internal/module/payment/outbound/drivers/drivers.go`、`service/mock.go:25,87`、`cmd/main.go`）：`release` 模式下禁止注册和启用 `mock` 支付驱动；`release` 模式下 `app.secret` 为空或弱值时启动直接 fail-fast，移除硬编码常量 `"gowp-mock-local"` 退化分支。
  3. **`/admin/dev-login` 防反代穿透**（`internal/module/admin/inbound/http/admin_router.go:170`、`auth_handle.go:136`、`config.yaml.example`）：示例配置默认改为 `mode: release`；非 `release` 下 `/admin/dev-login` 也必须显式环境变量 `GOWP_ENABLE_DEV_LOGIN=1` 才挂载，且请求若携带任何 `X-Forwarded-*` / `Forwarded` / `X-Real-IP` 头一律 403 拒绝。
  4. **限流键与内存有界化**（`pkg/middleware/rate_limit.go:49`、`pkg/ratelimit/ratelimit.go`）：限流键由 `c.Request().URL.Path` 改为已匹配路由模板 `c.FullPath()`（未匹配 NoRoute 统一归入 `"__noroute__"` 桶防扫 404 绕过）；为分片令牌桶增加总桶数硬上限（如每分片上限 / LRU 淘汰），杜绝随机路径撑爆内存。
  5. **可信代理与真实 `ClientIP`**（`pkg/web/context.go:319`、`cmd/main.go:408`）：实现真正的 `TrustedProxies` CIDR 白名单解析——仅当直连 `RemoteAddr` 落入可信代理 CIDR 时才从右向左剥离可信跳读取 `X-Forwarded-For`；直连不在白名单内一律忽略伪造头直接取 `RemoteAddr`（并修正 `main.go:408` 颠倒的注释与布尔语义）。
  6. **外部 MCP 审计身份与限流**（`internal/module/ai/inbound/http/ai_mcp_endpoint_handle.go:222`、`AccessTokenService.Verify`）：调用 `Invoke` 时传入 `mcp.WithUserID(ctx, id.UserID)` 确保退货/评论/邮件等工具正确记录操作管理员 ID；`Verify` 校验所属管理员账号未禁用/未锁定；为 `/mcp` 挂载限流中间件。
  7. **邮件自动化 Webhook SSRF 与站点表单前置限流**：`internal/module/mail/service/mail_automation_graph.go:508-526` 统一装配 `httpclient.NewSafeTransport`（拨号期 IP 校验防 DNS 重绑）；`/api/site/form/submit` 与 `/api/site/comments` 挂路由层 `RequestRateLimitMiddleware`，`core.form` 增加隐藏蜜罐字段拦截机器灌水，评论 `hashClientIP` 接入应用 `secret` 作 pepper；`pkg/captcha/captcha.go:278` 校验失败立即销毁该验证码 ID 防 6 位数字暴力穷举。
- **验收**：
  - 为上述 7 项分别补充针对性回归单测（特别是跨工程变体改价返回错误且价格未变、随机路径后缀触发同一限流桶、非可信代理伪造 `X-Forwarded-For` 无效）。
  - 命令：`go test -race -count=1 ./internal/module/product/... ./internal/module/payment/... ./internal/module/admin/... ./internal/module/ai/... ./internal/module/mail/... ./internal/module/presentation/... ./internal/module/comment/... ./pkg/middleware/... ./pkg/ratelimit/... ./pkg/web/... ./pkg/captcha/...`

---

### 第二批（Wave 2）：性能减重、管线收敛与访客 CWV 达标

#### `W2-01`｜访客页「HTML+CSS 内联 + 运行时 JS 内容寻址外链 `defer`」与 `/static` 缓存修复
- **架构规格（对应决策 2）**：
  1. **保持 HTML + `<head><style>` 内联**：`document.jet` 中的 `ThemeVarsCSS`、`CSS`（组件与布局样式）、`SEOHead`（含 JSON-LD）继续内联，保证搜索引擎爬虫单次请求获得完整内容与完整视觉样式。
  2. **发布期运行时 JS 内容寻址外链化**：
     - 在 `CompileModePublish` 下，若编译产出的 `EnhanceScript` 非空，计算其 SHA-256 前 16 位十六进制摘要，将脚本内容作为公共静态资产 `/_assets/js/runtime-<sha256-16>.js`（连同确定性 `.gz` 与 `.br`）幂等落盘到 `PublicationStore` 根下的 `_assets/js/` 共享池（内容寻址永不覆盖、跨二进制升级旧页面引用的旧哈希文件依然存在）。
     - `document.jet` 在外链模式下输出 `<script defer src="/_assets/js/runtime-<sha256-16>.js"></script>`（不再内联 81KB 脚本正文）；若页面无需任何交互脚本（`EnhanceScript == ""`），不输出任何 `<script>` 标签。
     - `PreviewReadOnly` 模式保持原内联输出不变；同步更新 `pkg/builder` 受影响的产物测试断言，并在 `cmd/assetbuild/main.go:362` 开启 `MinifyIdentifiers` 进一步压缩脚本体积。
     - 访客静态路由对 `/_assets/**` 下发 `Cache-Control: public, max-age=31536000, immutable`。
  3. **修复后台 `/static` 预压缩断链**（`internal/routers/platform.go:75-79`）：
     - 将 `mw.StaticCacheMiddleware()` 移到 `mw.PrecompressedStaticMiddleware(staticAssets)` **之前**（此前预压缩命中直接 `Abort` 导致缓存头中间件永不执行），补齐基于嵌入字节摘要的 `ETag` / `If-None-Match` 304 短路，并在 `internal/templates/admin/layout.html:45-47` 与 `ui_scripts.html` 的静态 URL 后统一带上构建版本查询串 `?v={{ .JSVer }}` + `immutable`。
     - 清理 `internal/templates/static_embed.go:14` 的 `go:embed`，排除 `*.test.cjs` 与 `*.map` 进入生产二进制。
- **验收**：
  - 单测断言：① 发布含 `cartIcon` 的两张不同页面，HTML 体积各减少 ~80KB，且两页 `<script defer src="/_assets/js/runtime-<hash>.js">` 指向**同一个哈希文件**，`<head><style>` 仍内联完整 CSS；② 请求 `/_assets/js/runtime-<hash>.js` 与 `/static/css/theme.min.css?v=...` 携带 `Accept-Encoding: gzip` 时同时返回 `Content-Encoding: gzip`、`Cache-Control: ... immutable` 与 `ETag`，带匹配 `If-None-Match` 返回 `304`。
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./pkg/publish/... ./internal/builder/publish/... ./internal/routers/... ./internal/middleware/...`

---

#### `W2-02`｜访客页 CWV / SEO / A11y 与 `@global` CSS 合并修复
- **修改步骤**：
  1. **图片 CLS 与 LCP 闭环**：
     - 扩展 `AssetProbe`（`internal/builder/publish/compile_site.go:185` 及 `media` 变体表）返回图片原始 `Width`/`Height`，在 `image.jet` 与 `product_list.jet` 输出 `<img width="..." height="...">`。
     - 媒体上传派生除 `.jpg` 外同步支持 **WebP** 变体，并将 `productlist` 接入 `AssetProbe` 输出响应式 `srcset`（不再直拉数 MB 原图）；`image/jet.go:165` 的 `sizes` 按容器宽度语义生成而非硬编码 `50vw`；富文本图片（`core/rich_media.go`）与灯箱隐藏图补 `loading="lazy"`，而页面首个首屏大图自动设为 `loading="eager" fetchpriority="high"`。
     - 修复 `form.jet:73` 与 `add_to_cart.jet:15` 提交按钮初始 `hidden` 造成的布局跳动（改为静态可见、仅在必要时 `disabled`），折叠态 `cartIcon` 首次只读摘要计数、展开抽屉时再拉明细；`productlist` 首屏已由服务端静态渲染出商品卡片时，客户端初始化**不再重复发 `/api/site/` XHR 重拉第一页**（仅筛选/翻页时请求）。
  2. **疏通 `@global` 打断的 CSS 合并**（`pkg/builder/core/scope_merge.go:116-161`）：
     - 将组件 CSS 中的 `@global`（无作用域规则）在解析阶段独立分桶去重，避免穿插在作用域规则中间阻断多实例选择器合并；按需条件输出 `image` 的灯箱与 `figure` 样式；在 `shared_classes.go:77` 将同一节点组完全共用的规则聚合为单个 `sky-s-*` 共享类。
  3. **SEO 与 A11y 硬伤清理**：
     - 从工程站点域名配置注入基准 URL 传入 `seo_head.go` 与 `site_lang.go`（消除未配 `WP_SITE_BASE_URL` 环境变量时 `canonical`/`hreflang`/`og:image` 退化为相对路径），`normalizeAlternates` 补 `absoluteURL`。
     - 修正 `seo_head.go:328,361-378` JSON-LD：`Product` 不写 `headline`、`Organization` 使用工程站点名而非页面 `<title>`、页面已含 `breadcrumb` 组件时不重复拼 URL 面包屑；`settings.go:95` `MainLandmark` 默认开启输出 `<main>`；`pkg/seo/sitemap.go:338` 填入真实发布时间 `lastmod`。
     - 修正 A11y：`document.jet` 顶部补 Skip Link；`product_list.jet:12` 去掉非法孤立 `menuitemcheckbox`；`form.jet:17` 补 `aria-level`、`:32-35` 单选框补渲染可见题干 `{{ f.Label }}`；`heading.jet` 逐字动画外层设 `aria-label`、内层字符 `<span>` 设 `aria-hidden="true"`；迁移 `breadcrumb/jet.go:45`、`form/jet.go:46`、`gallery/jet.go:55` 残留的 3 个退役 `site.component.*` 词条 key 至 `public/lang/{zh-CN,en-US}/` 短 key。
- **验收**：
  - 更新并核对 `pkg/builder/testdata/golden`（确认多实例 `image.css` 规则已合并无三份重复、`<main>` 与 `<img width height>` 生效、JSON-LD 合规）。
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./internal/builder/... ./pkg/seo/... && bash scripts/check-all.sh`

---

#### `W2-03`｜产物定时 GC、全局块精准失效、异步站点文件与 `NodeCache` 激活
- **修改步骤**：
  1. **全量产物与磁盘孤儿目录 GC**（`internal/module/page/service/page_publish_maintenance.go:294-424`）：
     - 移除 `:345` `if len(protected) == 0 { return }` 的错误早退；将 `presentation_artifacts`、`document_snapshots` 以及 `artifacts/` 磁盘上超过宽限期（如 24h）且不在任何活跃/保留表中的无主哈希目录统一纳入 `PurgeRetention` 定时回收；补齐 `contenttemplate` 与 `blueprint` 历史版本保留上限（对齐 `page_revisions` 的 20 条/90 天策略）。
  2. **全局块精准失效与多语种 `stale` 修复**：
     - `internal/module/page/service/page_block_stale.go:71-83` 对手工 `Page` 统一改查 `page_dependencies` 递归闭包（彻底覆盖页眉/页脚结构模板内嵌块与块嵌块），清理已废弃的 `headerBlockId/footerBlockId/slots.*` JSONB 索引。
     - 修复多语种 `stale` 口径：仅当该工程全部启用语种均发布对齐当前 `input_version` 时才将 `pages.stale` 置 `false`，任一语种构建失败（`MarkRebuildFailure`）必置 `stale = true`。
     - `MarkStale*` SQL 直接 `RETURNING id, project_id` 批量写入 `build_jobs`（消除 `presentation_stale.go:281` 的 $O(N \times P)$ 查库），废除 `Fanout`/`RebuildAsync` 裸 `go func()`（统一交由 `build_jobs` worker 与 `task.Runner` 托管），并移除读接口 `blocks.Detail`（`block.go:62,75`）中的 `enqueueAutoL10n` 写副作用。
  3. **Sitemap / Feed 异步合并刷新与多语路由修复**：
     - 将 `RefreshSiteFiles` 改为按 `projectID` 去抖合并的异步后台任务，并在实例发布/下线、页面删除、`Page.UpdateURL` 时统一触发；修正 `publication_sitemap.go:40-45` 按实体类型将文章归入 `sitemap-articles.xml`、商品归入 `sitemap-products.xml`；`publication_feed.go:50-93` 改为直接读数据库/manifest 元数据并在达到 `FeedLimit` 时立即停止（不再全盘打开所有商品 HTML 解析，合并重复的 `ListActiveRoutes` 查询）。
     - `PublishAllLanguages` 注入完整 `TargetLangs` 确保新建多语页首轮即生成完整互指 `hreflang`；`Page.UpdateURL` 同步迁移该页所有已发布语种路径并同步更新 `page_routes.redirect_target`（且将 `page_redirect_model.go` 对 `page_routes` 的跨模块直连收归 `publication` 契约口）。
  4. **前移并修好 `NodeCache`**（`pkg/builder/nodecache.go`、`builder.go:629-674`）：
     - 将缓存截点前移包住 `NodeViewOf + CompileCSS + renderView`，在缓存键中纳入当前节点命中的 L10n 译文摘要与动态绑定解析值，并允许纯静态无插槽/无动态数据源的 `container` 子树参与缓存；同时修复 `CompilePreview` / `PreviewInstance` 透传真实实体 ID 与语种以加载已审译文快照。
- **验收**：
  - 单测 + 基准测试验证：① 全局块嵌在结构模板页眉内更新后，关联手工 `Page` 自动标 `stale` 并进 `build_jobs`；② 多语种第 2 语言失败后 `pages.stale` 仍为 `true`；③ `nodecache_bench_test.go` 容器页热缓存编译耗时显著下降且五态字节 100% 一致。
  - 命令：`go test -race -count=1 ./pkg/builder/... ./pkg/publish/... ./internal/module/page/... ./internal/module/presentation/... ./internal/module/publication/... ./internal/module/block/...`

---

#### `W2-04`｜数据库索引、`ListDrafts` 下推与全站热路径提速
- **修改步骤**：
  1. **补齐高频复合部分索引**（`public/schema/tables/*.sql`）：
     - `pages.sql` 新增 `(project_id, update_time DESC, id DESC) WHERE deleted_at IS NULL` 与 `(project_id) WHERE stale = true AND deleted_at IS NULL`；排查并修正 `seo_tool_calls`、`seo_rule_findings`、`build_jobs` 等查询按 `project_id` 过滤但索引未以 `project_id` 为前导列的表（注意跑 `check-duplicate-indexes.sh` 避免前缀冗余）。
  2. **消除跨全工程全表拉取与内存分页**：
     - `page` 契约新增 `ListDraftsByProject(ctx, projectID)` 直调 `model.ListDraftDocuments(projectID)`，替换 `page_template_refs.go:100` 与 `product_seo.go:229` 拉全站全部工程 JSONB 草稿再内存过滤的做法。
     - `page_document.go:541-553` 页面列表改为数据库 `COUNT + LIMIT/OFFSET` 分页（复用 `pagination.Result[T]`）；`page_service.go:244` 按 ID 定位工程增加短 TTL 内存 `id → projectID` 缓存；`knowledge_model.go:108`、`page_bulk_delete.go:122` 改为单事务 `JOIN` / `WHERE id IN (?)` 批量更新。
  3. **访客 404 零磁盘扫描、打点批量入库与后台每请求减负**：
     - 在 `access_guard.go:405` 维护发布激活目录的内存小写路径索引（激活/下线时增量更新），消除每次 404/扫描请求都 `os.ReadDir(ActiveRoot)`。
     - `analytics_collect.go:33` 校验 `projectId` 属于内存活跃工程集合（拦截随机 UUID 灌库），并改为有界内存 ring buffer + 定时（如每 500ms 或满 200 条）单事务批量 `INSERT`。
     - `install_wiring.go:125` 与 `admin/service/menu.go:733`：将管理员角色启停状态并入 `menuCache`，并将过滤后的授权菜单树按角色/权限集摘要缓存（权限变更时失效），消除后台每次 HTMX 局部请求查库与重建树。
- **验收**：
  - 命令：`go test -race -count=1 ./internal/module/page/... ./internal/module/product/... ./internal/module/analytics/... ./internal/module/admin/... ./internal/module/knowledge/... ./internal/middleware/... && bash scripts/check-all.sh`

---

### 第三批（Wave 3）：组件体系与画布体验升级（产品核心优先）

#### `W3-01`｜81 组件契约统一 `Atom[P]`、Palette 元数据驱动、脚手架重写与轮播/灯箱合并
- **修改步骤**：
  1. **组件契约大一统**：
     - 将剩余 30 个直调 `json.Unmarshal` 的组件全部迁移至 `core.Atom[P]` / `core.Compound[P]`（或统一经 `core.DecodeProps`），废除 24 处手写 `Translatable()`（统一由结构体 `l10n` tag 自动反射派生）与 16 处旧 `ApplyI18n`（收紧 `components_i18n_test.go` 清零白名单）。
     - 修正 `cookiebanner.go:71`（`StorageKey` 改为 `l10n:"-"`）及 `infobox`、`imagecarousel`、`articlelist`、`productlist` 等 20+ 处用户可见文案的 `l10n` 标签与 `ContentKeys` 声明；清退 `props_legacy.go` 与 `legacy_site_slot_conversion.go`。
  2. **引擎与业务解耦（兑现不变量 9）**：
     - 将 `pkg/builder/core/render.go:42-45,504-535` 中的 `ProductDataSource`/`CommerceSettings`/`CheckoutCountry` 改为泛型上下文扩展槽（`context.Context` / typedAttachment 窄端口，由 `internal/builder` 定义业务键），使 `pkg/builder/core` 零电商概念；将 `internal/builder/extensions` 中 `nav`、`cardstack` 等 17 个零 `internal/**` 依赖的通用组件迁回 `pkg/builder/components`。
  3. **Palette 元数据驱动与脚手架重写**：
     - 放开 `pkg/builder/core/palette.go:38` 锁死的 `"basic"`，在组件注册规范中声明 `Category`（布局容器 / 排版媒体 / 导航交互 / 表单转化 / 电商交易 / 内容列表 / 营销挂件）、`Icon` 与中英搜索关键词，由后端统一导出给编辑器组件库（删除 `editor-app/index.ts:27` 手写分类表与幽灵项，彻底解决 53 个组件堆在同一分组的问题）。
     - 将 `component_template_contract_test.go` 的集中式夹具下沉为各组件包自声明 `TestFixture()`，并重写 `cmd/make-component`（默认生成 `Atom[P]`、支持 `-ext`、生成兼容 `DeferViewport` 的 `enhance.ts`、同步更新 `docs/adding-a-component.md` 与 `.agents/skills/builder-components/SKILL.md` 指引至 `public/lang/*.json`），做到**新增组件零手改共享文件**。
  4. **合并 5 套轮播与 3 套灯箱基座**：
     - 在 `pkg/view/ui` / `enhance.ts` 抽出统一轮播控制器（内置触摸滑动、键盘方向键、`prefers-reduced-motion` 以及 `document.visibilitychange` 后台标签页自动暂停定时器）与原生 `<dialog>` 灯箱控制器，收敛 `slider` / `imagecarousel` / `gallery` / `articlelist`（删掉复制的 ~480 行轮播 Go/CSS）及 `image` / `gallery` 重复灯箱代码。
- **验收**：
  - 命令：`go run ./cmd/gen-components && go run ./cmd/workbench-contracts && go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./internal/builder/... ./cmd/make-component/... && bash scripts/check-all.sh`

---

#### `W3-02`｜全局块升级真组件（Variants / 类型化 Props / Slots）与 `collectionLoop` 自由卡片
- **目标**：补齐对标 Webflow / Framer / Shopify OS 2.0 的两项最核心组件化能力。
- **修改步骤**：
  1. **`globalref`（全局块）演进为参数化组件**：
     - 在 `block` 文档 schema 中新增组件接口定义 `ComponentInterface`：
       - **类型化暴露属性（Component Props）**：除现有纯文本外，支持将块内任意节点的文本、富文本、媒体图片、链接 URL、布尔显隐（`Visibility`）绑定为块的对外具名参数（带默认值）。
       - **样式变体（Variants）**：支持定义一个块的多组预设参数覆盖集（如 `variant: primary / dark / compact`），实例引用处可一键切换 Variant 并叠加局部参数微调。
       - **子插槽（Child Slots）**：新增 `core.slot` 占位原子组件（仅在块编辑态可用），`globalref` 实例可向具名插槽内拖入任意页面专属子组件树，编译期由 `globalref/jet.go` 按插槽名注入渲染并自动纳入 `page_dependencies` 与累计节点计数。
  2. **`collectionLoop` + 原子组件自由拼装卡片与切片动态绑定**：
     - 为 `collectionLoop` 接入 `ProductDataSource` 与 `ArticleDataSource` 的标准列表上下文（支持筛选、排序、分页器联动），让用户可在 `collectionLoop` 内用任意 `container` + `image` + `heading` + `badge` + `addtocart` 自由拼装商品卡或文章卡（不再受限于写死的 `productlist` 模板）。
     - 扩展 `pkg/builder/core/controls.go:218-259` 与 `node_binding.go`，支持嵌套路径按 `.` 拆分解析及重复项切片字段绑定。
  3. **电商转化高频挂件补齐**：
     - 基于既有 `cartIcon` 与 `dialog`/`drawer` 基座，提供开箱即用的 **Mini-Cart 侧滑抽屉**（加购后无刷新自动滑出展示小计与去结账入口）与商品列表 **Quick-View 快速预览弹窗**模式。
- **验收**：
  - 端到端单测覆盖：① 含 Variant + 图片/显隐 Prop + 默认 Slot 的全局块在不同页面传入不同参数与插槽子节点，编译输出与依赖追踪 100% 准确；② `collectionLoop` 绑定商品集合并用原子块渲染出商品标题、主图、价格与加购按钮。
  - 命令：`go run ./cmd/gen-components && go run ./cmd/workbench-contracts && go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./internal/builder/... ./internal/module/block/... ./internal/module/page/...`

---

#### `W3-03`｜画布单节点编译、增量撤销栈、全实体乐观锁与防丢稿闭环
- **修改步骤**：
  1. **真单节点片段编译接口（告别 `patchCanvas` 整页重编译）**：
     - 在 `pkg/builder` 与 `workbench` 新增 `POST /workbench/preview/node`（接收当前页面主题/语言上下文 + 目标子树 JSON → 仅返回该节点编译后的 HTML 片段与该节点增量 `<style data-node-style="...">`）。
     - 前端 `patchCanvas(nodeId)` 改为仅请求并替换目标 `[data-wb-id="<nodeId>"]` DOM 子树及其 `data-node-style`，`editor_bridge.ts` 仅重算变更子树的选择框与徽标（千节点大页面单次属性修改延迟降至 <30ms）。
  2. **增量 Patch 撤销栈**：
     - 合并 `state.ts` 的 `undoStack`（100 份整页 JSON 串）与 `geometry-journal.ts`（100 份整页克隆）为单一事务历史栈，每步仅存储 `{ nodeId, beforePatch, afterPatch }`（树结构变更存父节点 children 列表 diff），内存占用降低 90%+。
  3. **全实体乐观锁、409 恢复与离开守卫**：
     - 为 `contenttemplate`、`blueprint`、`presentation` 实例覆写保存接口全部补齐 `ExpectedVersion` 乐观锁校验（原地更新主题/结构快照时同步递增 `draft_version`）；草稿只读预览接口不因版本号落后报 409 白屏。
     - 前端 `host.ts` 收到保存 409 时弹出友好冲突对话框（「重新加载最新服务器版本」或「另存本地备份后覆盖」）；`publish` 操作统一排入 `api.ts` 保存队列消除并发写；`localStorage` 崩溃备份键按 `targetType:entityId:lang` 隔离并通过 `BroadcastChannel` 提示同页多标签同时打开。
     - 工作台画布补齐脏态 `beforeunload` 拦截，切换语种、点左上角返回或切换实体前若 `dirty === true` 弹出 `WBUI.confirm`（替换 `host.ts:512` 的原生 `window.confirm`）；同时将后台现成的 `data-dirty-guard` 接入 `drawer.ts`（关闭抽屉/Esc/点遮罩前询问）与商品/订单/邮件长表单。
- **验收**：
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./internal/module/workbench/... ./internal/module/contenttemplate/... ./internal/module/presentation/... ./public/test/workbench/... && bash scripts/check-all.sh`

---

#### `W3-04`｜画布专业交互升级、`inspector.go` 迁回 Jet 与编辑器 TS 国际化
- **修改步骤**：
  1. **专业画布操控体验**：
     - **多选与批量对齐**：`EditorInstance` 引入 `selectedIds: string[]`（支持 `Shift+Click`、画布空白拖拽框选、大纲树多选），选中 ≥2 个同父节点时浮动工具栏提供左/中/右/顶/底对齐、等间距分布、批量显隐/锁定/删除/成组包入容器。
     - **丝滑几何手势**：`geometry-canvas.ts` 的 `pointermove` 改为 `requestAnimationFrame` 合帧读写分离（消除强制同步回流），节点查找改用 `Map`/属性直查，拖拽靠近画布上下边缘时自动平滑滚屏，不再因 `scroll` 误取消手势；放大触屏手柄热区并支持 Pointer 拖放。
     - **统一容器拖放与自由视口**：组件库与大纲树拖放统一复用 `isInsideTarget`，支持直接拖入 `tabs` / `slider` / `dialog` / `collectionloop` / `slot`，前后端嵌套深度常量统一；画布舞台两侧增加无级拖拽拉宽手柄（实时显示当前 `px` 宽度与命中断点）及 `50% ~ 150%` 画布缩放；大纲树节点双击行内重命名替代原生 `window.prompt()`；画布选中态支持键盘方向键移动/切换父子兄弟节点与弹层 `Esc` 关闭。
     - **检查器加固**：修 `rangelist` 空态增删行、JSON 批量导入捕获异常走 `showFieldError`、动态绑定可选字段改为直接读后端 schema 并支持点击外部/`Esc` 关闭。
  2. **清退 `AGENTS.md` 分层违规与代码瘦身**：
     - 将 `pkg/builder/editor/inspector.go:75-125,1084-1241` 中用 Go `strings.Builder` 拼装的大纲树与重复项 HTML 全部迁回 `pkg/builder/editor/templates/` 下的 Jet 模板；移除 `workbench_handle.go` 与 `workbench/service/workbench.go` 传递的翻译闭包与硬编码中文。
     - 通过 `meta.i18n` 向编辑器前端下发当前请求语言的编辑器词典，替换 `pkg/builder/editor/src/**/*.ts` 内的中文硬编码；删除 `misc.ts`/`spacing.ts`/`text.ts` 中 ~380 行未挂载死控件与 `editor_bridge.ts:782` 残缺 CSS，并将 2,142 行的 `geometry-canvas.ts` 按「手柄渲染 / 拖拽吸附 / 尺寸缩放」拆分为清晰子模块。
- **验收**：
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/editor/... ./internal/module/workbench/... ./public/test/architecture/... && bash scripts/check-all.sh`

---

### 第四批（Wave 4）：主题系统现代化升级

#### `W4-01`｜语义派生令牌链、站点 `space/fs` 输出、WCAG 对比度校验与主题独立缓存
- **修改步骤**：
  1. **补全派生色阶与基础尺度输出**（`pkg/builder/theme_settings.go:292-407`）：
     - 基于 `colors.primary` 自动计算并输出 `--sky-c-primary-deep`（悬停加深）、`--sky-c-primary-weak`（淡底高亮）以及按 WCAG 相对亮度自动选黑/白的 `--sky-c-on-primary`；基于 `text`/`surface`/`border` 自动派生 `--sky-c-text-muted`、`--sky-c-border-strong`、`--sky-c-bg-soft`。
     - 在站点端 `ThemeVarsCSS` 补齐 `--sky-space-*`、`--sky-fs-*`、`--sky-radius-pill` 默认令牌输出，统一 `core/tokens.go:61,68` 中冲突的 `--sky-fs-lg` 兜底值，让默认主题主色与组件 fallback 对齐，并将令牌兜底一致性测试扩展扫描至 `pkg/builder/components/**/*.go`。
     - 让存在过渡动画的组件统一消费 `var(--sky-tr-duration, 200ms)` 与 `var(--sky-easing, ease-out)`，使主题动效配置真正驱动全站。
  2. **颜色合法性与 WCAG 对比度守护**：
     - 新增颜色解析与相对亮度计算器（支持 `#hex`、`rgb/rgba`、`hsl/hsla`、`oklch`），在主题保存与工作台实时编辑时自动计算 `text / background`、`heading / background`、`button.color / button.background`、`link.color / background` 的对比度；低于 AA 标准（正文 4.5:1、大字 3:1）时在面板给出实时可读性警告徽标（不粗暴阻断保存，但明确提示风险）。
  3. **消除逐页写主题快照 N+1 与粗粒度缓存失效**：
     - 用强类型结构体字段级合并函数替代 `MergeThemeSettings`（`theme_merge.go:15`）的 `struct→JSON→map→JSON→struct` 往返（修复布尔 `false` 丢失语义不一致）。
     - 移除 `page_theme.go:29-52` 修改工程主题时循环逐页 UPDATE 草稿快照的 N+1 写操作——页面草稿只存 `themeOverride`，编译/发布时动态与工程当前激活主题合并，变更主题只需按工程批量标记已发布页 `stale` 入队重建；`nodecache.go:193` 细化主题摘要粒度。
- **验收**：
  - 命令：`go test -race -count=1 ./pkg/builder/... ./internal/module/project/... ./internal/module/page/... && bash scripts/check-component-colors.sh`

---

#### `W4-02`｜站点原生暗色模式与自托管流体排版
- **修改步骤**：
  1. **原生暗色模式（Dark Mode）**：
     - 在 `ThemeSettings.Colors` 下新增可选 `Dark *ThemeColorPalette` 与 `ColorSchemeMode`（`light` / `dark` / `auto` / `toggle`）。
     - 未显式手填 `Dark` 色板但开启 `auto`/`toggle` 时，可按明度反转算法由亮色板自动生成一组和谐的默认暗色初值供用户微调；`ThemeVarsCSS` 输出 `@media (prefers-color-scheme: dark)` 与 `:root[data-theme="dark"]` 变量覆盖块。
     - 在页眉 `nav` 与 `mobileToolbar` 提供可选的「亮/暗主题切换按钮」（首屏 `<head>` 极简防闪烁读取用户偏好）。
  2. **自托管字体与流体排版尺度**：
     - 放行 `FontFamily` 中合法带引号字体族名（如 `"Segoe UI", system-ui, sans-serif`，专用字体族白名单正则替代通用禁引号规则）。
     - 打通 `media` 模块上传 `.woff2` 字体文件并在 `ThemeSettings.Typography.CustomFonts` 登记，编译期自动输出 `@font-face`（强制 `font-display: swap`）与首屏主字体 `<link rel="preload" as="font" type="font/woff2" crossorigin>`；移除未加载却列在下拉框的空壳外部字体或提供本地内置 `.woff2`。
     - 支持排版比例尺（Type Scale，如 `1.200 Minor Third` / `1.250 Major Third`），自动用 `clamp(min, preferred, max)` 派生桌面至移动端的平滑流体标题与正文字号。
- **验收**：
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./pkg/builder/... ./internal/module/project/... && bash scripts/check-all.sh`

---

#### `W4-03`｜精品主题预设矩阵、导入导出与主题面板去 Go 化
- **修改步骤**：
  1. **扩充至 8+ 套完整行业主题预设并修好「恢复默认」**：
     - 在 `theme_presets.go` 提供至少 8 套覆盖完整令牌（颜色 + 暗色板 + 按钮常态与悬停态 + 排版字重行高 + 圆角阴影密度 + 动效）的精品预设（极简黑白、科技蓝紫、奢品衬线黑金、自然有机绿、活力电商橙、柔和美妆粉、深邃暗夜、高对比无障碍）。
     - 修复「恢复默认」：一键清空整个主题全路径自定义回退至系统干净初值（不再遗漏 `button.hoverBackground`、边框、排版和 `mobileToolbar`），并暴露正式后端路由对接 `ApplyThemePreset`。
  2. **版本化与跨工程导入导出**：
     - `themes.settings` JSON 顶层引入 `schemaVersion: 1`；支持在工程主题设置页与工作台一键**导出主题 `.json`**、**导入主题 `.json`（经 `ParseThemeSettings` 全量安全校验）** 以及「从其他工程复制主题」。
  3. **主题面板去 Go 化与交互补完**：
     - 删除 `internal/module/project/inbound/http/project_theme_settings_handle.go:45-269` 在 Go 中定义的 `themeFieldGroups` 与中文拼接 `g.Title + " · " + f.Label`，将表单结构与 `t()` 取词统一收归 Jet 模板（工作台全局主题面板与后台主题设置页共用同一套 Jet partial，消除双份维护）。
     - 工作台主题面板支持会话内撤销/还原对比，并在选中存在节点级颜色/字号硬覆盖的组件时，在检查器字段旁提示「已覆盖全局主题令牌（点击恢复跟随主题）」。
- **验收**：
  - 命令：`go run ./cmd/assetbuild && go test -race -count=1 ./internal/module/project/... ./pkg/builder/... ./public/test/viewtest/... && bash scripts/check-all.sh`

---

### 第五批（Wave 5）：后台全局交互与架构债务收口

#### `W5-01`｜后台 `Ctrl/⌘+K` 命令面板、导航 A11y、脚本合并与 UI 部件收敛
- **修改步骤**：
  1. **全局命令面板（`Ctrl/⌘+K`）与最近访问**：复用后台公共上下文已注入的授权菜单树 `NavItems`（零新增后端查询），在 `layout.html` + 新建轻量 TS 模块中提供原生 `<dialog>` 命令面板，支持拼音/中英文模糊检索近 300 个后台页面、键盘上下选择回车直达，并在 `localStorage` 记录最近访问的 8 个页面。
  2. **后台导航无障碍与声明式自动提交**：`internal/templates/admin/layout.html` 补顶部 Skip Link，关闭按钮 `✕` 补 `aria-label`；`sidebar.html:11,37` 两个 `<nav>` 补区分性 `aria-label`，一级 `rail-btn` 补 `aria-expanded`，激活菜单项补 `aria-current="page"`；将后台模板 43 处内联 `onchange="this.form.submit()"` 全部迁为声明式 `data-auto-submit`（由 `auto_filter` 统一接管）。
  3. **后台脚本打包分流**：在 `cmd/assetbuild` 中将后台每页必载的 ~20 个基础 UI 脚本合并产出单一 `admin-ui.bundle.min.js`（同时压缩 `admin.js` 与 `editor.css`），并将访客专用脚本（`site-catalog/product/variant` 等）与特定业务页控件从全局 `ui_scripts.html` 分流，将后台每页 `<script>` 请求数从 ~42 个降至 ≤5 个。
  4. **后台部件库名实对齐**：升级 `form_shell` 自动内嵌 `csrfField` + 标准写属性（`data-write` / `hx-sync` / `hx-disable` / `data-dirty-guard`），率先迁移 `inventory/drawers/*` 等高频抽屉与编辑页作为真黄金样板并同步修正 `.agents/skills/admin-ui-jet-htmx/SKILL.md` 过期路径；将 `order` / `traffic` / `product` 高频手写 `<table>` 分批收敛至 `table_shell`。
- **验收**：
  - 命令：`go run ./cmd/assetbuild && go run ./cmd/write-contracts && go test -race -count=1 ./public/test/viewtest/... && bash scripts/check-all.sh`

---

#### `W5-02`｜分层新门禁、MCP 复用 DTO、上帝 Service 拆分与薄弱模块补测
- **修改步骤**：
  1. **补齐 3 条架构门禁并清退存量**：
     - 在 `public/test/architecture/` 新增门禁测试：① 禁止 `internal/module/*/service` 导出方法返回 `*PageResp`（先锁死当前 15 模块基线不准新增，再按模块把页面组装迁回 `inbound/http` 清零基线）；② 禁止 `dto` 结构体包含已取词 `Err/ErrMsg string` 字段（清退 25 处存量）；③ 禁止 `service` 直接 `import "go_wp/internal/templates"`（将 `mail` 等 8 处片段渲染改为经 `pkg/view` 窄端口注入），并清理 `mail/inbound/mcp/mail_tools.go:13` 的 `model` 直引。
  2. **消除跨层与跨模块重复代码**：
     - 让 `internal/module/*/inbound/mcp` 直接复用各模块 `dto` 请求结构体（或复用同一内嵌参数结构），消除 146 个手抄重复结构体。
     - 将 7 份 `resolveProjectID`、12 份 `firstNonEmpty`、4 份 `normalizePage` 收敛至共享包；将 14 处 `strings.Contains(err.Error(), ...)` 改为 `errors.Is/As`；为 `mail_automation_triggers.go` 4 处静默吞 panic 的 `recover()` 补齐错误日志。
  3. **上帝 Service 按子域拆分与核心补测**：
     - 在各自模块包内按业务子域将巨型 `Service` 拆分为内聚子组件（保持对外 `contract` 不破坏）：`order`（241 方法 → 订单主链 / 折扣券规则 / 售后退货 / 结算客户）、`page`（226 方法 → 文档草稿 / 发布激活 / 路由重定向 / 依赖巡检，同步重构 1,219 行的 `pages_handle.go` 为单 Handle `(web.Result, error)`）、`product`（223 方法 → 商品目录 / 变体规格 / 调价台账 / 构建数据源）。
     - 为单测最薄弱的 `seo`（1.2 万行代码仅 993 行单测）与 `purchase`（7.8k 行代码仅 238 行单测，重点覆盖 241 行的 `RegisterReceipt` 幂等与入库事务）补齐核心单测，并为 `membership` 补齐 feature 链路测试。
- **验收**：
  - 命令：
    ```bash
    python3 scripts/audit-architecture.py
    go build ./... && go vet ./...
    go test -race -count=1 ./...
    bash scripts/check-all.sh --with-db
    ```

---

#### `W5-03`｜全仓后台模板向 `<x-...>` 声明式语法迁移与「代码迁就测试」历史债清退
- **前置底座状态（✅ 已完成，直接复用）**：
  - `pkg/view/engine` 编译期 `<x-...>` / `<x-slot:...>` / `:prop` / `t="..."` / `t:attr="key|兜底"` / `x-if` / 缺键安全 `??` 语法糖、`cmd/jetcheck` 与 `check-i18n-*.sh` 门禁对接、`admincontract.AdminBasicReader.AdminsByIDs` 批量读口以及黄金样板页 `internal/templates/admin/ai/sessions.html` 已落地并通过全量测试（详见 `docs/ui-components.md` 第零节）。
- **第三方待执行的存量迁移范围**（剩余 326 个后台模板）：
  1. **将 51 处旧筛选栏与手抄壳块迁移至 `<x-...>` 标签**：
     - 参照黄金样板 `internal/templates/admin/ai/sessions.html`，把其余列表页中的 `{{import "../partials/filter_controls.html"}}` + `segmentedOpen/Opt/Close`、`selectFilterOpen/Opt/Close`、`multiFilterOpen/Opt/Close`、`searchField`、`filterReset` 迁移为 `<x-search>` / `<x-segmented>` / `<x-select>` / `<x-multiselect>` / `<x-filter-reset>`；
     - 把 `listFilterOpen/Close`、`listCardOpen/Tools/HeadClose/Close`、`cardOpen/Close`、`drawerOpen/Close`、`modalOpen/Foot/Close` 及 `pages_stale.html:45` 等 `slotRaw(..., sprintf(...))` 迁移为 `<x-list-filter>` / `<x-list-card>` / `<x-card>` / `<x-drawer>` / `<x-modal>` + `<x-slot:...>` 块级 HTML 插槽。
  2. **升级残缺 `map[string]any` 测试夹具并清退 640+ 处冗余 `isset(...)`**：
     - 将页面渲染测试中手搓残缺 `map[string]any` 的旧夹具统一改为真实强类型 `*PageResp` 结构体实例（并将 `pkg/view/ui/templates/**` 纳入 `admin_group_f_i18n_test.go` 扫描）；
     - 用缺键安全的 `??` 与强类型字段直取，清理后台模板中冗余的 `isset(...)` 防御补丁（仅保留对真实 `map` 字段如 `.Buttons["..."]` 的按键判定）。
  3. **收敛 16 处模板内超长 `hasFilter := ...` 表达式**：
     - 参照 `aidto.SessionQuery.IsFiltered` / `HasFilter()`，为其余 16 个列表筛选查询 DTO 补齐 `HasFilter() bool` 方法与单测，模板侧统一简写为 `:active="f.HasFilter()"`。
  4. **消除后台其余裸 `#ID` 创建人/操作人展示**：
     - 排查后台列表与筛选栏中仍直接显示管理员数字 ID（`#123`）的模块（如审计、日志、工单/变更记录等），统一经组合根注入已就绪的 `admincontract.AdminBasicReader`（`w.admin.Service`）批量回填管理员展示名。
- **验收**：
  - 命令：`go run ./cmd/jetcheck && go test -race -count=1 ./pkg/view/... ./internal/templates/... ./public/test/viewtest/... && bash scripts/check-all.sh`

---

## 五、全轮 5-Wave 结项与后续演进归档

Wave 1 ～ Wave 5 核心目标与高 ROI 收口项已全部验收落地：

1. **Wave 5 收口补充（`588267b51` + `c18306e23`）**：
   - 全仓后台模板声明式组件 `<x-...>` 落地 274+ 处；`listFilterOpen`、`multiFilterOpen`、`segmentedOpen`、`selectFilterOpen`、`searchField`、`filterReset` 均已清零；115 处 `>x</option>` 占位已全部替换为原生 `t="..."` / 标签体；16 处模板内联 `hasFilter :=` 全部迁入 Go DTO（清零）。
   - `resolveProjectID`（6 处 → `projectcontract.Resolve`）与 `normalizePage`（3 处 → `pagination.NormalizePageParams`）完成去重收敛。
   - [w5_architecture_gates_test.go](../public/test/architecture/w5_architecture_gates_test.go) 已新增 `TestServiceExportedMethodsMustNotReturnPageResp`、`TestDTOMustNotCarryRenderedErrStrings` 与 0 容忍的 `TestMCPInboundMustNotImportModelOrGorm` 架构门禁，并补齐 `purchase/service` 与 `seo/service` 核心纯单元测试。
2. **存量冻结与转出项（本计划书不再继续扩张）**：
   - **存量 MCP 双轨层（15 模块 47 个 `inbound/mcp/*.go`、146 个重复入参结构）**：已通过 `TestMCPInboundMustNotImportModelOrGorm` 锁死红线并**整体冻结**，不再在旧壳里合并 DTO，统一转入 [openapi-v1-and-ai-assistant-design.md](openapi-v1-and-ai-assistant-design.md) 规划的「Open API v1 + 独立 AI 助手」路线按阶段整体退役。
   - **日常按需演进项**：存量 `isset(` 与 `map[string]any` 页面测试夹具强类型化、其余模块管理员 `#ID` → `AdminsByIDs`、存量 `drawerOpen`/`modalOpen` 迁 `<x-drawer>`/`<x-modal>`，以及 `order`/`page`/`product` 超大 Service 与多 Handle 收敛，归档为日常业务改造触达对应模块时顺手演进的长期重构债。

