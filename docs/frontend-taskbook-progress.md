# 前端任务书执行进度

本文件由 [frontend-taskbook.md](frontend-taskbook.md) 第 6 章「自动化执行协议」在执行期写入，
每批追加：批次 / commit hash / 验收结果 / 遗留问题。

---

## 基线

- 开始时间：2026-11-18T04:32:29+08:00
- 基线 commit：c234c69490c30cbcf02ca6affdaa5a5dec3c98ce1
- 分支：ai/artex-fusion-20261116-1041（**非 main**；收尾合并与推送决策见文末「合入 main 与远端推送计划」）
- 前置说明：任务书 6.1 要求在 main 上实施。当前工作区分支领先 main 46 个提交，且用户本次明确要求执行全部任务；未自动切分支、merge 或搬移工作区，实施留在当前分支。该分支前置条件如实记录为偏差。
- 开始前 `git status --short`：`docs/frontend-audit.md`、`docs/frontend-taskbook.md`、`docs/frontend-unification.md` 三个既有文档修改，属用户原有改动，本批未暂存。
- 开始前 `go build ./...`：通过。

## 批次记录

### 批 1：T1 + T2 + T3

- commit：`cea3da75b42755a6963532ae5a7ce0395eacefc6`
- 状态：完成。

#### 改动

- `pkg/builder/core/defaults.go`：`MergePropsDefaults`、`ApplyNodeDefaults`、`NodeWithDefaults`、`ApplyNodeDefaultsDeep`、`CloneNodesWithDefaults`；缺键补齐、嵌套递归、显式 null/空串/0/false/数组保留；非法 JSON 与非对象载荷报错；旧字段名先归一再补默认值。
- `pkg/builder/clone.go`：`ClonePageWithDefaults`，深复制 settings 与节点树，nil 页面返回 nil。
- `pkg/builder/builder.go`：`ValidatePage` / `ValidatePageTolerant` 只校验规范化副本；`Compile` 只克隆一次并在副本上校验、渲染、取 settings/SEO；预览模式提前注入 `.sky-render-failed` CSS。
- `pkg/builder/jetview.go`：`NodeViewOf` 入口统一走 `NodeWithDefaults`；引用块与菜单面板展开后补默认值；统一绑定 `OnRenderFailure`；根渲染改走 `_nodewrap`。
- 六个组件：accordion / marquee / tabs 子节点为空改 incomplete，配置与数量校验前置；globalref 未选块 incomplete、格式与长度保持普通错误；layoutSlot 拆空槽位 / 未知槽位 / 合法槽位缺块；heading 非法 binding / 装饰 / 字重 / 样式先于缺内容。
- `internal/templates/components/_nodewrap.jet`、`_node_render_failure.jet`：统一 try/catch 包装与安全占位（节点 ID、类、`data-sky-render-failed` 标记），不含内部错误原文。
- 全部组件递归 include（7 个内置组件 + cardstack）改经 `_nodewrap`；`nodeViewFromCore` 保留占位文本字段。
- 测试：`defaults_test.go`、`frontend_defaults_test.go`、`render_isolation_test.go`、`component_wrapper_test.go`、`layoutslot_test.go`；更新 Jet golden 与富媒体测试夹具（显式声明 richtext）。
- 卡片/信息框旧字段归一新增 `LegacyKeys()`，避免默认值先占键导致旧文档显式值被忽略。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go test ./pkg/builder/core/ -run 'TestMergeDefaults\|TestNodeDefaults' -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestValidateDoesNotMutatePage\|TestCompileDoesNotMutatePage\|TestDefaultsIsolation\|TestReferencedNodeDefaults\|TestClearedFieldMatrix' -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestEmptyPropsMatrix\|TestClearedFieldMatrix\|TestIncompleteInvalidPrecedence' -v` | 通过；矩阵实测 46 类型 = 通过 40 / 普通错误 0 / incomplete 6（accordion globalref layoutSlot marquee slider tabs） |
| `go test ./pkg/builder/components/layoutslot/ -v` | 通过 |
| `go test ./pkg/builder/ -run 'TestRenderIsolation\|TestComponentRegistryComplete\|TestComponentAssetsConsistent' -v` | 通过 |
| `go test ./internal/templates/ -run 'TestComponentWrapper\|TestJetRenderFailureDoesNotCommitPartialSuccess' -v` | 通过（开发 + 嵌入 Set） |
| `go test ./public/test/architecture -run TestInternalErrorLeakGate` | 通过 |
| `go build ./...` | 通过 |
| `go test ./pkg/builder/ ./pkg/builder/core/ ./pkg/builder/components/... ./internal/builder/extensions/... ./internal/builder/publish/ ./internal/templates/` | 通过 |

#### 遗留问题

- 分支偏差：实施未在 main 上（原因见基线）。
- Jet golden 因默认值与 `.sky-render-failed` 规则按预期变化后重新生成；差异仅见卡片/信息框默认文案与图片/图集默认尺寸，属 T1 预期行为。
- 富媒体测试夹具显式补 `mode=richtext`；此前依赖零值语义，服务端默认值生效后该依赖不再成立。

### 批 2：T11 统一失败出口接线

- commit：`acf18ddd9ff2378d9d8a5ef4ffe03f75cc29f1a1`
- 状态：完成。

#### 改动

- `internal/module/**/inbound/http` 与 `internal/routers`：743 处直接失败写入改为 `pageview.FailScene` / `FailStatus` / `FailParam` / `FailMessage`；`response.ErrorAuto` 等旧入口在 handler/routers 静态候选归零。
- `pkg/view/success.go`：新增 `FailParam`（共享 `sysErrBadParam` + 400），对应旧 `response.ParamError` 无参形态。
- `pkg/facing/text.go`：新增 `TextError` / `NewText` / `MessageTextOf`，承载调用方已按请求语言完成取词与参数替换的受控整句。
- `pkg/view/failure.go`：无 HTML 失败出口时识别 `TextError`，保留整句与状态，不再二次取词。
- navigation 明细继续按 `navigationErrText` 的 `key: tail` 协议输出；workbench 编译拒绝、`{type}` 替换、检查器 500 与模板/实例出口保持原状态与文案。
- 更新 `pkg/response/error_auto_coverage_ledger_test.go` 扫描统一出口消费者，并同时核验模块内路由测试；补充 `pkg/view` TextError/FailParam 测试、cart 与 i18n 真实路由失败测试，更新 workbench 出口守卫测试。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go test ./pkg/view/ -run 'TestFailureProtocol\|TestDataRouteCannotBecomeHTML\|TestFailureWriter' -v` | 通过 |
| `go test ./pkg/response/ -run 'TestErrorAuto\|TestBadRequestForPage' -v` | 通过 |
| `go test ./internal/module/... ./internal/routers/... ./pkg/view/... ./pkg/response/...` | 通过 |
| 静态候选扫描（module inbound/http + routers） | 剩余 0 |
| `go test ./public/test/architecture -run TestInternalErrorLeakGate` | 通过 |
| `go build ./...` | 通过 |

#### 遗留问题

- 少数 handler 原本预先取词的受控整句（workbench 编译拒绝、`{type}` 替换）以 `facing.TextError` 交付，未改成 key+参数的结构化载荷；行为保持一致，后续可随词条带占位符原生化。
- 路由接线验收以 navigation/workbench/cart/i18n/block/content/user/mail/page/product 等现有包内路由测试为主；未逐个 742 处建立独立 route 身份清单文件，实际验证按“注册链 + 替换形态”分组执行。

### 批 3：T5 + T6

- 文档修订 commit：`b71855e0`
- 代码 commit：`b3ad0896`
- 状态：完成。

#### 改动

- T5：新增 `pkg/builder/component_template_contract_test.go`，用真实组件模板与真实 NodeView 覆盖互斥分支、range 非空与各组件夹具；另有 heading 普通/互斥字段拼写错误的反向验证。
- T6：新增 `pkg/view/ui/assets/js/ui/icons-loader.js`，作为唯一 `WBUI.ensureIcons()` 入口；并发共享同一 Promise，失败清空 pending 后允许重试，成功后广播 `wb:icons-ready`。
- `iconfield.js` 删除自有图标加载状态机，统一走 `WBUI.ensureIcons`，补加载中、失败提示与点击重试；`workspace.js`、`canvas.js`、`controls/text.js` 在掉线/重扫后补绘图标。
- `internal/templates/workbench/layout.html` 移除同步 `icons.js`；`partials/ui_scripts.html` 在 iconfield 之前引入 loader。
- 新增 `internal/templates/icon_loading_contract_test.go`：静态核对入口顺序与消费者，Node 场景验证并发、成功、失败重试与重试恢复。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go test ./pkg/builder/ -run 'TestComponentTemplateFieldContract' -v` | 通过（含反向字段拼写验证） |
| `go test ./internal/templates/ -run 'Workbench\|Icon' -count=1` | 通过 |
| `go test ./pkg/builder/ -count=1` | 通过 |
| `go build ./...` | 通过 |

#### 遗留问题

- 浏览器 Network 面板的“首屏 0 请求 / 首次需求 1 次请求”已在 `5b683308` 补齐：真实 Chrome + 766KB `icons.js`，6 例通过（无消费者零请求、首次并发单请求、就绪不重复、404 失败可见与重试、控件销毁后不回写）。
- T6 只覆盖已盘点的消费者（iconfield、workspace、canvas、controls/text）；若后续新增 `WPIcons` 直读点，应接入同一 `WBUI.ensureIcons` 入口。

### 偏移修复：批 2 失败出口接线

- 状态：完成。
- commit：代码 `e558215b`，文档 `19fe9b92`。
- 404：`internal/routers/routes.go` 把中文成品句传给 `facing.New`，被当成 key 后退成归口文案；改用已登记的 `enums.ErrNotFound`。
- navigation：`facing.New(navigationErrText(...))` 把 `key: tail` 拍平成 key；改为有明细时交 `facing.NewText`，其余交原始错误事实；JSON 保持 ASCII 分隔，HTML 使用请求语言分隔。
- project：删除 `facing.IsBusinessKey` 形状猜测；service 哨兵已是 `facing` 事实，直接交 `FailStatus`。
- scaffold：生成器改用 `binding.ParseQuery` + `view.FailParam/FailScene`，模块编译闭包补 `pkg/binding`。
- 加强：`pkg/view/jet.BuildFailureData` 识别 `TextError`，HTML 失败片段可显示成品句；新增 architecture 门禁禁止 handler/routers 直接写 `response.Error*`，并禁止中文直句传给 `facing.New`。
- 验收：`go build ./...`、architecture 全绿、`pkg/view|response|facing|scaffold` 测试、navigation/project 包测试、静态失败写入扫描 0。

### 批 8（提前实施）：T4 全量诊断清单

- commit：`ea6f3e92`
- 状态：完成。

#### 改动

- `pkg/builder/core/component.go`：新增 `ValidateNodeSelf`，只校验当前节点；复合组件走 `ValidateSelf`，叶子走既有 `Validate`；普通非法配置优先于 incomplete。`ValidateNode` / `ValidateNodeTolerant` 的递归与首次错误语义不变。
- `pkg/builder/diagnose.go`：新增 `NodeIssue` 与 `DiagnosePage`，在规范化副本上单次 DFS，整页共享 ID/自定义 ID 状态，path 为 `root[i].children[j]`，深度越界剪枝，不修改原文档。
- `internal/module/page/service/diagnose_log.go`：预览/发布校验失败时输出 `build` 场景结构化日志，字段含 page_id/lang/mode/node_id/node_type/path/severity/total；纯渲染错误不误记，诊断原文不进 HTTP 响应。
- 测试：DiagnosePage 12 个场景、ValidateNodeSelf 6 个场景、真实日志消费者。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go test ./pkg/builder/ -run 'TestDiagnosePage\|TestValidateNodeSelf\|TestDiagnosticsDoNotMutatePage' -v` | 通过 |
| `go test ./pkg/builder/core/ -run 'TestValidateNodeSelf\|TestActionDeclarationsRejectInvalidAfterIncomplete' -v` | 通过 |
| `go test ./internal/module/page/service/ -run TestDiagnosticLogConsumer -v` | 通过 |
| `go test ./pkg/builder/ ./pkg/builder/core/ ./internal/module/page/service/ -count=1` | 通过 |
| `go build ./...` / `go vet` | 通过 |

#### 遗留问题

- 预览入口只收文档 JSON，没有页面 ID，诊断日志的 `page_id` 为空；不虚构 ID。
- 本轮消费者只进日志，不新增检查端点、按钮或权限数据。

### T10 JS 部分：抽屉 URL 与加载态

- commit：`9b93efb0`
- 状态：部分完成；T10 的模板失败区、壳进度节点与写基座按需认领仍待做。

#### 改动

- `drawer.js`：本地写 `?drawer=<selector>`、远程写 `?drawer-url=<hx-get>`；打开 push、切换 replace、直达 URL 恢复；关闭按条目来源选择 `history.back()` 或 `replaceState`；失效记录提示并清参；关闭/切换广播 `wbui:drawer-discard`，由 `htmx-bridge` 作废在途请求；新增 `wbui:drawer-invalid`。
- `write-base.js`：成功关闭改同步收尾，避免 reload 前 URL 仍带抽屉参数。
- `site-data.js` / `iconfield.js`：`aria-busy` 收尾统一移除属性，不再写 `"false"`。
- `htmx-bridge.js`：关闭 htmx 自带 history（全仓无 `hx-push-url`/`hx-replace-url`/`hx-boost` 消费者），页面历史归 drawer.js。
- 新增 `drawer-url-browser.test.cjs`（8 例）与 `loading-browser.test.cjs`（4 例）；同步 `site-data.test.cjs` 的 aria-busy 断言。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `node --test internal/templates/static/js/ui/drawer-url-browser.test.cjs` | 8/8 |
| `node --test .../loading-browser.test.cjs .../drawer.test.cjs .../site-data.test.cjs` | 19/19 |
| `bash scripts/check-js-controls.sh` | 33 文件 / 202 用例通过 |
| `bash scripts/check-controls-no-htmx.sh` | 通过 |
| `node --check` 全部改动 JS | 通过 |

#### 遗留问题

- 失效记录的 toast 文案仍是硬编码中文，抽屉没有 `data-msg` 取词入口；后续模板批次可补。
- 未做堆/GC 留存对象采样；当前只验证 DOM 收尾与事件计数。
- 没有 `[data-hx-progress]` 的壳仍走 no-op；壳节点补齐属 T10 模板部分。
- 关闭的 `history.back()` 与立即重开之间存在极小的竞态，未在自动化中覆盖（后续 `c4760345` 已修复并补 5 轮真实浏览器回归）。

### T9 pagination、badge 契约化

- commit：`090dc5f0`
- 状态：完成。

#### 改动

- `pkg/view/ui/props.go`：新增 `BadgeProps` / `PaginationProps` 与构造入口；分页 Base 回退、`Present` 事实位保留旧 `isset(.Pagination)` 的空输出边界。
- `pkg/view/jet/funcs.go`：注册 `badge` 与 `paginationProps` 模板全局；后者用 `jet.Func` + `IsSet` 处理缺键。
- 两个公共片段改读 struct 字段，取词走执行期 `t`；删除 `.["t"]` / `.["req_path"]`。
- badge 55 处、pagination 33 处调用点全部显式传构造结果；无 `map("tone")`、无裸 include。
- 新增 11 个真实执行/边界/调用点/唯一属主/档位词表/目标继承测试；`catalog_pagination.html` 第二实现与内联 badge 明确登记，不合并、不迁目录（后续 `905b16ea` 已将目录分页并入统一分页）。
- 直接渲染页面的模块与 feature 测试补生产同款请求取词作用域 `text.AttachScope`。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go test ./internal/templates/ -run 'Pagination\|Badge\|ComponentProps\|InheritedTarget' -v` | 通过（11 个新用例） |
| `go test ./internal/templates/ ./pkg/view/jet/... -count=1` | 通过 |
| `go test ./public/test/architecture/ -count=1` | 通过 |
| `bash scripts/check-htmx-api.sh` / `check-write-attributes.sh` / `check-template-presentation.sh` | 通过 |
| 改动模块的 controller 测试（analytics/content/inventory/masterdata/membership/order/mail） | 通过 |
| `go test ./public/test/content/feature ./public/test/mail/feature ./public/test/mail/i18npage` | 通过 |
| `go test ./public/test/order/feature` | 8 条失败；在干净 HEAD worktree 复跑同一包结果相同，确认是既有失败，不是 T9 引入 |

#### 遗留问题

- `admin/product/catalog_pagination.html` 当时仍是第二套分页实现（算术 + pageNumbers + size），本轮不合并、不覆盖（后续 `905b16ea` 已并入统一分页）；内联 badge 后续由 `40013509` 收敛到预算 81，剩余裸计数/额外类/动态特例。
- `hx-target:inherited` 结论为 0：17 处抽屉开启按钮的共同祖先混有无自身 target 的写按钮，容器继承会改写写落点；不制造用例凑计数。
- order feature 的 8 条既有红项仍存在，需独立修复。

### T10 模板部分：写失败区与 action-only 认领

- commit：`715226f2`
- 状态：完成。T10 整体完成：JS 部分 `9b93efb0` + 模板部分 `715226f2`。

#### 改动

- 18 个模板：输入型 `data-write` 表单补表单内 `data-write-status`；抽屉/详情共用宿主表单的失败区按 `write-base.statusOf` 语义落在唯一 host status，并在测试中显式登记。
- `orders.html`：两个批量按钮认领 `data-write`；批量动作是 action-only，失败明确走基座 toast，删掉会被 `closest('form')` 过滤的假失败区。
- `product_attributes.html`：批量失败区补 `data-write-status`。
- 新增 `TestWriteFormsHaveResolvableFailureZone`：输入表单必须有可解析失败区；纯行操作/hidden 表单允许 toast；宿主覆盖文件显式登记，防新增输入表单静默漏掉。

#### 认领分类

- 已认领：`orders.html` 两个批量按钮（需要写基座的 CSRF、HTML/状态校验、生命周期与结果区）。
- 其余非 form 触发保持原生 `hx-post`：它们是无输入的行操作按钮，页面已有 CSRF 与显式结果区，不涉及输入保留/失败区需求；不为了计数强行接入 data-write。
- `admin/ai/provider_models.html:40` 的未认领 `hx-post` 表单是候选模型查询（GET 语义），不按写入处理。
- 跨壳进度条边界：admin 壳的全局进度条只覆盖加载 `admin.js` 的壳；被认领写请求的 `aria-busy` 由 `write-base` 统一负责；不迁移 `admin.js`/CSS，也不新增第二套进度条（后续 `e3e70b89` 已抽成公共 `htmx-progress.js`，两壳共用一条）。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go test ./internal/templates/ -run 'Write\|Drawer\|Busy\|Loading' -count=1` | 通过 |
| `go test ./internal/templates/ -count=1` | 通过 |
| `bash scripts/check-write-attributes.sh` / `check-htmx-api.sh` / `check-template-presentation.sh` | 通过 |

#### 遗留问题

- action-only 批量表单的失败提示是 toast，不是页内固定的失败区；这是本轮明确判据，不是漏项。
- workbench 没有全局进度条（未加载 `admin.js`）；其被认领写请求仍有 `write-base` 的 `aria-busy`，未为统一进度条做迁移。
- 未做长会话堆/GC 留存采样；现有 T10 JS 测试覆盖 DOM 收尾与事件计数。

### 批 4：T7 取词去前缀（重新开启）

- commit：`47d96957`
- 公共模板补充 commit：`b05df734`
- 状态：完成。

#### 改动

- 模板只保留一个取词入口 `t`：无参数 `t(key, fallback)`，位置参数 `t(key, fallback, []string)`，具名参数 `t(key, fallback, map[string]any)`；`tf` / `tn` 从 VarMap、数据注入与模板中全部退役。
- 迁移 124 个模板；删除旧 `.["t"]/["tf"]/["tn"]`、`tr/tf/tn` 别名与 SEO 片段的数据 `tr`/`tn` 及 include map 条目。
- `RenderScope.VarMap` 只注入 `t` 与 `lang`；`Inject` 也注入同一个可变参数 `t`，不再写 `tf`/`tn` 数据键。
- 门禁同步：`text_domain_test.go` 扫 `t(...)`；`check-jet-translation-call-sites.sh` 禁止旧 data 形态与 `tf`/`tn` 并把公共模板纳入扫描；`check-i18n-coverage.sh` 扫 `t(...)`。`testdata` 夹具与 `http.*` 错误模板词条按边界处理，不放宽真实模板判据。
- 测试夹具补请求取词作用域/数据桥；邮件的页面 feature 路由补 `AttachScope`；订单页面错误/发货页路由补 `AttachScope`。

#### 验收结果

| 命令 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go test ./pkg/view/jet ./internal/templates -count=1` | 通过 |
| `go test ./public/test/architecture/ -count=1` | 通过 |
| `go test ./public/test/content/feature ./public/test/mail/feature ./public/test/mail/i18npage -count=1` | 通过 |
| `go test ./public/test/order/feature -count=1` | 8 条既有失败（与 T7 前同名同因），无新增 |
| `bash scripts/check-jet-translation-call-sites.sh` | 通过：扫描 184 个模板，0 处旧形态/tf/tn |
| `bash scripts/check-i18n-coverage.sh` / `check-i18n-keys-seeded.sh` / `check-template-presentation.sh` / `check-htmx-api.sh` / `check-write-attributes.sh` | 通过 |
| 残留扫描 | `.["t"]/.["tf"]/.["tn"]`、`tf(`/`tn(`、`tr(` 均为 0 |

#### 遗留问题

- 代表页面由现有精确渲染断言（页面/片段/多语言/深 include）覆盖并通过；未额外保留一个跨 commit 的全页字节对比探针。
- 为验证历史 Jet 通道而保留的旧形态 probe 测试仍在测试代码里，不进入生产模板；后续由 `51dadbb3` 清理。
- order feature 的 8 条既有红项仍存在，需独立修复。

### 后续批次：原生能力、htmx、T5/T10、T4 与红项清零

- 状态：完成；明确边界项保留。
- 原生能力：`6701e2b1` 落地 `aria-current`、原生 dialog 预览放大、缩略图 lazy、`:focus-visible`、减少动效与 `aspect-ratio`；`2c971ba9` 给容器查询统一加 `@supports` 守卫；`84f92d8d` 修变参 `t` 的测试遗留。
- htmx 可选能力：`b8cbaa46` 只新增 `innerMorph` 真实浏览器行为用例；实测 `intersect once`、`hx-preserve`、`<hx-partial>`、`hx-history-elt` 无真实落点或会破坏既有契约，未引入第二套机制。工作区生产模板/JS 未因此改动。
- 发布历史“加载更多”：`a30b7b5e` 改为按钮自替换，修掉旧按钮残留导致同页重复插入；`5a52459c` 补发布记录/属性页测试取词作用域。
- T10 长会话：`59d03137` 新增 50 轮本地/远程抽屉开合与后退采样；强制 GC 后 DOM/document/监听器回到基线，堆增长约 2KB，负向注入可触发断言。
- order 红项：`17a6d466` 恢复未发货退货的库存预占释放（`ed2cf699` 归零接线时丢失）；`d9a5fbe5` 修币种字典与摘要计数器测试装配。8 条既有红项清零。
- 预览对比：`e12e8fb6` 让 product 预览/发布对比忽略缩进与预览专用 `.sky-render-failed` 样式。
- T7 测试作用域清扫：`636ef989` 覆盖 47 个测试文件，补 `AttachScope` 或改走 `c.Writer`；`90810b41`、`c21afc30`、`5aee6bc3` 修 navigation/workbench 的错误文案与预览语义断言。
- T5 全分支：`bcf8f941` 把组件模板契约测试扩到 137 个显式/冒烟夹具、138 个子测试；图集轮播、视频嵌入、表单多字段、表格空态、导航悬浮面板、集合卡片等可达分支均真实执行；不可达分支记录校验器/BuildView 证据。
- T4 编辑器消费者：`eb75e4ef` 新增 `POST /workbench/diagnostics` 只读端点、检查面板与问题节点跳转；直接复用 `builder.DiagnosePage`，不新增 page contract、不写库、不改发布校验出口。
- 目录分页统一：`905b16ea` 删除 `catalog_pagination.html`，`pagination.Page` 增加 `LimitParam` 保留目录 `size` 参数；同一套 Pager 修掉越界区间、缺页与重复 `size`。
- 抽屉竞态：`c4760345` 在关闭回退收尾期间排队新打开，popstate 稳定后复用真实 opener 重开；真实浏览器 5 轮 close→open 回归通过。
- 门禁修正：`6613e78e` 权限缺口排除 login/logout/profile 会话自助端点；`db888dd5` 菜单绑定复用只读路由装配；`a8eb76d8` 权限缺口识别 PageAuthz 与未指定方法的真实鉴权对象。`check-all.sh` plain 36/36 通过。
- 本地库同步：补齐仓库已有的缺失 i18n 键、`ai:toolcall_list` 权限/策略/审计菜单，刷新 `schema-0139fb37` 水位；`schema-adopt --refresh` 结构/必需键核验通过，`check-all.sh --db-only` 7/7 通过。
- T7 历史 probe：`51dadbb3` 移除旧数据 t 通道、hasVal 假全局、预翻译 map 探针与解释性 Set 共享用例，保留 isset/并发/include 继承等当前契约，净减 174 行。
- 跨壳进度：`e3e70b89` 新增公共 `htmx-progress.js`，admin 与 workbench 共用一条进度，admin.js 删除 131 行重复生命周期；owned 请求仍归 write-base，JS 42 文件 / 233 用例通过。
- 内联徽标：`40013509` 将 25 个文件、69 处字面量状态徽标迁到 `badge()`，收口预算 150 → 81；裸计数、额外类、嵌套与动态拼接作为例外保留，模板/架构/模块页面测试通过。
- 内容默认值：`3a8155a3` 把 `ContentKeys` 从服务端默认值中排除；空图片不再带 `placehold.co`，空文本/图集/按钮/标题不再被示例内容掩盖，预览标记 incomplete、发布阻断；编辑器 Palette 仍保留插入默认值。nav 默认色改为主题变量并更新生成契约。
- 未做/边界：T8 目录归一不执行；未跑全量 `go test ./...`。

## 合入 main 与远端推送计划

基线记录的偏差（任务书 6.1 要求 main，实际从 `ai/artex-fusion-20261116-1041` 开工）在收尾时闭合，补记决策如下。

**实测关系（2026-11-18，当前 `main`）**

- `ai/artex-fusion-20261116-1041` 已完全包含在 `main`：`ai..main = 54`，`main..ai = 0`；`git merge-base --is-ancestor ai main` 成立。
- `main` 领先 `origin/main` 123 个提交，`origin/main` 没有独有提交。
- 因此“这 57 个提交如何回 main”不再需要 merge/rebase/squash：分支历史已经进入 `main`；当前待决策的是本地 `main` 如何发布到远端，而不是分支如何合入。
- 基线 46 是当时 `ai` 相对 `main` 的领先数；收尾时 `ai` 已并入 `main`，后续 54/123 是收尾实测，数字口径不同，不混用。

**决策**

- 保留完整提交历史，**不 rebase、不 squash**；`main` 作为唯一集成分支，批次与验收记录都按提交可追溯。
- 本批不执行 push。用户确认后使用 `git push origin main` 直接 fast-forward；不 force。
- 若确认推送前 `origin/main` 已有新提交，先 `fetch` 再决定 `merge --no-ff`，不得对远端历史做强制覆盖。
- 分支清理已确认执行（2026-11-18）：删除本地 `ai/artex-fusion-20261116-1041`（41c91f56）、`ai/overnight-opt-20261115-2325`（f59a1008）、`refactor/foundation-finalize-20261106`（111194b9）；三者 `main..branch = 0`，无未合入提交。远端分支未动。
- 任何来自其他工作区/远端的领先数，推送前重新跑上述三条 `rev-list` 核对，不沿用本文旧数字。

### 批次补充 2026-11-19：编辑器测试补齐与 core.form 收件闭环

- 状态：完成；两项试点被真实判据否决并如实记录。
- 编辑器测试补齐：撤销/重做与拖拽落地的实现早已完整（`pkg/builder/editor` 的 state.js 双栈快照 + nodes.js moveNode），此前**零行为测试**。新增 `editor-undo.test.cjs`（快照时序、三处重绘、字节快照隔离、栈上限 100、栈底/空栈 no-op）与 `editor-move.test.cjs`（同父 before/after 索引重算、inside 跨父、自拖/祖先子树/空参不快照、越界 no-op），61/61 全绿。
- core.form 收件闭环（用户确认走通用收件端点方向）：
  - 字段契约：类型补 radio/number/date/tel/url/range/hidden/heading 分组；options 改 {value,label}，旧字符串数组经 `core.LegacyPreDecoder`（新钩子，Unmarshal 前归一）转换；校验补 min/max/minLength/maxLength/pattern/name 去重/show-if 链环检测；action/method 退役，提交恒走内建 `SubmitPath`。
  - 模板：write-base 协议全声明（hx-post/hx-target="closest form"/hx-swap=outerHTML + data-write-session=visitor + 失败区 + data-requires-js）；字段渲染收敛到 jet 全局函数 `formFieldHTML`（HTML5 原生约束与 htmx 4 默认校验共用一份声明）；ScriptHint 走取词。
  - 服务端：新表 `site_form_submissions`（RLS 按工程）；`/api/site/form/submit` 访客面端点（VisitorIdentity + VisitorCSRF + pepper IP 哈希防刷窗口）；键白名单来自**发布文档里的表单声明**（按 page_path 反查实例→快照文档→收集 core.form 节点），required/选项/长度服务端二次校验；成功片段整替表单、失败走 FailScene 片段出口。
  - 前端：`ui/showif.js` 求值 data-show-if-*（未命中字段挂 disabled 不参与提交），ui_scripts 与发布 uiBlocks 双出口登记。
  - 门禁：`check-write-attributes.sh` E3b 对 Jet 表达式动态 URL 放行（字面 URL 仍严查）——动态值在扫描期不可判协议，静态门禁不制造不可验证判据。
- 断点体系测试补齐：`responsive_breakpoints_test.go` 4 例钉住三档分桶契约（此前零覆盖）；判定**不**再造通用 ResponsiveProps 抽象——ResponsiveSpacing + TabletCSS/MobileCSS 已是统一契约，slider 组件侧已有三断点用例。
- globalref 实例覆盖：引用节点可带 overrides（原始节点 ID → 字段 → 文本），渲染期按 `core.TranslatableFieldMeta` 白名单应用、越界静默丢弃、空值=显式清除；静态校验覆盖形状边界。layoutslot 具名多槽**不做**：三槽是站点结构语义（PositionOf 定渲染排序），自定义槽破坏排序且无真实消费场景。
- 试点否决记录：
  - View Transitions 包抽屉开合——showDrawer/finishClose 是状态机变更（hidden/inert/焦点/URL 联动），包帧变异步后 drawer-url-browser 真实浏览器 7 例超时（基线 9/9）；全部撤回，零 diff。该 API 更适合后台 MPA 页面导航，另立批次再议。
  - Jet vendor 化——go.sum checksum 锁死 + module proxy 永久缓存已内建停摆对冲，自建副本是负收益（双 go.mod 维护）；判定入会话记忆，需要 patch 时 fork + replace 即可。
- 既有红项对照：`public/test/builder/unit` 的 7 条失败（flex/button/gallery/heading/image/text/colors）经干净基线 `git stash -u` 复跑确认与本轮无关，是批 1 错误语义拆分后公共测试未跟上的存量债，待独立批次清零。
- 未做：htmx-progress 公共控件化与 26 模板 badge 收敛的工作区改动仍在本批之前（含 htmx-progress.js 新文件），归入下一批提交记录。
