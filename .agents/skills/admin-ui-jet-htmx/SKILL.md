---
name: admin-ui-jet-htmx
description: 写 go_wp 后台页面与局部界面时使用：list_shell/form_shell/form_field/drawer_shell/createdLink 等标准部件、全局短标签与 HTMX 4 写操作配对。
---

# 后台 UI：Jet + HTMX

## 何时触发

- 新增/改后台列表页、编辑页、抽屉片段、空态、分页、徽标或新建成功片段。
- 写表单、错误回显、成功后导航/刷新/关闭。
- `check-write-attributes` / `check-htmx-api` / 空态门禁报红。

## 先读

- [docs/ui-components.md](../../../docs/ui-components.md)：唯一部件字典（参数表 + 复制即用示例，含 `<x-...>` 声明式标签语法糖）。
- [internal/templates/CLAUDE.md](../../../internal/templates/CLAUDE.md)：模板侧契约。
- 黄金样板：`internal/templates/admin/ai/sessions.html`（`<x-list-filter>` / `<x-list-card>` / `<x-slot:actions>` / `<x-search>` / `<x-segmented>` / `<x-multiselect>` / `t="key"` / `:href` 声明式样板）、`internal/templates/admin/inventory/drawers/inventory_reason_{new,edit}.html`。

## 操作清单

1. 整页：`{{extends "../layout.html"}}`，覆盖 `pageTitle` / `topbarTitle` / `head` / `body`。
2. 优先使用引擎内置编译期标签语法糖（无需手写 `{{import}}` 与 `*Open/*Close`）：
   - 壳组件：`<x-list-filter>`、`<x-list-card>`（配 `<x-slot:actions>` / `<x-slot:toolbar>` / `<x-slot:footer>`）、`<x-card>`、`<x-table>`（配 `<x-slot:head>`）、`<x-bulk-bar>` + `<x-bulk-btn>`、`<x-form>`、`<x-drawer>`、`<x-field>`、`<x-modal>`；
   - 按需区块：`<x-widget>`（配合后端 `c.Fragment(...)` 与 `canAccess` 权限门控）；
   - 筛选组件：`<x-search>`、`<x-segmented>`（内嵌 `<option value="..." t="...">` 自动比对 `:value`）、`<x-multiselect :options="..." :value="...">`、`<x-select>`、`<x-filter-reset>`；
   - 属性糖：`:href`/`:action`（自动包裹 `safeURL`）、`:disabled`/`:hidden`（布尔条件输出）、`t="key">中文兜底<`、`t:placeholder="key|中文兜底"`、`x-if="cond"`、缺键安全 `??`。
3. 列表与表格只读收敛：`import "../partials/list_shell.html"` → `listFilterOpen/Close`、`listCardOpen()`（单列表页不传 `title`，仅多卡/分区页传分段子标题）；表格复用 `import "../partials/table_shell.html"`（`tableOpen(..., selectable=...)` / `tableHeadClose` / `tableRowCheck` / `tableEmptyRow` / `tableClose`）。
   - **纯接口权限探针（已全面退役 `.Buttons` / `data-perm` / `hasPerm` / `perm=`）**：统一用 `canAccess("/api/...", "POST")` 计算行内写操作（`canUpdate`/`canDelete`/各动作）与 `canBulk` / `hasActions`；
   - 无任何操作权时隐藏 `<th class="col-actions">` 与 `<td class="col-actions">`，无批量权时隐藏 `col-check`、`<x-bulk-bar>` 与隐藏写表单，并按可见业务列动态计算 `colspan`（禁止硬编码静态列数或留空操作列）；
   - 详情页/概览页写操作卡片同样按 `canAccess(...)` 整卡或按按钮隐藏；
   - 读门禁页面/抽屉中禁止在 `formClose`/`drawerClose` 写死 `allowed=true`，必须传 `allowed=canAccess(...)`（仅 GET 路由已挂 `PageAuthzAs`/`GuardPageAs`/`GuardFragmentAs` 的专页写抽屉允许 `allowed=true`，受 `template_authz_gate_test.go` 守卫）。
4. 按需拉取（`<x-widget>` + `PrepareFragment`）vs 首屏直出决策：
   - 满足「跨页复用 / 独立数据源 / 独立权限 / 耗时慢查询」任一条件的区块，拆分独立 `c.Fragment(...)` 端点（自动经 `PrepareFragment` 注入 `canAccess`、CSRF、CSP nonce、资产版本），外层用 `{{if canAccess(...)}}` + `<x-widget>` 按需加载；嵌套页签中的隐藏子页签组件切勿提前预取，只在页签可见时触发；
   - 主列表表格、页顶 KPI 及与主表同查同构的轻量小块保持首屏同步直出（避免 CLS 与无效请求），跨模板复用拆入 `components/*.html` 通过 `{{include}}` 组合。
5. 表单：`form_shell.html` + `form_field.html`（词条 key 为 1–15 字符扁平 ASCII，不写点分路径）
   ```jet
   {{yield formOpen(id="reason-new-form", action=sprintf("/admin/inventory/reason/create?%s", .ListQuery), next=cancelHref)}}
       <div class="form-grid">
           {{yield fieldOpen(id="rs-new-code", label=t("invRsCode", "原因 code"), required=true)}}
           <input class="form-input" id="rs-new-code" type="text" name="code" required>
           {{yield fieldClose()}}
       </div>
   {{yield formClose(cancelHref=cancelHref, cancelLabel=t("uiActionCancel", "取消"), saveLabel=t("uiActionSave", "保存"), allowed=canAccess("/api/inventory/reason/create", "POST"))}}
   ```
6. 抽屉片段：`drawer_shell.html` 的 `drawerOpen` / `drawerClose`；标题栏与关闭按钮由 layout 全局抽屉提供，片段不重复。
7. 新建成功：一行 `{{createdLink(message, href, label, link)}}`；`link` 只允许 `data-[a-z0-9-]+`，发起表单用 `data-write-nav="[data-...]"` 声明。
8. 全局短标签与引擎原语：
   - 短标签：`badge` / `taskBadge` / `aiJobBadge` / `severityBadge` / `emptyState` / `pagerBar` / `csrfField` / `createdLink`；
   - `pkg/view/engine` 模板原语：具名槽位（`slot` / `slotRaw` / `yieldSlot` / `hasSlot`）、`includeFirst`、`classList`、`isLast`。
9. 日期筛选统一 `include` `partials/date_filter.html`（`daterange.js` 已在 `ui_scripts.html` 同步加载，不再手写裸 `input[type="date"]`）。
10. 单体优先（站点工程隐藏）：筛选条与新建表单仅在 `{{if len(.Projects) > 1}}` 时渲染站点工程下拉，单站用 `<input type="hidden" name="project" value="{{selectedProject}}">` 静默透传；空工程时页面 GET 安全回退空态，禁止直接返回 400 白板。
11. 写表单标准属性：`data-write` + 唯一 `hx-post` + `hx-target="find [data-write-result]"` + `hx-swap="innerHTML"` + `hx-sync="this:drop"` + `hx-disable="findAll button:not(:disabled)"`。
12. 失败只进 `[data-write-status]`；成功去向由 `next` / `reload` / `close` 声明。
13. 空态整行进 `tbody`（`colspan` 按实际可见列计算），表头常驻。

## 主题、过渡与边界红线

- **控制面零内联样式与严格 CSP**：控制面 CSP 已去掉 `unsafe-inline`，所有后台/编辑器模板禁止出现 `style="..."` 属性与 `<style>` 标签（`TestControlPlaneHasNoInlineStyle`）；动态脚本、图标库与富文本懒加载统一携带 `?v={{.AssetVersion}}` 并按无版本路径去重。
- **全局主题令牌统一**：自定义后台/画布 CSS 一律消费 `theme.css` 的 `--c-*` / `--sky-c-*` / `--shadow-*` / `--motion-*`（原生适配亮/暗双主题），禁止硬编码浅色背景与独立悬浮色。
- **全站表格与布局百分比优先**：表格列宽、面板分栏与容器尺寸优先使用百分比（`%`）、弹性比例（`fr`）及流体函数（`clamp()` / `minmax()`），避免写死固定 `px` 宽度，便于全站统一调整并满足 `check-multidevice-css.sh` 的 `fixed-px-width` 门禁。
- **表格操作列（`.data-table .col-actions`）20% 固定占比 + 自动换行**：后台列表操作列固定占表格总宽的 **`20%`**（`width: 20%`），单元格内允许操作按钮自动排序换行（`white-space: normal`，单个按钮保持 `white-space: nowrap` 与紧凑间距），杜绝多操作按钮横向排成一整长条撑破视口或强迫横向滚动。
- **防闪烁（FOUC/CLS）**：`ui.css` 已全局兜底 `[hidden] { display: none !important; }`；卡片视图首绘直接匹配 `table.data-table`；`layout.html` 已全局启用跨文档 `@view-transition` 与 `<link rel="expect" href="#adminMainContent" blocking="render">`。
- **Jet 定义界面**：Go 不拼 HTML/属性/界面 URL；模板直接 `t(key, 兜底)`。
- 不引入 SPA；不写 JSON→DOM 解释器；不恢复 v2 属性或驼峰事件。
- 公共片段只在 `pkg/view/ui/templates/admin/partials/` 一份，应用目录不保留副本。
- `pkg/view/ui/templates/ui/*.jet` 是组件控件，不是后台表单控件。

## 验收

```bash
go run ./cmd/assetbuild && go run ./cmd/assetbuild -check   # 改了 CSS/TS 源时
bash scripts/check-ts-typecheck.sh
go test ./internal/templates/... ./public/test/viewtest/...
go test ./internal/templates -run 'TestAdminReadonlyTablesHideActionsAndChecksAcrossDomains|TestTemplatesDoNot|TestDrawerFragments'
go test ./public/test/architecture -run 'TestControlPlaneHasNoInlineStyle|TestAdminTemplate'
go run ./cmd/jetcheck -dir pkg/view/ui/templates -lang-dir=
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-empty-state-table-head.sh
bash scripts/check-i18n-keys-seeded.sh
```

## 抽屉入口示例

```html
<button type="button" class="btn btn-sm btn-ghost"
        data-drawer-open data-drawer-size="wide"
        hx-get="/admin/inventory/warehouses/edit?project={{selectedProject}}&amp;id={{w.ID}}"
        hx-target="#admin-drawer-body" hx-swap="innerHTML"
        data-drawer-title="{{ t("uiActionEdit", "编辑") }}">{{ t("uiActionEdit", "编辑") }}</button>
```

## 自查

- 每个写表单只有一个 hx 写方法、错误槽在表单内、保存按钮 `data-requires-js hidden`。
- 新增文案 `t(key, 兜底)` 的 key 已 seed（zh-CN + en-US）。
- 空态、分页、徽标没有第二份手写实现。
