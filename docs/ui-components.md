# 后台 UI 部件手册

本手册是后台页面（`internal/templates/admin/**`）的**唯一标准写法字典**。新模块一律按本手册写；存量页面按业务迭代分批迁移。
规则来源是 [AGENTS.md](../AGENTS.md) 与 [internal/templates/CLAUDE.md](../internal/templates/CLAUDE.md)，本手册只给可复制的最小用法。

黄金样板：`internal/templates/admin/ai/sessions.html`（新 `<x-...>` 声明式标签语法 + 筛选栏 + 列表卡插槽）、`internal/templates/admin/inventory/drawers/inventory_reason_{new,edit}.html`（抽屉表单）。

> 所有片段实体属主在 `pkg/view/ui/templates/admin/partials/`，业务目录不保留副本。
> 取词只有两个出口：模板里的请求级 `t(key, 兜底)`（或编译期语法糖 `t="key"` / `t:attr="key|兜底"`），与 JSON 出口的 `pkg/response`。
> **Go 不写界面**：标签、属性、URL、HTMX 目标归 Jet；Controller 只选模板、交业务事实。

---

## 零、声明式 `<x-...>` 标签与属性语法糖（推荐标准写法）

`pkg/view/engine` 已在编译期内置 1:1 保行号的类 Blade/Vue 标签语法糖（零运行时损耗，`cmd/jetcheck` 与词条门禁原生支持）。**新写或迁移后台模板一律优先使用以下语法，不再手写顶层 `{{import "../partials/..."}}`、`xxxOpen/xxxClose`、`slotRaw(sprintf(...))` 或冗余 `isset(...)`：**

| 语法 | 编译期行为与示例 |
|---|---|
| `<x-list-filter>...</x-list-filter>` | 自动引入 `list_shell.html` 并展开为筛选卡外壳 |
| `<x-list-card>` + `<x-slot:actions>...</x-slot:actions>` | 自动展开 `listCardOpen/Tools/HeadClose/Close`；支持 `actions` / `toolbar` / `footer` 块级 HTML 插槽（插槽内动态变量自动 HTML 转义，无需 `sprintf`） |
| `<x-card>` / `<x-drawer>` / `<x-form>` / `<x-field>` / `<x-table>` / `<x-modal>` / `<x-bulk-bar>` / `<x-bulk-btn>` | 自动引入对应 partial 并配平开闭标签（`<x-form>` 与 `<x-drawer>` 自动内嵌 CSRF 与默认「取消/保存」词条，漏闭合编译期直接报行号） |
| `<x-widget>` | 懒加载独立业务组件占位壳：`<x-widget :src=".WidgetURL" trigger="intersect once" authz="/api/order/overview" lines="4" include="#filter" />`（自动引入 `widget_shell.html`；默认按 `src` 纯路径——或显式 `authz` 路径——实时走内存 Casbin 鉴权决定是否渲染，不绑定易变的权限 `code`，内置骨架屏、局部错误态与点击重试，成功由 `hx-swap="outerHTML"` 替换为独立 Fragment） |
| `<x-search>` / `<x-segmented>` / `<x-multiselect>` / `<x-select>` / `<x-filter-reset>` | 筛选控件单标签声明：`<x-multiselect name="provider" :options=".FilterOptions.Providers" :value="f.ProviderKeys" t:label="aiSessColProv\|供应商" t:placeholder="aiSessAllProv\|全部供应商" />`（兼容 `[]string` 与 `{ID, Name}` 结构体切片，自动派生 `id` 与 `aria-label`） |
| `:attr="expr"` | 动态属性绑定：`:href` / `:src` / `:action` / `:formaction` 自动包裹 `safeURL((expr))`；`:checked` / `:selected` / `:disabled` / `:hidden` / `:required` 按布尔真假输出属性；其余输出 `attr="{{ expr }}"` |
| `t="key"` 与 `t:attr="key\|中文兜底"` | `<th t="aiSessColTitle">标题</th>` → `<th>{{ t("aiSessColTitle", "标题") }}</th>`；`t:placeholder="k\|兜底"` → `placeholder="{{ t("k", "兜底") }}"` |
| `x-if="cond"` 与缺键安全 `??` | `<a x-if="!mineOnly" :href="...">` 自动外包 `{{if (!mineOnly)}}...{{end}}`；`.SessionsAction ?? "/admin/ai/sessions"` 对 `nil` 与 `map` 缺键安全回落 |

---

## 一、整页与列表壳

### 1.1 整页布局 `admin/layout.html`

| 项 | 说明 |
|---|---|
| 用法 | 页面 `{{extends "../layout.html"}}` |
| 可覆盖块 | `pageTitle()` / `topbarTitle()` / `head()` / `body()` |
| 职责 | 侧栏、顶栏（唯一页面标题 `<h1>`）、CSRF meta、全局抽屉壳、全局脚本。页面只写内容区 |

> 后台整页标题只通过 `layout.html` 的 `pageTitle()` / `topbarTitle()` 在顶栏展示，正文区不再重复渲染页标题与页面说明文案；若有返回链接、实体状态徽章或操作按钮，使用 `<header class="page-head">` 配合 `.page-head-nav` / `.page-actions`。

```jet
{{extends "../layout.html"}}
{{block pageTitle()}}{{ t("admin.orders.title", "订单管理") }}{{end}}
{{block topbarTitle()}}{{ t("admin.orders.title", "订单管理") }}{{end}}
{{block body()}}
<div class="stack">…内容…</div>
{{end}}
```

### 1.2 列表骨架 `list_shell.html`

成对块（import 后 yield），一个列表页 = 筛选卡 + 列表卡。

| 块 | 参数 | 职责 |
|---|---|---|
| `listFilterOpen()` / `listFilterClose()` | — | 筛选卡外壳；无筛选整块省略 |
| `listCardOpen(title="")` | `title` 可选（已取词） | 列表卡 + 标题行；**单列表页不传 `title`**（避免与顶栏重复），多卡/分区页传分段子标题 |
| `listCardTools()` | — | 视图切换 / 字段显示 / 刷新（脚本接管） |
| `listCardHeadClose()` | — | 关闭标题行 |
| `listCardClose()` | — | 关闭列表卡 |

```jet
{{import "../partials/list_shell.html"}}
{{yield listFilterOpen()}}
    <form class="filter-fields" method="get" action="/admin/masterdata/changes">
        <input class="form-input" name="keyword" value="{{.FilterKeyword}}">
        <button class="btn" type="submit">{{ t("admin.admins.action.filter", "筛选") }}</button>
    </form>
{{yield listFilterClose()}}
{{yield listCardOpen()}}
    <a class="btn btn-sm btn-primary" href="/admin/x/new">＋ {{ t("admin.common.action.create", "新建") }}</a>
    {{yield listCardTools()}}
{{yield listCardHeadClose()}}
    {{yield tableOpen(cls="data-table")}}…{{yield tableClose()}}
    {{pagerBar(.Pagination, .["req_path"])}}
{{yield listCardClose()}}
```

### 1.3 批量条 `bulk_bar.html`

`bulkBarOpen(count)` 打开外壳与计数行，中间写页面自己的按钮/字段，`bulkBarClose()` 关闭。
`bulkBtn(label, cls, confirm, danger)` 是标准提交按钮（可省参数）。

```jet
{{import "../partials/bulk_bar.html"}}
{{yield bulkBarOpen(count=t("admin.common.bulk.selected", "已选 {n} 项"))}}
    <button data-requires-js hidden type="submit" class="btn btn-sm" name="status" value="active">{{ t("admin.inventory.reasons.enable", "启用") }}</button>
    {{yield bulkBtn(label=t("admin.common.bulk.delete", "批量删除"), confirm=t("admin.menus.confirm_delete", "确认删除？"), danger=true)}}
{{yield bulkBarClose()}}
```

### 1.3.1 表格骨架 `table_shell.html`（声明式多选开关）

`table_shell.html` 将横向滚动容器、`<table>`、`<thead>` 与首列多选框收敛成统一声明式部件，默认**关闭**多选（`selectable=false`），由使用表格的页面按需传 `selectable=true`（或权限布尔变量如 `canDelete`）启用。

| 块 | 参数（默认值） | 说明 |
|---|---|---|
| `tableOpen` | `cls="data-table data-table-wide"`, `wrapCls="table-wrap table-scroll"`, `selectable=false`, `key=""`, `ariaLabel=""`, `pinCheck=true`, `pinActions=true` | 输出滚动容器、`<table ...>`、`<thead><tr>`；`selectable=true` 时自动加上 `data-selectable` 与首列全选框 `<th class="col-check"><input type="checkbox" data-check-all></th>`；`pinCheck`/`pinActions` 控制左右固定列默认开关（用户可在「字段显示」面板勾选覆盖） |
| `tableHeadClose` | — | 闭合 `</tr></thead>` 并进入 `<tbody>` |
| `tableRowCheck` | `value`, `selectable=false` | `selectable=true` 时输出 `<td class="col-check"><input type="checkbox" name="ids" value="{{value}}" data-check-item></td>` |
| `tableRowCheckFor` | `value`, `form`, `selectable=true` | 勾选框位于表单外部时，显式绑定 `form="<form-id>"` |
| `tableEmptyOpen` / `tableEmptyClose` | `cols`, `selectable=false` | 自定义空态单元格外壳，`cols` 只传**业务列数**，开启 `selectable` 时自动 `colspan+1` |
| `tableEmptyRow` | `cols`, `title`, `selectable=false` | 单行标准空态快捷块（内置 `empty_state.html`，`cols` 只传业务列数） |
| `tableClose` | — | 闭合 `</tbody></table></div>` |
| `tableThumb` | `src`, `alt=""`, `size="md"` | 列表通用缩略图 + 悬浮四向自适应大图预览（`size="sm"` 为 28px、`size="md"` 为 36px，卡片态自动放大为 44px；无图时输出等宽占位图标）；配合 `.list-row-media` 与标题左对齐混排 |

```jet
{{import "../partials/table_shell.html"}}
{{yield tableOpen(cls="data-table", selectable=canDelete, ariaLabel=t("mailSegHead", "联系人分群"))}}
    <th>{{ t("mailSegName", "名称") }}</th>
    <th>{{ t("mailSegCount", "人数") }}</th>
    <th class="col-actions">{{ t("mlCampsColActs", "操作") }}</th>
{{yield tableHeadClose()}}
{{if len(.Segments) == 0}}
{{yield tableEmptyRow(cols=3, title=t("mailSegEmpty", "还没有分群"), selectable=canSegDelete)}}
{{else}}
{{range _, sg := .Segments}}
<tr>
    {{yield tableRowCheck(value=sg.ID, selectable=canSegDelete)}}
    <td><div class="list-row-media">{{yield tableThumb(src=sg.Thumb, alt=sg.Name)}}<div class="list-row-media-body">{{sg.Name}}</div></div></td>
    <td>{{sg.MemberCount}}</td>
    <td class="col-actions">…</td>
</tr>
{{end}}
{{end}}
{{yield tableClose()}}
```

### 1.4 空态 / 分页（全局短标签）

| 标签 | 参数 | 说明 |
|---|---|---|
| `emptyState(title)` | 已取词标题 | 空态容器（`role=status`），不写说明文案 |
| `emptyState(title, actionHref, actionLabel)` | 已取词 | 带一个自解释动作 |
| `pagerBar(page, reqPath)` | 已计算的分页事实、请求路径 | 使用 `page` / `limit`，保留其它筛选条件，职责见 [AGENTS.md](../AGENTS.md)「分层判据」 |

```jet
{{emptyState(t("invWhyEmptyHead", "还没有变动原因"), emptyHref, emptyLabel)}}
{{pagerBar(.Pagination, .["req_path"])}}
```

自定义参数名时直接传给同一片段。下例分别使用商品目录的 `size` 和独立页码键 `setPage`，后者不附带页大小。

```jet
{{include "../partials/pagination.html" paginationProps(.Result.Pagination, .["req_path"], "page", "size")}}
{{include "../partials/pagination.html" paginationProps(.SetsPagination.Paging(), .["req_path"], "setPage", "")}}
```

### 1.5 内联提示 / 指标卡 / 详情键值（`alert_shell` / `stat_shell` / `data_list_shell`）

| 部件 | 块与参数（默认值） | 说明 |
|---|---|---|
| `alert_shell.html` | `alertOpen(tone="info", title="", live="")` / `alertClose()` | 常驻语义提示条（`info/success/warning/danger`）；`live` 可选 `""`/`"polite"`（`role="status"`）/`"assertive"`（`role="alert"`）；支持 `actions` 插槽（写在 `alertClose()` 之前） |
| `stat_shell.html` | `statGridOpen(cols="")` / `statGridClose()`、`statCard(label, value, note="", delta="", deltaTone="flat", href="")` | 指标网格（`cols` 可选 `""`/`"three"`/`"six"`）与 KPI 卡；`deltaTone` 支持 `up/down/flat`；`href` 走 `safeURL`；支持 `header`/`footer` 插槽（写在 `statCard(...)` 之前） |
| `data_list_shell.html` | `dataListOpen(density="", bordered=false)` / `dataListClose()`、`dataListItem(label, value="", wide=false)`、`dataListItemOpen(label, wide=false)` / `dataListItemClose()` | 语义 `<dl>` 键值网格；`density="compact"`、`bordered=true`、`wide=true` 占整行；`dataListItemOpen` 内可嵌套 `{{badge(...)}}` 或链接 |

```jet
{{import "../partials/alert_shell.html"}}
{{import "../partials/stat_shell.html"}}
{{import "../partials/data_list_shell.html"}}

{{yield alertOpen(tone="warning", title=t("uiKitAlert", "语义提示"), live="polite")}}
    <p>{{t("uiKitHint", "开发环境专用：部件骨架与微控件的真实渲染示例。")}}</p>
    {{slotRaw("actions", sprintf(`<a class="btn btn-sm" href="%s">%s</a>`, "/admin/dev/ui-kit", html(t("uiKitTitle", "组件陈列"))))}}
{{yield alertClose()}}

{{yield statGridOpen(cols="three")}}
    {{yield statCard(label=t("uiKitStat", "指标概览"), value="1,284", delta="+12.4%", deltaTone="up")}}
{{yield statGridClose()}}

{{yield dataListOpen(density="compact", bordered=true)}}
    {{yield dataListItem(label="ID", value="ORD-1001")}}
    {{yield dataListItemOpen(label=t("uiKitStat", "指标概览"), wide=true)}}{{badge("success", "OK")}}{{yield dataListItemClose()}}
{{yield dataListClose()}}
```

### 1.6 操作菜单 / 轻浮层 / 骨架屏（`dropdown_menu_shell` / `popover_shell` / `skeleton`）

| 部件 | 块与参数（默认值） | 说明 |
|---|---|---|
| `dropdown_menu_shell.html` | `dropdownOpen(id, label, triggerCls="btn btn-sm", align="end")`、`dropdownItem(label, href="", danger=false)`、`dropdownSep()`、`dropdownClose()` | 声明式操作下拉菜单（`role="menu"`/`menuitem`）；底层走 `WBUI.popover` 原生 Top-Layer，不会被表格或卡片裁切，支持方向键/Esc 键盘导航 |
| `popover_shell.html` | `popoverOpen(id, label, triggerCls="btn btn-sm btn-ghost", title="", align="start")`、`popoverClose()` | 轻浮层（口径说明、行内预览）；走原生 Top-Layer，支持 `data-popover-close` |
| `skeleton.html` | `skeletonLine(width="full")`、`skeletonBlock(height="md")`、`skeletonCard(lines=3)` | HTMX 局部加载占位（统一 `aria-hidden="true"` 与 `data-slot="skeleton"`） |

```jet
{{import "../partials/dropdown_menu_shell.html"}}
{{import "../partials/popover_shell.html"}}
{{import "../partials/skeleton.html"}}

{{yield dropdownOpen(id="row-act", label=t("uiKitDropdown", "操作菜单"))}}
    {{yield dropdownItem(label=t("uiKitParts", "插槽部件"), href="/admin/dev/ui-kit")}}
    {{yield dropdownSep()}}
    {{yield dropdownItem(label=t("uiKitTitle", "组件陈列"), danger=true)}}
{{yield dropdownClose()}}

{{yield popoverOpen(id="kpi-help", label="?", title=t("uiKitPopover", "轻量浮层"))}}
    <p>{{t("uiKitHint", "开发环境专用：部件骨架与微控件的真实渲染示例。")}}</p>
{{yield popoverClose()}}

{{yield skeletonCard(lines=3)}}
```

---

## 二、表单与字段

### 2.1 表单壳 `form_shell.html`

| 块 | 参数（默认值） | 职责 |
|---|---|---|
| `formOpen(id, action, next="", reload=false, close="", target="find [data-write-result]", swap="innerHTML")` | `id` 表单 DOM id；`action` 本站端点；`next` 成功后导航；`reload` 成功后刷新；`close` 成功后关闭的抽屉选择器 | 卡片 + 标准 HTMX 写表单头 + CSRF + 顶部错误槽 |
| `formClose(cancelHref="", cancelLabel="", saveLabel="", allowed=true)` | 标签均已取词；`allowed` 为权限事实 | 底部 `form_actions` + 关闭表单与卡片 |

标准声明（写属性门禁的判据）：`data-write`、唯一 `hx-post`、`hx-target`、`hx-swap`、
`hx-sync="this:drop"`、`hx-disable="findAll button:not(:disabled)"`。
失败片段只进入 `[data-write-status]`（保留输入与焦点）；成功去向由 `next` / `reload` / `close` 声明。

```jet
{{import "../partials/form_shell.html"}}
{{import "../partials/form_field.html"}}
{{yield formOpen(id="reason-new-form", action=sprintf("/admin/inventory/reason/create?%s", .ListQuery), next=cancelHref)}}
    <input type="hidden" name="projectId" value="{{selectedProject}}">
    <div class="form-grid">
        {{yield fieldOpen(id="rs-new-code", label=t("admin.inventory.reasons.labelCode", "原因 code"), required=true)}}
        <input class="form-input" id="rs-new-code" type="text" name="code" required>
        {{yield fieldClose()}}
    </div>
{{yield formClose(cancelHref=cancelHref, cancelLabel=t("admin.common.action.cancel", "取消"), saveLabel=t("admin.inventory.reasons.create", "新建自定义原因"), allowed=isset(.Buttons["inventory.reason_create"]))}}
```

### 2.2 字段 `form_field.html`

| 块 | 参数（默认值） | 职责 |
|---|---|---|
| `fieldOpen(id, label, required=false, wide=false)` | `label` 已取词；`wide` 在 form-grid 里占满一行 | 字段容器 + label + 必填号 `*` |
| `fieldClose(help="")` | `help` 已取词、可空 | 控件下方 help 提示 + 关闭容器 |

控件仍用原生元素 + 基座类（`form-input` / `form-select` / `form-textarea`），`required` 属性由调用点写在控件上。
`pkg/view/ui/templates/ui/*.jet` 是**组件模板集**的控件（builder 组件引用），不带 label/必填/提示，后台表单不复用它们。

```jet
{{import "../partials/form_field.html"}}
{{yield fieldOpen(id="wh-edit-name", label=t("admin.inventory.label.name", "仓库名称"), required=true)}}
<input class="form-input" id="wh-edit-name" type="text" name="name" value="{{w.Name}}" required>
{{yield fieldClose(help=t("whNameHint", "允许任意语言；短码另填。"))}}
```

### 2.3 底栏 `form_actions.html`

`include` 参数：`form`（按钮关联的表单 id，可空）、`cancelHref`、`cancelLabel`、`saveLabel`、`allowed`。
`form_shell.formClose` 已内联这一份；只有自定义底栏时才单独 include。

### 2.4 CSRF

- `form_shell` / `drawer_shell` 已统一渲染 `<input type="hidden" name="csrf_token">`，页面不再手写、也不重复 `import csrf_field.html`。
- 非表单壳的零散写请求用全局短标签 `{{csrfField()}}`（从执行期页面上下文取 token，转义仍由 Jet 完成）。

---

## 三、抽屉与局部反馈

### 3.1 全局抽屉壳（`admin/layout.html`，唯一一份）

标题栏、关闭按钮、宿主级错误区都在全局 `<aside data-drawer data-write-host>` 里。
发起按钮声明标题/宽度，片段不重复渲染：

```html
<button type="button" class="btn" data-drawer-open data-drawer-size="wide"
        hx-get="/admin/inventory/warehouses/edit?project={{selectedProject}}&amp;id={{w.ID}}"
        hx-target="#admin-drawer-body" hx-swap="innerHTML"
        data-drawer-title="{{ t("admin.common.action.edit", "编辑") }}">{{ t("admin.common.action.edit", "编辑") }}</button>
```

本地模板抽屉同理：`<template id="tpl-x">` 里放片段内容，按钮 `data-drawer-open="#tpl-x"`。

### 3.2 抽屉片段 `drawer_shell.html`

| 块 | 参数（默认值） | 职责 |
|---|---|---|
| `drawerOpen(id, action, next="", reload=true, close="[data-drawer]", target=…, swap="innerHTML")` | 同 formOpen | `data-drawer-fragment` 根表单 + CSRF + 独立错误槽 |
| `drawerClose(saveLabel="", cancelLabel="", allowed=true)` | 已取词 | 底栏：取消（`data-drawer-close`）+ 保存 |

```jet
{{import "../partials/drawer_shell.html"}}
{{import "../partials/form_field.html"}}
{{yield drawerOpen(id="warehouse-edit-form", action=sprintf("/admin/inventory/warehouse/update?%s", .ListQuery))}}
    <input type="hidden" name="projectId" value="{{ .SelectedProject }}">
    <div class="form-grid">
        {{yield fieldOpen(id="wh-edit-code", label=t("admin.inventory.label.code", "仓库短码"), required=true)}}
        <input class="form-input" id="wh-edit-code" type="text" name="code" value="{{w.Code}}" required>
        {{yield fieldClose()}}
    </div>
{{yield drawerClose(saveLabel=t("admin.inventory.list.save", "保存仓库"), cancelLabel=t("admin.common.action.cancel", "取消"), allowed=isset(.Buttons["inventory.warehouse_update"]))}}
```

### 3.3 写成功 / 写失败反馈

- 成功：`pageview.Success(c)` / `pageview.SuccessMessage(c, key, fallback)`，响应体是 `write_success.html` 片段，交换目标由表单声明。
- 失败：`pageview.FailParam(c, scene)` / `pageview.FailStatus(c, status, scene, err)` / `pageview.FailScene(c, scene, err)`；HTML 失败只进入声明的错误区，不替换已编辑表单。

---

## 四、徽标与短标签

| 标签 | 参数 | 说明 |
|---|---|---|
| `badge(tone, label)` | `success/warning/danger/mute/info` + 已取词文案 | 通用状态徽标 |
| `taskBadge(status)` | 抓取任务状态枚举 | 状态 → 配色固定映射 |
| `aiJobBadge(state)` | AI 任务状态枚举 | 同上 |
| `severityBadge(severity)` | 严重度枚举 | 同上 |
| `createdLink(message, href, label, link="data-created-link")` | 状态句 / 链接地址 / 文案均已就绪；`link` 是 `a` 上的 data 钩子 | 新建成功的「状态句 + 下一步链接」结论片段 |
| `csrfField()` | — | 原生表单 CSRF 隐藏域 |
| `emptyState(...)` | 见 1.4 | 空态 |
| `pagerBar(...)` | 见 1.4 | 分页条 |

```jet
{{badge("success", t("admin.menus.status.enabled", "启用"))}}
{{taskBadge(.Status)}}
{{csrfField()}}
{{createdLink(t("pCreated", "商品 {name} 已创建", map("name", .Name)),
    route("admin.product.edit", "project", .ProjectID, "product", .ID),
    t("pRowEdit", "编辑"), "data-product-created-link")}}
```

### 4.1 新建成功结论片段 `created_link.html`

新建成功不能发 302 / `HX-Redirect`，也不能在 Go 里拼界面 URL；发起表单用
`data-write-nav="[data-<x>-created-link]"` 声明「从响应里找 `a[href]` 导航」。
结论片段统一走 `created_link.html`（短标签 `createdLink`）：状态句、链接地址与文案都由
调用点 Jet 生成，模块模板只剩一行，不再各写一份裸 HTML。
迁移存量页面时第四个参数传原钩子（如 `data-product-created-link`），发起表单的选择器不必改。

```jet
{{createdLink(t("admin.article.ok.created", "文章已创建。写完正文后记得保存。"),
    route("admin.content.edit", "id", .ID),
    t("admin.article.list.edit", "编辑"), "data-article-created-link")}}
```

短标签的实现是「Go 只委托固定 Jet 片段并透传请求级 `t`/`lang`」——新增短标签照
`pkg/view/jet/partial_funcs.go` 的 `badgeGlobal` 模式写，**不得在 Go 里拼 HTML 或属性串**。

---

## 五、HTMX 写操作标准配对

| 项 | 标准写法 |
|---|---|
| 写方法 | 后台表单只用 `hx-post`（PUT/PATCH/DELETE 页面自己写 form 标签，不复用 form_shell） |
| 成功目标 | `hx-target="find [data-write-result]" hx-swap="innerHTML"` |
| 防重复 | `hx-sync="this:drop"` |
| 提交期禁用 | `hx-disable="findAll button:not(:disabled)"` |
| 确认 | `hx-confirm="…"` |
| 独立端点按钮 | `type="button"` + `hx-sync="closest form:drop"` |
| 文件上传 | `hx-encoding="multipart/form-data"` + `ginbinding.FormMultipart` |
| 成功导航/刷新/关闭 | 只由发起模板声明：`data-write-next` / `data-write-reload` / `data-write-close` |
| 读请求 | 不写 `data-write`；GET 表单用原生 `method="get" action="…"` |

禁写：v2 已删属性（`hx-disabled-elt` 等）、驼峰事件名（`htmx:afterSwap`）、旧 `data-write-*` 执行器属性。
门禁：`scripts/check-write-attributes.sh`、`scripts/check-htmx-api.sh`。

---

## 六、Controller 侧配套（`pkg/view`）

```go
// 整页：控制器选真实模板 + 交业务事实；CSRF/权限/菜单由 prepareView 注入。
pageview.RenderPage(c, InventoryReasonNewPageTemplate, &inventorydto.ReasonFormPageResp{ /* 业务事实 */ })

// 局部片段（抽屉 / 行结果）：与整页共用同一份请求事实注入。
pageview.RenderFragment(c, InventoryWarehouseEditTemplate, view)

// 失败：HTML 出口给真实状态码 + Jet 错误模板；错误事实由模板取词。
pageview.FailParam(c, "inventory")
pageview.FailStatus(c, http.StatusConflict, "inventory", err)
pageview.FailScene(c, "inventory", err)
```

- 不把已取词句子、`gin.H`、DOM 选择器塞进业务 data；模板只拿业务事实。
- 页面标题与文案在 Jet 里 `t(key, 兜底)`；Controller 不传翻译函数。
- 业务错误在模块 `enums` 声明 key + 状态码，HTML 出口传错误事实。

---

## 七、模板引擎能力速查（T61）

`pkg/view/engine` 的四组纯展示能力已是全局模板函数（`cmd/jetcheck` 已登记 7 个，静态扫描不再报未注册）。下面是可复制的最小用法与**实测边界**。

### 7.1 多具名插槽 `slot` / `slotRaw` / `yieldSlot` / `hasSlot`

```html
{{* 部件侧（消费口）：pkg/view/ui/templates/admin/partials/card_shell.html *}}
{{block cardOpen(title="", hint="")}}<section class="card">{{if title != "" || hasSlot("header")}}
        <div class="action-row">{{if hasSlot("header")}}{{yieldSlot("header")}}{{end}}</div>{{end}}
```

```html
{{* 调用侧（生产口）：插槽紧贴 yield 之前 *}}
{{slot("header", t("uiKitHint", "开发环境专用示例"))}}
{{yield cardOpen(title="部件演示")}}
```

- `slot(name, text)` 按字符串写入并做 HTML 转义；**只有受信任的本站 HTML 才用 `slotRaw(name, html)`**。`yieldSlot(name, fallback?)` 的第二个参数是缺失时的兜底文本（同样转义）。`hasSlot(name)` 决定整块区块是否输出。
- **硬边界：插槽必须写在消费它的 `yield` 紧邻之前。** 引擎在「进入 block」这一帧原子地把待认领表认领为当前帧并清空（`pkg/view/engine/eval.go:456-465`），中间夹任何别的 block（哪怕只是个空壳）都会把插槽认领走，消费方拿到空串。嵌套与递归（如 `nav-nodes`）靠退出 block 时恢复父级快照隔离，不会串槽。

### 7.2 `classList`：条件 class 拼接

```html
<a class="{{ classList("badge badge-mute", "is-active", .FilterFulfillment == "") }}" href="…">
```

- 三种参数形态可混用：无条件类名 `classList("btn btn-sm")`、条件对 `classList("btn btn-sm", "btn-primary", q.Status == "active")`、映射 `classList(map("is-active", .Active, "is-zero", false))`（`map` 形态的键顺序不保证，其余保序去重）。
- **条件对只认 bool**：`("cls", <bool>)` 的第二个参数必须是 bool——比较结果、`not X`、bool 字段都行。传字符串真值时引擎会把它当**类名**拼进输出：实测 `classList("bt-icon", "bt-icon-shift", .Props.Icon.HoverShift)`（值是 `"4px"`）渲染成 `class="bt-icon bt-icon-shift 4px"`。这类一律保留 `{{ if }}`。
- 二选一（`{{if X}}A{{else}}B{{end}}`）不转：要写成两个互补条件对，可读性反而更差。
- 已落地：`fragments/settings_panel.html` 的 36 处 seg-btn，`admin/order/aftersales.html`(6)、`admin/order/order_pending.html`(5)、`admin/dashboard.html`(3)、`admin/order/orders.html`(2)，以及组件侧 `timeline` / `gallery` / `stepper` / `tabs` / `treemenu` / `pricingtoggle` / `breadcrumb` / `hamburger` / `sidebarcollapse` / `infoboxcarousel` / `button`（部分）。
- Skip 与原因：`admin/contenttemplate/content_templates.html` 5 处是 `{{if cond}}btn-primary{{else}}btn-ghost{{end}}` 二选一（且 class 尾带空格），`admin/knowledge/components/nav.html` 3 处同为二选一；`bt-icon-shift` / `has-icon` 的条件是字符串真值。判据是**改完更难读或不等价就不改**。

### 7.3 `includeFirst`：候选链兜底

```html
{{includeFirst("themes/" + .Theme + "/header", "themes/default/header", "components/header")}}
```

- 候选按顺序试，**缺失静默回退**到下一个；命中的模板若有语法错**立即 panic**（语法错是真 bug，不静默跳过）。全都没命中时不输出。
- 也接受「候选切片 + 点上下文」两参形态：`{{includeFirst(.Candidates, .Ctx)}}`。

### 7.4 `isLast`：迭代尾项

```html
{{range i, it := .Items}}<a href="…">{{it.Label}}</a>{{if not isLast(i, .Items)}}<span class="sep">/</span>{{end}}{{end}}
```

- 参数是（下标, 集合），集合可为 slice / array / string。判尾项用 `isLast`，不要在模板里写 `len(x)-1`。组件侧 `stepper` 的 Go 侧 `StepView.IsLast` 纯展示派生字段已随之删除。

### 7.5 渲染生命周期 `RenderHooks` + `RenderContext`

```go
set := jet.NewSet(loader, jet.WithRenderHooks(jet.RenderHooks{
	// Resolve：加载模板前，可按请求上下文动态切模板或指定直出某个具名 block
	Resolve: func(ctx context.Context, name string) (jet.RenderTarget, error) { return jet.RenderTarget{TemplateName: name}, nil },
	// BeforeRender：执行前注入公共视图事实（vars 与调用方传入的 map 隔离，不污染原 map）
	BeforeRender: func(ctx context.Context, name string, vars jet.VarMap, data any) error { return nil },
	// AfterRender：执行结束后（无论成败）记耗时与错误
	AfterRender: func(ctx context.Context, name string, d time.Duration, err error) {},
}))
err := set.RenderContext(ctx, w, "admin/dashboard.html", vars, data)
```

- 顺序固定：Resolve → 加载模板 → BeforeRender → 执行 → AfterRender；未注册钩子时零开销。
- `set.ThemeFallbackResolver("themes", func(ctx) string { … })` 产出「主题覆盖优先、缺失回退默认」的 Resolve 钩子（`themes/<theme>/<name>` 命中即切）；`jet.ChainResolvers(a, b, …)` 串联多个钩子，后一个接收前一个产出的模板名。
- **边界**：主题覆盖只在**构建期（Publish Compiler）与预览期**生效。访客完整静态页仍走已发布的静态产物，不查控制面数据库、不执行 Jet（AGENTS.md 不变量 1）。

### 7.6 一句话现状

后台模板与 D 阶段组件已用 `classList`（上面清单），四个公共壳（`card_shell` / `modal_shell` / `drawer_shell` / `list_shell`）已用多具名插槽；二选一、字符串真值条件与「改了更难读」的 19 个单处文件一律 Skip，`isLast` 目前只用在该用它的尾项判断处。

---

## 八、判据速查

| 判据 | 位置 |
|---|---|
| 空态必须落在 tbody 整行（表头常驻） | `scripts/check-empty-state-table-head.sh` |
| 空态/徽标手写处只减不增 | `public/test/architecture/template_partial_test.go` |
| 写表单唯一方法 + 目标/交换 + 属性登记 | `scripts/check-write-attributes.sh` |
| HTMX 4 属性与事件名 | `scripts/check-htmx-api.sh` |
| 控件必须有基座类 | `internal/templates/admin_form_base_test.go` |
| 模板结构配平 | `internal/templates/admin_template_integrity_test.go` |
| 片段唯一属主 | `internal/templates/props_contract_test.go` / `ui_mount_test.go` |

**待实施**：存量 200+ 页面尚未一次性迁移；`date_filter.html` 仍是 include 形态（参数多，未做短标签）。
新页面按本手册写，存量页面在业务迭代时按批次迁移，不为此保留旧写法或兼容层。

## 九、云模板与前端模板绑定（T63）

### 9.1 公共部件 `admin/partials/template_binding.html`

商品设置页、文章设置页共用同一个「前端模板绑定」卡片：两个 slot（详情 / 列表）+「设为默认」+「编辑该模板」+「条件分发与全部模板」。
文案里的业务名词（商品详情 / 文章详情）由调用方传，通用文案（标题 / 当前 / 暂无模板 / 设为默认）由部件自己取词。

```jet
{{extends "../layout.html"}}
{{import "../partials/template_binding.html"}}
{{block body()}}
    {{yield templateBinding(detailLabel=t("pSetTplDetail", "默认商品详情模板"),
        archiveLabel=t("pSetTplArchive", "默认商品列表模板"),
        detailOptions=b.DetailOptions, detailDefault=b.DetailDefault,
        archiveOptions=b.ArchiveOptions, archiveDefault=b.ArchiveDefault,
        bindURL=route("admin.product.settingsTemplateBind"),
        dispatchURL=route("admin.contenttemplate.contentTemplates", "project", selectedProject, "entityType", "product"),
        projectID=selectedProject)}}
{{end}}
```

- 参数是**具名参数**，不是 map：Jet 对 map 字面量参数的索引取值会把值判成 bool，具名参数没有这个问题。
- 部件内部两个表单都走标准 HTMX 写配对（`data-write` + `hx-post` + `hx-target="find [data-write-result]"` + `hx-sync="this:drop"`），
  不写 `hx-disable="findAll button:not(:disabled)"`（HTMX 4 收尾会把 disabled 直接置 false）。
- 新增业务接入：在自己的设置页 `import` 本部件、传 `entityType` 与写端点即可，不改部件。

### 9.2 写端点约定

| 动作 | 端点 | 说明 |
|---|---|---|
| 设默认详情/列表模板 | `POST /admin/products/settings/template-bind`、`POST /admin/articles/settings/bind` | 表单 `projectId` / `role` / `templateId`；服务端调 `Activate` |
| 单条切换模板 | `POST /api/product/detail-template/apply`、`POST /admin/articles/switch-template` | `templateId` 空 = 跟随默认（`ReapplyPreset` 按绑定默认重发） |
| 转独立文档 | 编辑器保存 + `confirmDetach` + `freezeBindings` | 后端 `FreezeNodeBindings` 固化绑定值 |
| 独立文档回切跟随模板 | 同上，保存时清 `override`（`ClearOverride`） | 内部就是 `ReapplyPreset`，模板 ID 空则按绑定默认 |
| 另存为云模板 | 工作台顶栏「另存为云模板」→ `POST /api/contenttemplate/create` | 提交画布文档本体：`entityType` / `templateRole` / `name` / `projectId` / `draftDocument`（节点绑定与集合循环原样保留） |

#### 另存为云模板（Promote to Template）

工作台顶栏按钮 `#wb-promote-template` 打开 `#wb-promote-panel`：名称、内容类型（product / article，默认取画布元数据 `meta.entityType`）、模板角色（detail / archive）。
结构、文案与端点都由 `workbench/layout.html` 的 `data-promote-*` 下发，交互在 `internal/templates/src/js/editor-app/promote-template.ts`，文档取 `window.__wb.doc`（与「存草稿」同一份事实）。

- 提交走编辑器已有的 JSON 请求通道（与 `/api/page/build` 同一条），不是 HTMX 写表单，因此面板里没有 `hx-post`。
- 后端 `ContentTemplateService.Create` 只存不解释：绑定、集合循环与节点 id 全部原样落库，新建后可在内容模板页继续编辑。
- 未绑定字段的「一键勾选映射到实体字段」尚未做（当前只保留画布现值），需要时在面板里补一步字段映射预览。

### 9.3 组件分层

- **通用基础组件**：`core.heading` / `core.text` / `core.image` / `core.container` / `core.button` / `core.divider` / `core.collectionLoop` / `core.statcard` / `core.datalist` / `core.barlist` 等，默认模板只用这一层拼结构。
- **原子交互件**（不做字段碎片化拆解）：`core.productSelector` / `core.addToCart` / `core.productSpecs` / `core.cartIcon` / `core.cartSection` / `core.checkoutForm` / `core.orderList` / `core.userForms` / `core.searchResults` / `core.entityComments` / `core.articleToc` / `core.nav` / `core.entityExtraSlot`。
- 已下线：`core.product`、`core.productSummary`、`core.productTabsSection`、`core.articleHeader`、`core.authorBox`、`core.productCard`（复用函数留在 `internal/builder/productkit`）。

## 10. 基础选择与自动筛选组件（`select_field.html` / `filter_controls.html`）

统一封装单选下拉、多选下拉、独立搜索框、行内分段与筛选重置：

- **基础选择部件**：[select_field.html](pkg/view/ui/templates/admin/partials/select_field.html) 提供通用的 `selectOpen / selectOpt / selectClose`（单选 `.wbs`）与 `multiSelectOpen / multiSelectOpt / multiSelectClose`（多选 `.wbms`），支持通过参数控制是否显示选项搜索框：
  - `searchable="auto" | "always" | "none"`（对应 `data-wb-search`），默认 `"auto"`；
  - `threshold="4"`（对应 `data-wb-search-threshold`），选项数量达到阈值时自动显示搜索框（默认 4 项即出搜索，少于 4 项保持简洁）。
- **筛选栏专用部件与 800ms 防抖**：[filter_controls.html](pkg/view/ui/templates/admin/partials/filter_controls.html) 提供 `searchField`、`segmentedOpen/Opt/Close`、`selectFilterOpen/Opt/Close`、`multiFilterOpen/Opt/Close`、`filterReset`：
  - 配合 `<form data-auto-filter>` 使用时，行内分段与单选点击即刷新；
  - 多选下拉支持「**停顿 800ms 局部刷新 + 点空白关闭立即合并提交**」（`debounce="800"`）：勾选期间弹层不闪关、多次勾选/连续点 `×` 合并为 1 次局部刷新并用 `AbortController` 中止在途旧请求，关闭弹层时若已通过局部防抖同步则不重复发请求。

