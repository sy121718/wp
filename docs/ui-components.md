# 后台 UI 部件手册

[现行 38 个指令的职责与原生写法](jet-directives.md)覆盖模板语法、公共结构、权限和交互。颜色与布局优先使用现有 CSS 类。

本手册提供后台页面（`internal/templates/admin/**`）的最小用法。开发步骤见[后台 Jet 技能](../.agents/skills/admin-ui-jet-native/SKILL.md)。

黄金样板：`internal/templates/admin/ai/sessions.html`（原生控件、筛选栏与列表卡插槽）、`internal/templates/admin/inventory/drawers/inventory_reason_{new,edit}.html`（抽屉表单）。

> 所有片段实体属主在 `pkg/view/ui/templates/admin/partials/`，业务目录不保留副本。
> 取词只有两个出口：模板里的请求级 `t(key, 兜底)`（或编译期语法糖 `t="key"` / `t:attr="key|兜底"`），与 JSON 出口的 `pkg/response`。
> **Go 不写界面**：标签、属性、URL 和局部更新区域归 Jet；Controller 交业务事实，视图绑定可交给路由和模板。

---

## 视图绑定与交互排查

[机器人管理路由](../internal/module/imbot/http/imbot_router.go) 展示了三种写法。以下示例的组前缀是 `/admin`，鉴权中间件仍按实际路由挂载。

```go
p.GET("/imbot/bots", h.BotsPage).Page()
p.GET("/imbot/bots/new", h.BotNewDrawer).Fragment()
p.GET("/imbot/bots/test", h.BotTestDrawer).Fragment("admin/imbot/drawers/bot_test.html")
```

第一行按完整路径找到 `admin/imbot/bots.html`。第二行由 [共享抽屉模板](../internal/templates/admin/imbot/drawers/bot_form.html) 开头的 Jet 注释指定，允许多个路由共用模板。第三行直接指定文件。

```html
{* @route GET /admin/imbot/bots/new *}
{* @route GET /admin/imbot/bots/edit *}
```

只渲染具名块时，在模板头写 `{* @route GET /admin/example/rows block=rows *}`，注册 `p.GET("/example/rows", guard, h.List)`。绑定会把该入口识别为片段。模板头声明每行一条，所有模块挂载后由 `router.BindViews()` 核验。修改绑定后重启。

固定视图的控制器可以用 `func(c *web.Ctx) (any, error)`，完成绑定后直接 `return h.svc.List(ctx, req)`。HTML 视图数据使用结构体、结构体指针或字符串键的 map。显式 JSON 组可以复用同一控制器，详见[请求指南](guide/http-and-writes.md)。

后台调试模式可在浏览器控制台执行 `console.table(window.interactionDebug.records())`，按 id 关联单次交互，按 requestID 对照服务端日志。最近 200 条记录只保存在当前页面内存中，调用 `window.interactionDebug.clear()` 清空。生产页面不引入调试脚本。

构建器集合分页始终保留静态页和原生锚点。可选的 `filterEndpoint` 使用站内路径，收到 `page` 查询参数后返回单个 `.sky-loop-page` HTML 元素，id 与目标锚点一致，内部是纯展示内容。不会在只读预览里请求端点。返回整页、非 HTML、目标不匹配或超时时保留原内容。该能力不会自动注册业务端点。

## 零、原生控件和 Jet 编译期增强

页面用原生 HTML 元素承载 `x-` 属性。Jet 在编译时展开公共部件，浏览器收到普通 HTML。除 `input` 等空元素外，调用方都应写完整的结束标签。具名插槽放在宿主内部。可参考[组件陈列页](../internal/templates/admin/system/ui_kit.html)。

| 语法 | 编译期行为与示例 |
|---|---|
| `<section x-list-filter>` / `<section x-list-card>` | 筛选卡和列表卡复用 `list_shell.html`，列表卡自带视图切换、列设置和刷新 |
| `<template x-slot="actions">…</template>` | 将内容放进宿主的具名位置，见 [插槽](#71-具名插槽) |
| `<div x-date-range>` | 增强两个原生日期输入，保留各自的字段名、值和标签 |
| `<div x-form-actions>` | 在独立操作条中渲染取消链接和获准的提交按钮 |
| `<template x-switch>` | 同一字符串表达式按 `x-case` 选取分支，可在末尾提供 `x-default` |
| `<nav x-pagination>` / `<div class="empty-state" role="status">` | 渲染分页导航和自定义空态区域 |
| `<tr x-empty-row>` / `<td x-empty-cell>` | 标准空态行和自定义空态单元格，自动跨越公共表格实际输出的列 |
| `<input x-field>` / `<select x-field>` / `<textarea x-field>` | 在原生控件外生成标签、必填标记、提示和错误区，见 [字段](#22-字段-form_fieldhtml) |
| `<span class="badge badge-info">` | 徽标 |
| `<div x-alert>` / `<div x-stat>` | 语义提示和指标卡 |
| `<dl class="kv">` / `<div x-data-item>` | 键值列表与详情项。纯文本用 `value`，富内容写在正文中 |
| `<input x-field filter>` / `<select x-field filter>` / `<textarea x-field filter>` | 紧凑筛选字段，已有布局内用 `sr-only` 只加读屏标签 |
| `<td x-row-check>` | 行勾选框，可用 `form` 显式关联表格外的表单 |
| `<div x-tabs>` / `<div x-tab-list>` / `<button x-tab type="button">` / `<div x-tab-panel>` | 标签页容器、标签栏、切换按钮与内容面板 |
| `<div x-bulk-bar>` / `<button type="submit" class="btn btn-sm btn-danger">` | 批量操作栏、选中计数和确认按钮 |
| `<form x-write>` / `<form x-drawer>` | 提供 `id` 和 `action`，Jet 输出 POST 表单、CSRF、局部反馈和带权限判断的保存按钮 |
| `<table x-table>` | 统一列表表头、可选勾选列和操作列、滚动容器 |
| `<td x-row-actions>` | 行末操作格，由公共表格的 `:actions` 开关控制 |
| `<div x-widget>` | 独立区域按需加载。示例为 `<div x-widget :src=".WidgetURL" trigger="intersect" lines="4" include="#filter"></div>`。默认按 `src` 检查路由权限，也可指定 `authz`，无权限时不输出占位。自带骨架、错误区和重试按钮 |
| `<input x-field type="checkbox">` | 单个复选字段的标签、提示与条件显示，保留原生勾选和提交行为 |
| `<div x-filter-links>` | 同一路径按一个查询参数切换的原生链接组，示例见第 10 节 |
| `<input x-search type="search">` / `<select x-segmented>` / `<select x-multiselect multiple>` / `<a x-filter-reset>` | 搜索、分段单选、多选和筛选重置，示例见第 10 节 |
| `:attr="expr"` | 动态属性绑定：`:href` / `:src` / `:action` / `:formaction` 自动包裹 `safeURL((expr))`；`:checked` / `:selected` / `:disabled` / `:hidden` / `:required` 按布尔真假输出属性；其余输出 `attr="{{ expr }}"` |
| `t="key"` 与 `t:attr="key\|中文兜底"` | `<th t="aiSessColTitle">标题</th>` → `<th>{{ t("aiSessColTitle", "标题") }}</th>`；`t:placeholder="k\|兜底"` → `placeholder="{{ t("k", "兜底") }}"` |
| `x-if="cond"` 与缺键安全 `??` | `<a x-if="!mineOnly" :href="...">` 自动外包 `{{if (!mineOnly)}}...{{end}}`；`.SessionsAction ?? "/admin/ai/sessions"` 对 `nil` 与 `map` 缺键安全回落 |

---

### 文本缺省、列表和资源地址

按字段的用途选择写法。下面的缺失指 map 缺键、路径中遇到 nil 或值为 nil。

| 用途 | 写法 | 缺失时的行为 |
| --- | --- | --- |
| 条件 | `x-if=".Overview"`、`{{if .Overview}}` | 按假处理。`!`、`&&`、`||` 和三元表达式的条件同样适用，保留短路求值 |
| 遍历 | `<li x-for="row in .Rows">`、`{{range .Rows}}` | 不输出循环体。有 `else` 时渲染空分支 |
| 计数 | `len(.Section.Rows)` | 返回 0。判断是否有行直接写 `len(.Rows) > 0`，因为非 nil 的空切片在条件中仍然为真 |
| 缺省值 | `.Count ?? 10` | 取右值。已有的空字符串、0、false 会原样保留 |
| 文本 | `textOr(.Remark, "—")` | 缺失或空字符串才计算第二个参数，保留空格、0 和 false |
| 迷你趋势图 | `statSpark(.Spark.Orders, "", "c1")` | 缺失或不足两个点时不加载图表片段，不输出内容 |

结构体字段拼写错误、非空切片下标越界和函数调用错误仍会报错。未定义的变量可用 `??` 指定缺省值，直接用在条件和集合操作里会报错。普通输出、比较和函数实参需要按各自的契约显式给出缺省值，例如 `(.Status ?? "") == "paid"`。

需要区分“未传”和“传入了零值”时保留 `isset`。例如 `isset(.MailQueued)` 区分未提供邮件状态与明确的 false，`isset(.Rows) && len(.Rows) == 0` 仅匹配已传入的非 nil 空集合。CSRF 隐藏域优先使用请求令牌，直接执行片段且没有请求变量时需要探测当前上下文是否含有 `csrf_token`，因为嵌套上下文也可能是结构体。

```jet
<input name="name" :value='account.Name ?? ""'>
<td>{{textOr(row.Remark, "—")}}</td>
<td>{{textOr(row.OperatorName, t("auditAnon", "未登录"))}}</td>
<span>{{join(row.TagNames, "、")}}</span>
<link rel="stylesheet" :href='assetURL("/static/css/ui.min.css")'>
<script defer :src='assetURL("/static/js/ui/theme-boot.js")'></script>
```

`join` 按数组或切片的顺序连接文本，保留空项。需要逐项渲染链接、图标或取词时保留循环。动态词条的键可能为空时，`t(key, fallback)` 在无键时直接显示兜底。

`assetURL` 接收站内 `/static/` 路径，不带查询串或片段。版本来自本次请求的 `jsVer`，缺失时使用 `0`。脚本只在开标签绑定 `:src`，脚本正文不按 HTML 指令展开。

### 日期区间与独立空态

日期区间只增强当前容器中的两个原生日期输入。以下示例使用商品概览的查询字段，重置时保留工程。未加载脚本时，标签、日期输入与提交按钮仍可直接使用。

```html
<form method="get" action="/admin/products/overview" data-auto-filter>
    <input type="hidden" name="project" :value=".SelectedProject">
    <div x-date-range>
        <label class="sr-only" for="sales-from" t="uiFilterFrom">开始日期</label>
        <input type="date" id="sales-from" name="from" :value=".From" class="form-input date-filter-date">
        <label class="sr-only" for="sales-to" t="uiFilterTo">结束日期</label>
        <input type="date" id="sales-to" name="to" :value=".To" class="form-input date-filter-date">
        <input type="hidden" name="preset" value="custom" data-wb-preset-value>
        <a class="btn btn-sm btn-ghost" t="uiFilterReset"
           :href='queryURL("/admin/products/overview", "project", .SelectedProject)'>重置</a>
    </div>
    <noscript><button type="submit" class="btn btn-sm" t="uiFilterSubmit">查询</button></noscript>
</form>
```

每组日期使用独立的 `id` 和 `for`。按 DTO 保留 `from/to`、`since/until` 等原有字段名。接口接收预设时，隐藏字段的 `name` 使用该接口的参数名，值为 `custom`。不接收预设时可省去这个隐藏字段。多个日期组可以共用表单的提交和重置操作。局部刷新时由控件统一管理日期触发器和快捷按钮。销毁后重新挂载同一个容器，检查快捷按钮仍可使用、日期值随原生表单重置，且一次操作只触发一次提交事件。

空态中可直接写标题和链接。保留容器上的 `role="status"`。

```html
<div class="empty-state" role="status">
    <p class="empty-title" t="mailSegEmpty">还没有分群</p>
</div>
```

### 同一字段的多分支显示

Jet 对 `x-switch` 的表达式求值一次，按字符串匹配。一个分支只输出一个元素时，把 `x-case` 或 `x-default` 写在元素上。下面是商品列表、详情和编辑页共用的[商品状态](../internal/templates/admin/product/components/product_status.html)。

```html
<template x-switch="status">
    <span x-case="draft" class="badge badge-warning" t="pStatusDraft">草稿</span>
    <span x-case="published" class="badge badge-success" t="pStatusLive">已上架</span>
    <span x-case="archived" class="badge badge-danger" t="pStatusArchived">已下架</span>
    <span x-default class="badge badge-mute">{{status}}</span>
</template>
```

纯文本或多个节点用 `template`。纯文本可直接加 `t`，输出只包含译文。带插值的文案可在分支正文调用 `t(...)`。

```html
<template x-switch="s.Key">
    <template x-case="content" t="wbInsSectionCnt">内容</template>
    <template x-case="style" t="wbSecStyle">基础</template>
    <template x-default>{{s.Key}}</template>
</template>
```

分支必须是 `x-switch` 的直接子元素。每个 `x-case` 填一个不重复的字符串字面量，至少写一个分支。可选的 `x-default` 放在最后。分支之间仅放空白和注释。

### 原生增强与浏览器组件的边界

- 普通输入、选择、提交等使用原生 HTML。页面和片段的条件、权限与翻译由 Jet 处理。原生标签有 IDE 的类型和属性提示，项目扩展属性由 Jet 编译与 `jetcheck` 校验。
- 有独立生命周期的复杂交互可以用 TypeScript 定义自定义元素。需要复用全局主题、表单和事件委托时优先使用普通 DOM。组件移除时释放监听、定时器和观察器，重复插入不能重复绑定。
- 需要样式隔离时才创建 Shadow DOM，并在根内完成初始化和目标定位。画布预览保留 iframe。参见 [自定义元素生命周期](https://developer.mozilla.org/en-US/docs/Web/API/Web_components/Using_custom_elements)。

### 在一行内读懂状态和操作

下例摘取折扣规则的时间和状态两列，保留表头和行操作所需的表格作用域。

```html
{{import "/admin/partials/time_range.html"}}
{{canSave := canAccess("/admin/discounts/save", "POST")}}
{{canDelete := canAccess("/admin/discounts/delete", "POST")}}
<table x-table :actions="canSave || canDelete">
    <template x-slot="head">
        <th t="discWindow">生效时间</th>
        <th t="discStatus">状态</th>
    </template>
    <tr x-for="r in .Rules">
        <td>
            {{yield timeRange(from=r.StartsAt, to=r.EndsAt)}}
        </td>
        <td>
            <span x-if="r.Status == 1" class="badge badge-success" t="discOn">启用</span>
            <span x-if="r.Status != 1" class="badge badge-mute" t="discOff">停用</span>
        </td>
        <td x-row-actions>
            <button x-drawer-trigger size="wide"
                    x-if="canSave"
                    :src='queryURL("/admin/discounts/drawer", "project", .SelectedProject, "id", r.ID)'
                    t:title="discEditTitle|编辑规则" t="discEdit">编辑</button>

            <form x-action method="post" action="/admin/discounts/delete"
                  t:confirm="discDelAsk|确定删除这条折扣规则？删除后立即失效，不影响历史订单。" reload>
                <input type="hidden" name="projectId" :value=".SelectedProject">
                <input type="hidden" name="id" :value="r.ID">
                <button type="submit" class="btn btn-sm btn-danger" t="discDel">删除</button>
            </form>
        </td>
    </tr>
</table>
```

- [只读时间区间块](../pkg/view/ui/templates/admin/partials/time_range.html) `timeRange` 把 `datetime-local` 字符串首个 `T` 换成空格，不转换时区。任一端为空时显示省略号，两端都为空时显示破折号。已有自己的外层样式时用 `timeRangeText`，通过 `missing` 和 `empty` 分别传入单端、两端缺失时的占位文案。时间对象可按所需时区预先选择模板格式函数，日期输入用 `x-date-range`。
- 原生徽标用 `t` 时正文只放兜底文字。要嵌入图标或动态内容，在内部元素上单独取词。若业务条件和动作需要多层分支，分行写出或放在同一文件下方的具名块中。
- 同一作用域内，多个入口检查相同路径和方法时，可用 `{{canEdit := canAccess("/admin/mail/segment/save", "POST")}}` 保存结果，供按钮和表单复用。读取、保存、删除分别核对各自的路由权限，行级动作资格另看服务返回的字段。
- 抽屉按 GET 资源检查，另行判断保存权限。自定义按钮正文时省去 `label` 和 `icon-name`，用 `t:title` 指定与按钮不同的标题。
- 操作表单按 POST 资源检查，拒绝时不执行正文。写入原生字段和按钮时不传 `params`、`class`、`label` 或 `icon-name`，把样式和图标放到按钮上。CSRF 与结果区由组件生成。在已有表单内不要再放 `x-action`，可用原生 `form` 属性关联表单外的操作。
- `x-action` 的 `id` 或 `:id` 落在实际表单上。需要在表格外放表单时，给行内提交按钮加匹配的 `form` 或 `:form`，同时检查按钮和表单的权限。`hidden` 用于外置隐藏表单，即使正文为空也不生成默认按钮。将它放在带有独立 `data-write-status` 的 `data-write-host` 内，确保失败提示可见。
- 同一端点的多种动作共用一个表单。提交按钮用 `name` 和 `value` 提供本次操作的值，动态 `:form` 与 `:id` 用同一表达式。批量操作用 `data-write-include="list:ids"` 从列表表单读取勾选行，省略 `:ids` 时读取其全部可提交字段，多个表单按空格分隔。列表数据变更后用 `reload` 在成功时刷新当前页。逐项回执（例如订单批量完结）用独立结果区展示失败详情，由用户选择刷新时机。
- 默认 `target="result" swap="innerHTML"`。静态 `swap` 可选 `innerHTML`、`outerHTML`、`delete`、`morph`。后三种需指定 `target="this"` 或 `target="#元素ID"`。行内动态目标用 `:target` 生成同样形状，确认真实响应适合更新该目标。

[折扣条件](../internal/templates/admin/order/discounts.html)的 `cn.Amount` 为空时按普通条件展示。金额条件先检查 `cn.Amount.Valid`，有效时用 `{{money(cn.Amount.Cents, "¥")}}`。例如 `9007199254740993` 分显示为 `¥90071992547409.93`。无效时使用 `fmsginvalid`，合法的零门槛显示为 `¥0.00`。精度要求见[分层判据](../AGENTS.md#分层判据)。

### 资源、控件与局部更新

```jet
<a x-resource href="/admin/inventory/warehouses"></a>
<a x-resource class="settings-quick-link" :href='queryURL("/admin/sites", "projectId", selectedProject)'></a>
<a x-can href="/admin/inventory/warehouses">{{t("navWarehouses", "仓库管理")}}</a>
<button x-drawer-trigger :src='queryURL("/admin/inventory/warehouses/new", "project", selectedProject)' size="wide"></button>
<form x-action method="post" x-if=".CanCancel" action="/admin/inventory/purchases/cancel"
          :params='map("projectId", selectedProject, "id", o.ID)'
          t:label="purCancel|取消单据" reload></form>
```

- 使用资源配置的名称、译名和图标时，写空的 `<a x-resource href="…"></a>`。Jet 按 GET 地址读取授权资源，无权或找不到可用资源时不输出链接。已有 `x-resource` 的标签无需再写 `x-can`，重复声明会导致编译失败。
- 自定义链接正文时写 `<a x-can href="…">…</a>`。独立区块可写 `<section x-can="POST /api/inventory/warehouse/create">…</section>`。元素已有请求地址时用无值的 `x-can`，动态地址用 `:href`、`:action`、`:data-read-src` 或 `:data-drawer-src` 绑定。Jet 依次执行 `x-for`、`x-if`、授权和正文，地址只求值一次。
- `x-drawer-trigger` 打开后台抽屉。`x-action` 自带独立 POST 表单、CSRF、确认和结果区，放在其他表单外。空正文时可通过 `t:label` 和 `icon-name` 自定义文案和图标。
- `x-write` 和 `x-drawer` 默认按提交地址判断是否显示保存按钮。要让整个表单在无权时不渲染，加上 `x-can`。此时 `:allowed=".CanSave"` 可进一步控制保存按钮。单独使用 `:allowed` 会替换按钮的默认权限判断。
- 编辑器工具栏、结构树和属性面板使用普通 `input`、`button` 和 `select`。样式由 CSS 决定，交互继续使用已有的 TypeScript 和 `data-*`、`aria-*`。图标用 `{{icon("warehouse")}}`。

```jet
<button type="button" class="btn" x-for="row in .Rows" x-if="row.Visible" :data-id="row.ID">{{row.Name}}</button>
<input class="form-input" type="search" id="filter" name="q" :value=".Keyword" autocomplete="off">
```

公共部件在 `pkg/view/ui/templates` 中用声明导出。`+on:tag` 将声明限制在对应原生标签，`+method:post`、`+type:button` 等要求固定属性。带 `+content` 的控件把子节点传给 Jet 正文插槽。块签名独占一行，参数没有默认值时必填。布尔和整数默认值参与静态校验。`+attrs` 允许受限透传，模板在开始标签中用 `{{yield content}}` 接收属性。成对部件另写结束块名，具名插槽用 `+open:名称` 或 `+close:名称` 指定捕获位置。

```jet
{* @component x-note note +on:p +attrs *}
{{block note(label, className="form-hint")}}
<p class="{{className}}"{{yield content}}>{{label}}</p>
{{end}}
```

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
{* topbarTitle 默认复用 pageTitle，标题可由路由资源提供。 *}
{{block body()}}
<div class="stack">…内容…</div>
{{end}}
```

### 1.2 列表骨架 `list_shell.html`

有筛选条件时用 `section x-list-filter` 包裹筛选表单。单列表页省略列表卡标题，多卡片页面用 `:title` 传入各区域已取词的标题。Jet 自动引入公共骨架。页面把动作写进 `actions` 插槽，额外工具放进 `toolbar`，卡片底部按钮放进 `footer`。这些插槽均可省略。

```jet
<section x-list-filter>
    <form class="filter-fields" method="get" action="/admin/inventory/warehouses">
        <input class="form-input" name="keyword" :value=".FilterKeyword">
        <button class="btn" type="submit">{{t("uiFilterOpen", "筛选")}}</button>
    </form>
</section>
<section x-list-card>
    <template x-slot="actions">
        <a class="btn" x-can href="/admin/inventory/warehouses">{{t("navWarehouses", "仓库管理")}}</a>
    </template>
    <table x-table class="data-table">
        <template x-slot="head"><th>{{t("invLabelName", "仓库名称")}}</th></template>
        {{range _, row := .Rows}}<tr><td>{{row.Name}}</td></tr>{{end}}
    </table>
    <nav x-pagination :page=".Pagination" :path='.["req_path"]'></nav>
</section>
```

#### 工程筛选

后台列表复用[工程筛选块](../internal/templates/admin/partials/project_filter.html)。它使用 `x-field filter`，表单的提交地址、额外参数和单工程时的隐藏字段由页面决定。工程列表提供 `ID` 和 `Name`，`selected` 传当前工程 ID。

```jet
{{import "../partials/project_filter.html"}}
{{yield projectFilter(id="disc-project", projects=.Projects, selected=selectedProject, label=t("discProject", "站点工程"))}}
```

查询键默认是 `project`。接口使用 `projectId` 时传 `name="projectId"`。已有 `data-auto-filter` 的表单沿用其交互，单独的工程切换表单可传 `auto=true`。只显示读屏标签时传 `srOnly=true`。传已取词的 `emptyLabel` 可增加一个空值选项，供全部工程或个人空间使用。编辑表单需要必填、错误提示或其他选项时使用相应的原生字段。

### 1.3 批量条 `bulk_bar.html`

在列表的提交表单内用 `div x-bulk-bar` 包住批量操作。将权限条件同时用于操作栏和表格的 `:selectable`。默认计数使用 `uiBulkSelected`，自定义 `count` 时保留 `{n}`。Jet 只为可操作的用户输出操作栏，初始隐藏。选中行后，列表控件显示操作栏并把文案中的 `{n}` 替换为勾选数量。

```jet
{{if canBulk && len(.Rows) > 0}}
<div x-bulk-bar>
    <button type="submit" class="btn btn-sm btn-danger" t="uiBulkDelete"
            t:data-confirm="ruleConfirmDel|确认删除？" data-confirm-danger>批量删除</button>
</div>
{{end}}
```

按钮保留原生 `form`、`formaction`、`formmethod`、`name`、`value` 和 `disabled`。外部表单用 `form` 指定归属，按钮独立改投且用 `x-can` 自动授权时，同时写出目标 `formaction` 和 `formmethod="post"`。需要图标时直接放入按钮正文。按钮文字放在正文中。确认提示用 `t:data-confirm`，危险操作另加 `data-confirm-danger`。

[仓库商品 SKU](../internal/templates/admin/inventory/inventory_stock_skus.html) 的批量变动先打开远程抽屉。在批量条中放入下面的按钮，用 `disabled` 声明初始状态。

```jet
<button x-drawer-trigger size="wide" data-bulk-drawer="ids" disabled
        :src='queryURL("/admin/inventory/adjust/batch", "project", selectedProject)'
        t="skuBulkAdjust">批量库存变动</button>
```

表格在表单外时，`x-table` 的 `check-form` 和每行 `x-row-check` 的 `form` 都填批量条所在表单的 ID。`data-bulk-drawer` 指定 URL 的参数名。每次选择变化，公共列表控件按计数所用的可见、可勾选行替换同名参数，保留 `project` 等其他参数。选中两行时追加 `ids=s1&ids=s2`，清空时移除全部 `ids` 并禁用按钮。

### 1.3.1 公共表格

列表只在有数据时逐行输出、无数据时显示空行，可直接用 `{{range _, row := .Rows}}`、`{{else}}` 和 `{{end}}`。普通空行使用 `<tr x-empty-row t:title="owNoOrders|没有符合条件的订单"></tr>`，带操作或多段说明时使用 `x-empty-cell`。整张表、汇总或分页都取决于集合是否为空时保留外层条件。

[表格骨架](../pkg/view/ui/templates/admin/partials/table_shell.html)把全选框放在首列，把行操作放在末列。两个开关默认关闭。表头插槽只写业务列。下面以联系人分群为例，假设列表位于批量删除表单中。只有编辑权限时，用户仍能打开抽屉，页面不显示勾选框。

```html
{{canBulk := canAccess("/admin/mail/segment/delete", "POST")}}
{{canEdit := canAccess("/admin/mail/segment/save", "POST")}}
<table x-table :selectable="canBulk" :actions="canEdit">
    <template x-slot="head">
        <th t="mailSegName">名称</th>
        <th t="mailSegCount">人数</th>
    </template>
    {{range _, sg := .Items}}
    <tr>
        <td x-row-check :value="sg.ID"></td>
        <td>{{sg.Name}}</td>
        <td>{{sg.MemberCount}}</td>
        <td x-row-actions>
            <button x-drawer-trigger
                    :src='route("admin.mail.segmentsForm", "id", sg.ID)'
                    t="uiActEdit">编辑</button>
        </td>
    </tr>
    {{else}}
    <tr x-empty-row t:title="mailSegEmpty|还没有分群"></tr>
    {{end}}
</table>
```

此例的两列业务数据始终显示。两端都开启时空态跨四列，仅开启一端时跨三列。业务列有条件时，表头和数据格使用相同条件。一个表头跨多列时，空态按渲染后的 `colspan` 计数。标题默认取 `uiColActions`（操作），在表格上加 `t:actions-label="mlCampsColActs|操作"` 可改用其他词条。

窄屏需要的列名可从当前表格的单行表头取得。脚本在独立表格、同页多表和局部更新时各自匹配，保留显式的 `data-label`，包括空串。勾选格、空态跨列行及无法单独对应表头的合并单元格不自动取名。复杂表头、定制短标题以及无脚本也需列名时，在单元格上写 `t:data-label="discName|名称"`。

- 行内有多个操作时，表级 `:actions` 传入可用入口的并集，包括只读详情。每个入口再分别检查授权和该行的业务资格。把条件写在单元格里面，避免某一行缺列。
- 若只有部分行可选，在勾选格上写 `<td x-row-check :value="row.ID" :selectable="row.CanSelect"></td>`。表格启用多选时，不能勾选的行保留空格。表单在外部时改用 `<td x-row-check :value="row.ID" form="bulk-form"></td>`，由对应表单提交 `ids`。
- [内容模板列表](../internal/templates/admin/contenttemplate/content_templates.html)把批量表单放在表格外。用 `<table x-table :selectable="canBulk" check-form="ct-bulk-form">` 关联表头全选框，行内写 `<td x-row-check form="ct-bulk-form" :value="tpl.ID"></td>`。两个 ID 都用同一个静态值，批量提交只带选中的可用行。
- [菜单树](../internal/templates/admin/system/menus.html)使用 `<table x-table data-tree-table>`。保留行的树节点 ID、深度、初始隐藏状态和展开按钮，验证收起分支后隐藏行不参与批量操作。
- 勾选格的 `name` 默认是 `ids`，可按 DTO 写非空静态字段名。若要保留禁用框，可写 `<td x-row-check form="bulk-form" name="itemIds" :value="row.ID" :disabled="row.Locked"></td>`。始终禁用可直接写 `disabled`。验证全选计数与实际提交时，禁用行都应排除。
- 表格可用 `class`、`wrap-cls`、`aria-label` 和 `key` 定制表格、滚动容器、可访问名称与列设置标识。`:pin-check="false"` 和 `:pin-actions="false"` 分别关闭默认固定首列和末列。缩略图使用 `{{yield tableThumb(src=row.Image, alt=row.Name, size="sm")}}`（先 `{{import "/admin/partials/table_thumb.html"}}`），小图为 28px，默认中图为 36px；勾选数量用 `{{yield badgeSelectionCount(label=...)}}`（`{{import "/admin/partials/badge_shell.html"}}`）。

普通 `<table>` 独立使用空态控件时，必须用 `:cols` 指定除勾选列以外的列数，有勾选列时另传 `:selectable`。独立使用时，`x-row-check` 未指定 `form` 默认关闭、指定 `form` 默认开启，`x-row-actions` 仅可放在 `x-table` 内。

需要自定义空态时，可在 `x-table` 内用下面的行替换示例的 `tr x-empty-row`。空态和读取失败使用同一跨列方式，正文分别取词。

```html
<table x-table>
    <template x-slot="head">
        <th t="mailSegName">名称</th>
        <th t="mailSegCount">人数</th>
    </template>
    <tr>
        <td x-empty-cell>
            <div class="empty-state" role="status">
                <p class="empty-title" t="mailSegEmpty">还没有分群</p>
            </div>
        </td>
    </tr>
</table>
```

### 1.4 空态与分页

| 标签 | 参数 | 说明 |
|---|---|---|
| `emptyState(title)` | 已取词标题 | 空态容器（`role=status`），不写说明文案 |
| `emptyState(title, actionHref, actionLabel)` | 已取词 | 带一个自解释动作 |
| `<nav x-pagination>` | 已计算的分页事实、请求路径 | 使用 `page` / `limit`，保留其它筛选条件，职责见 [AGENTS.md](../AGENTS.md)「分层判据」 |

```jet
{{emptyState(t("invWhyEmptyHead", "还没有变动原因"), emptyHref, emptyLabel)}}
<nav x-pagination :page=".Pagination" :path='.["req_path"]'></nav>
```

自定义参数名时直接传给同一片段。下例分别使用商品目录的 `size` 和[邮件账号列表](../internal/templates/admin/mail/mail.html)的独立页码键 `account_page`，后者不附带页大小。

```jet
<nav x-pagination :page=".Result.Pagination" :path='.["req_path"]' limit-param="size"></nav>
<nav x-pagination :page='.["Pagination"]' :path='.["req_path"]' page-param="account_page" limit-param=""></nav>
```

### 1.5 内联提示 / 指标卡 / 详情键值（`alert_shell` / `stat_shell` / `data_list_shell`）

| 部件 | 块与参数（默认值） | 说明 |
|---|---|---|
| `alert_shell.html` | `alertOpen(tone="info", title="", live="")` / `alertClose()` | 常驻语义提示条（`info/success/warning/danger`）；`live` 可选 `""`/`"polite"`（`role="status"`）/`"assertive"`（`role="alert"`）；支持 `actions` 插槽（写在 `alertClose()` 之前） |
| `stat_shell.html` | `statCard(label, value, note="", delta="", deltaTone="flat", href="")` | KPI 卡放在原生 `.stat-grid` 容器内，默认自适应，可追加 `stat-grid-three` 或 `stat-grid-six`。`deltaTone` 支持 `up/down/flat`；`href` 走 `safeURL`；支持 `header`/`footer` 插槽（写在 `statCard(...)` 之前） |
| `data_list_shell.html` | `dataListItem(label, value="", wide=false)`、`dataListItemOpen(label, wide=false)` / `dataListItemClose()` | 外层用 `<dl class="kv">`，按需追加 `kv--compact` 和 `kv--bordered`。单项用 `wide` 占整行。`dataListItemOpen` 内可嵌套 `<span class="badge badge-info">` 或链接 |

```jet
<div x-alert tone="warning" t:title="uiKitAlert|语义提示" live="polite">
    <p>{{t("uiKitHint", "开发环境专用：部件骨架与微控件的真实渲染示例。")}}</p>
    <template x-slot="actions"><a class="btn btn-sm" href="/admin/dev/ui-kit">{{t("uiKitTitle", "组件陈列")}}</a></template>
</div>

<div class="stat-grid stat-grid-three">
    <div x-stat t:label="uiKitStat|指标概览" value="1,284" delta="+12.4%" deltaTone="up"></div>
</div>

<dl class="kv kv--compact kv--bordered">
    <div x-data-item label="ID" value="ORD-1001"></div>
    <div x-data-item t:label="uiKitStat|指标概览" wide>
        <span class="badge badge-success">OK</span>
    </div>
</dl>
```

`x-data-item` 的 `value` 与非空正文互斥。值来自业务字段时用 `:value`，嵌入徽标、链接等内容时省略 `value`。

### 1.6 操作菜单 / 轻浮层 / 骨架屏（`dropdown_menu_shell` / `popover_shell` / `skeleton`）

| 部件 | 块与参数（默认值） | 说明 |
|---|---|---|
| `dropdown_menu_shell.html` | `dropdownOpen(id, label, triggerCls="btn btn-sm", align="end")`、`dropdownLink(label, href, danger=false)`、`dropdownItem(label, danger=false)`、`dropdownSep()`、`dropdownClose()` | 声明式操作下拉菜单（`role="menu"`/`menuitem`）；底层走 `WBUI.popover` 原生 Top-Layer，不会被表格或卡片裁切，支持方向键/Esc 键盘导航 |
| `popover_shell.html` | `popoverOpen(id, label, triggerCls="btn btn-sm btn-ghost", title="", align="start")`、`popoverClose()` | 轻浮层（口径说明、行内预览）；走原生 Top-Layer，支持 `data-popover-close` |
| `skeleton.html` | `skeletonLine(width="full")`、`skeletonBlock(height="md")`、`skeletonCard(lines=3)` | 局部加载占位（统一 `aria-hidden="true"` 与 `data-slot="skeleton"`） |

跳转项用 `dropdownLink`，公共块通过 `safeURL` 过滤地址。操作项用 `dropdownItem`，固定输出 `type="button"`。分隔线用 `dropdownSep`。

```jet
{{import "/admin/partials/dropdown_menu_shell.html"}}
{{import "/admin/partials/popover_shell.html"}}
{{import "/admin/partials/skeleton.html"}}

{{yield dropdownOpen(id="row-act", label=t("uiKitDropdown", "操作菜单"))}}
    {{yield dropdownLink(href="/admin/dev/ui-kit", label=t("uiKitParts", "插槽部件"))}}
    {{yield dropdownSep()}}
    {{yield dropdownItem(label=t("uiKitTitle", "组件陈列"), danger=true)}}
{{yield dropdownClose()}}

{{yield popoverOpen(id="kpi-help", label="?", title=t("uiKitPopover", "轻量浮层"))}}
    <span t="uiKitHint">开发环境专用：部件骨架与微控件的真实渲染示例。</span>
{{yield popoverClose()}}

{{yield skeletonCard(lines=3)}}
```

---

### 1.7 标签页 `tabs_shell.html`

筛选表单要记住当前页签时，在 `x-tabs` 上用 `input` 指定隐藏字段的唯一 ID，每个 `x-tab` 上用原生 `value` 给出实际提交值。初值由 Jet 渲染。点击和键盘切换只改这一项，空字符串也是有效值。省略 `input` 时只切换面板。参见[流量总览](../internal/templates/admin/traffic/overview.html)。

原生控件加 `data-auto-submit` 可在改变时提交所属表单，支持外部 `form` 关联。有 `data-auto-filter` 的表单由筛选器统一提交。要保留当前页面的其他查询参数、重复值和锚点，可像[画布语言选择](../internal/templates/workbench/layout.html)一样用独立的 `<select name="lang" data-auto-submit="query">`。

按钮和面板使用相同的 `panel` 值。容器的 `active` 填初始面板 ID，动态值用 `:active`。选用当前用户可访问的面板。容器给出的非空选择优先于子级 `active`，嵌套组独立选择。Jet 生成标签角色和双向关联的 `aria-controls`、`aria-labelledby`，未激活的按钮带 `tabindex="-1"`，对应面板带 `hidden`。独立授权的内容要把按钮和面板放进同一个权限条件。下例中的 `canCrawlRead` 取自收录页的抓取记录读取权限。

```jet
<div x-tabs id="index-tabs" active="ix-overview">
    <div x-tab-list>
        <button x-tab panel="ix-overview" t="trfIdxTabOv">收录概览</button>
        {{if canCrawlRead}}
        <button x-tab panel="ix-crawl" t="trfIdxTabCrawl">抓取记录</button>
        {{end}}
    </div>
    <div x-tab-panel panel="ix-overview">…</div>
    {{if canCrawlRead}}
    <div x-tab-panel panel="ix-crawl">…</div>
    {{end}}
</div>
```

面板内有独立的重型控件时，可在最终的 `role="tabpanel"` 元素上加 `data-lazy-panel`。面板隐藏期间，`WBUI.lazy` 的 DOM 扫描会跳过其中的触发节点，公共 Tabs 在展开时重新扫描。其他区域有同类控件时仍会加载共享脚本。这个属性不推迟服务端取数、静态导入或已经注册的控件初始化。用例见[首页双向切换测试](../internal/templates/static/js/ui/dashboard-home-browser.test.cjs)。

### 1.8 长表单与详情页的分区导航

[商品编辑](../internal/templates/admin/product/product_edit.html)把分区目录、编辑内容、保存与历史放在同一页。[订单详情](../internal/templates/admin/order/order_detail.html)给明细表留出整行宽度，用 `work-wide` 将目录横排。窄屏自动改成单列，吸顶目录保留跳到操作区的入口。

引入[工作区模板](../pkg/view/ui/templates/admin/partials/work_area.html)，在 `[data-work-area].work-area` 下依次放三个直接子元素。

| 区域 | 模板约定 |
|---|---|
| `nav.work-nav` | 调用 `{{yield workNavHead()}}`，再按顺序写 `<a href="#分区ID">`。链接和目标使用相同的授权与业务条件。点击时自动展开折叠区域，滚动时标记当前位置。 |
| `.work-body` | 每个分区有稳定且唯一的 ID。对某张表、商品行或抽屉的局部操作留在对应位置。独立保存的内容分属不同表单。 |
| `aside.work-side` | 首项 `.work-actions` 放主操作，目录中为它保留一个锚点。保存按钮用原生 `form` 指向所属表单。可编辑页面调用 `{{yield workPending()}}`，日志按 `ol.work-history` 展示。 |

在受控表单上声明 `data-dirty-guard` 和 `data-work-save`。后者是唯一保存按钮的选择器，只匹配该表单关联的可用提交按钮。Ctrl/Cmd + S 优先使用焦点所属表单，未聚焦表单时使用 `data-work-main`。通过 `data-work-watch` 跟踪由写入构造器读取的无名输入，通过 `data-work-section` 指明不在所属分区中的控件归属。

[文章编辑](../internal/templates/admin/content/article_edit.html)和商品编辑用 `data-save-before="主表单ID"` 标记切换画布、站点或语种的链接与独立操作表单。主表有修改时，先校验并保存，再继续原操作。保存失败、保存期间有新输入或其他独立表单尚未保存时，页面会保留输入并停止跳转。

进入画布前应明确编辑范围。

| 入口 | 保存的影响 |
|---|---|
| 正文或商品描述 | 第一次把富文本转换为区块。切回富文本会显示保留的原文，再次打开画布沿用上次排版，两份内容各自保存。带返回地址时手动保存后回到原区段。 |
| 本站整页布局 | 仅已发布的实例可用。保存会发布本站该页面的所有语言版本。首次脱离共享模板需确认，停留在画布内不会自动发布。 |
| 共享模板 | 保存草稿和发布分开。发布影响所有跟随这个模板的页面。 |

共享脚本只在工作区页面加载。[订单设置](../internal/templates/admin/order/order_settings.html)的两个表单分别提交，其他区域还有修改时会延后整页刷新。新增行需要重新读取服务端 ID 时，用 `data-work-freeze` 锁定提交中的表单，配合外层 `data-work-freeze-area` 覆盖表外操作。若历史区需要在保存成功后重新读取，给包裹 `x-widget` 的元素加 `data-work-refresh`。折叠期间保留按需读取行为。

## 二、表单与字段

### 2.1 表单壳 `form_shell.html`

```jet
<form x-write x-can id="reason-new-form" :action='withQuery("/admin/inventory/reason/create", .ListQuery)'
        :next="cancelHref" :cancel-href="cancelHref" t:save-label="invWhyCreate|新建自定义原因">
    <input type="hidden" name="projectId" value="{{selectedProject}}">
    <input x-field t:label="invWhyLabelCode|原因 code"
           type="text" class="form-input" id="rs-new-code" name="code" required>
</form>
```

### 2.2 字段 `form_field.html`

单个复选字段用 `<input x-field type="checkbox" name="enabled" value="1" :checked=".Enabled" t:label="discOn|启用">`。静态 `type="checkbox"` 选择复选布局，标签包住输入框，可省略 `id`。支持 `wide`、`t:help` 和普通字段的条件显示属性，不能与 `filter` 同用。多选项共用说明、权限矩阵或标签内含链接时保留原生分组。

给 `input`、`select` 或 `textarea` 加上 `x-field`，在控件上写一次 `id` 和标签。固定文本用 `label="SKU"`，需要翻译时用 `t:label="key|中文兜底"`。Jet 自动引入 `form_field.html`，在控件前后分别调用 `fieldOpen` 和 `fieldClose`。

```jet
<input x-field t:label="invLabelName|仓库名称" wide
       t:help="invPhName|仓库名称（如 苏州仓）" :error='nameError'
       class="form-input" id="wh-name" name="name" type="text" :value="w.Name"
       required>
<select x-field t:label="invMoveColDir|方向" class="form-select" id="direction" name="direction">
    <option value="in">{{t("invDirectionIn", "入库")}}</option>
    <option value="out">{{t("invDirectionOut", "出库")}}</option>
</select>
```

- `id` 留在控件上，同时用于标签的 `for`。原生 `required` 同时启用浏览器校验和标签上的必填星号。
- `wide` 让字段在 `.form-grid` 中占满一行。`:help` 和 `:error` 接收文本。示例中的 `nameError` 是当前错误提示，无错误时传空串或省略 `:error`。
- 有说明时输出 `<id>-hint`。错误区使用 `<id>-error`，内容为空时隐藏。Jet 将非空帮助和错误的 ID 与控件已有的 `aria-describedby` 合并去重。初始有错误时输出 `aria-invalid="true"`。
- `x-field`、`label`、`wide`、`help`、`error` 和下面的容器属性由 Jet 处理，其他原生属性和控件内容保留。选项照常写在 `select` 内，文本域初值写在 `textarea` 的开闭标签之间。

单字段按条件显示时，把条件直接写在控件上。以下示例在同一表单的 `kind` 为 `rule` 时显示整个字段。

```html
<input x-field id="tag-days" name="days" type="number" label="天数"
       data-show-if-field="kind" data-show-if-value="rule" field-hidden>
```

两个条件属性成对传给外层 `.form-field`，动态值可用 `:` 绑定。来源为控件的 `name`，没有名称时读取 `data-show-if-key`。多个候选值用逗号分隔，空串只匹配空值。`field-hidden` 或 `:field-hidden` 控制外层初始隐藏，原生 `hidden` 只隐藏输入控件。脚本挂载后按来源值切换，未命中时禁用内部输入，避免隐藏值参与提交。多个控件共用同一条件时，仍可在共同容器上声明一次。

输入框带候选列表时，原生 `list` 指向同页 `datalist` 的 `id`。由 `x-field` 生成标签、必填标记、提示和错误区。

```jet
<input x-field class="form-input" id="wh-code" name="code" list="wh-codes" required wide
       t:label="invLabelCode|仓库短码" t:help="invPhCode|仓库短码（如 SZ，大写字母数字）">
<datalist id="wh-codes">
    <option x-for="code in codes" :value="code"></option>
</datalist>
```

### 2.3 表单操作条

`form x-write` 已含操作条。独立操作条使用下面的写法，`form` 对应目标表单的 `id`，在表单内部可省略。

```html
<div x-form-actions form="contact-edit-form"
     cancel-href="/admin/mail/contacts"
     :allowed='canAccess("/api/mail/contact/save", "POST")'
     t:save-label="mlCtFormSave|保存"></div>
```

默认隐藏保存按钮，提供 `:allowed` 时按权限与业务条件显示。省略 `cancel-href` 时不显示取消链接。保存和取消均有默认取词，按需用 `t:save-label`、`t:cancel-label` 覆盖。

### 2.4 CSRF

- `form_shell` / `drawer_shell` 已统一渲染 `<input type="hidden" name="csrf_token">`，页面不再手写、也不重复 `import csrf_field.html`。
- 手写的后台提交表单在表单内放一个 `<input x-csrf type="hidden">`，或使用全局短标签 `{{csrfField()}}`。两者共用请求级令牌与 HTML 转义，每个表单只选一种。

---

## 三、抽屉与局部反馈

### 3.1 全局抽屉壳（`admin/layout.html`，唯一一份）

标题栏、关闭按钮、宿主级错误区都在全局 `<aside data-drawer data-write-host>` 里。
发起按钮声明标题/宽度，片段不重复渲染：

```html
<button x-drawer-trigger
        :src='queryURL("/admin/inventory/warehouses/edit", "project", selectedProject, "id", w.ID)'
        class="btn btn-sm btn-ghost" size="wide" t:label="uiActionEdit|编辑"></button>
```

抽屉入口只声明一次站内地址。组件固定输出 `type="button"`，默认样式为 `btn btn-sm`。使用 `t` 和纯文本正文时，按钮与抽屉标题共用这条译文，保留资源图标。标题需要不同文案时才写 `t:title`。自定义结构正文时，标题默认来自资源。原生脚本把有效片段放入当前抽屉的 `[data-drawer-body]`，关闭或切换时取消旧加载。入口使用资源的名称和图标时，可直接使用 `<button x-drawer-trigger src="/admin/menus/new"></button>`。

- 本地抽屉在 `<template id="tpl-x">` 里放内容，按钮使用 `data-drawer-open="#tpl-x"`。
- 远程片段可以使用编译期的 `<template x-switch>`、`<template x-if>`、`<template x-slot>`。检查 Jet 展开后的引用闭包和实际响应，远程 HTML 不得留下原生 `<template>`。
- [调拨入口](../internal/templates/admin/inventory/inventory_transfers.html)保留单据状态判断，`x-drawer-trigger` 按具体 GET 地址核验[动作守卫和读取守卫](../internal/module/inventory/http/inventory_router.go)。动作对应的 POST 资源提供名称和图标。读取和写入任一缺失，按钮都不输出。实际提交还会重新鉴权。
- 抽屉内切换步骤时，按钮只写 `type="button" data-drawer-src="/…"`，查询表单写 `data-drawer-step method="get" action="/…"`。失败时保留当前表单，错误显示在抽屉宿主。

### 3.2 抽屉片段 `drawer_shell.html`

[采购退货抽屉](../internal/templates/admin/purchase/drawers/purchase_return_form.html)使用 `x-table` 和 `x-empty-cell`。表格骨架不引入[缩略图预览](../pkg/view/ui/templates/admin/partials/table_thumb.html)。缩略图块会单独导入含运行时 `<template>` 的预览块，在远程抽屉中展示图片时使用普通 `img`。

```jet
<form x-drawer x-can id="warehouse-edit-form" :action='withQuery("/admin/inventory/warehouse/update", .ListQuery)'
          t:save-label="invListSave|保存仓库">
    <input type="hidden" name="projectId" value="{{.SelectedProject}}">
    <input type="hidden" name="id" value="{{w.ID}}">
    <input x-field t:label="invLabelCode|仓库短码"
           type="text" class="form-input" id="wh-edit-code" name="code" :value="w.Code" required>
</form>
```

#### 整页和抽屉共用表单

[标签抽屉](../internal/templates/admin/product/drawers/product_tag_form.html)在片段根内直接定义 `productTagForm(drawer=true, cancelHref="")`，访问抽屉时在原位渲染。[新建页](../internal/templates/admin/product/product_tag_new.html)和[编辑页](../internal/templates/admin/product/product_tag_edit.html)通过 `{{import "drawers/product_tag_form.html"}}` 导入定义，再在内容区调用 `{{yield productTagForm(drawer=false, cancelHref=cancel)}}`。这样整页保留自己的返回链接，抽屉保留成功后关闭和刷新行为。新建和编辑都要提供 `.RuleTypes`，包括初始类型为手工、之后才切换为自动的情况。

#### 分配抽屉只共享字段

[商品分配](../internal/templates/admin/product/drawers/product_assign_form.html)在自己的表单里调用[分配字段](../pkg/view/ui/templates/admin/partials/assign_fields.html)。

```jet
{{import "../../partials/assign_fields.html"}}
<form x-drawer method="post" id="product-assign-form" action="/admin/products/assign" dirtyGuard
      t:save-label="asnSave|保存分配">
    {{yield projectAssignFields()}}
</form>
```

- `assignFields()` 使用当前作用域的 `.RecordID`、`.Admins`、`.Roles` 和 `.LoadErr`，输出 `recordId`、`adminIds`、`roleCodes`。[邮件活动](../internal/templates/admin/mail/drawers/mail_campaign_assign_form.html)使用这个块，表单不提交 `projectId`。
- `projectAssignFields()` 先输出来自 `.ProjectID` 的 `projectId` 隐藏域，再调用 `assignFields()`。商品、订单、优惠券、采购和内容模板使用这个块。

### 3.3 局部读取

局部 GET 使用浏览器原生控件和固定 Jet 片段。表单沿用 `method="get"` 和 `action`。链接默认读取 `href`，当完整页面和片段地址不同时额外声明 `data-read-src`。按钮直接声明 `data-read-src`。

```jet
<form method="get" action="/admin/knowledge/search"
      data-read-target="#knowledge-search" data-read-swap="innerHTML">
    <input type="hidden" name="project" value="{{sel}}">
    <input type="search" name="q" required>
    <button type="submit">{{t("kbSearchAction", "检索")}}</button>
</form>
<div id="knowledge-search" aria-live="polite"></div>
```

- `data-read-target` 接受 `this` 或 `#id`。`innerHTML` 替换内容，`outerHTML` 替换整个元素。商品发布历史的“加载更多”用后者把按钮替换成新记录和下一页按钮。
- `x-widget` 用 `trigger="load"` 在可见时首载，用 `trigger="tab"` 在页签展示时首载，用 `trigger="intersect"` 在进入视口时首载。`include="#filter"` 读取同页筛选表单。可在表单上用 `data-widget-filter` 触发已加载组件的刷新。
- 轮询区域写 `data-read-trigger="poll" data-read-interval="2000"`，两秒后首次请求。需要立即读取时将触发方式改为 `load`。服务端返回的终态片段不再声明轮询。
- 输入搜索用 `data-read-search="#as-lookup" data-read-delay="300"`。响应复用较大的片段时，`data-read-select="#as-lookup-results"` 只提取该区域的子内容，保留当前输入框。

### 3.4 写成功 / 写失败反馈

只需显示操作结果时，用 `g.POST("/update", guard, h.Update)` 注册返回 `error` 的处理器，自动得到[操作回执](guide/http-and-writes.md#只需要操作消息)。共享请求层验证 `X-UI-Action: 1`、JSON 类型、`code` 和消息结构，再显示文本。字段错误按 `data.fields` 的字段名关联控件，批量明细来自 `data.items`。

```html
<form x-write x-can id="demo-update" action="/admin/demo/update" data-write-feedback="inline" :saveLabel='t("uiActSave", "保存")'>
    <input x-field id="demo-title" name="title" label="标题" required>
</form>
```

- 示例路径替换为已注册的 POST 操作。`x-write` 与 `x-drawer` 都可使用 `data-write-feedback`。`toast` 用提示消息，`inline` 在保留的宿主中显示，`silent` 只隐藏成功提示。刷新、关闭、跳转仍由模板声明。
- 返回新列表行、实体链接、预览或多个更新区域时继续使用 HTML 片段。需要公共 HTML 成功提示的操作用 `g.SuccessFragment().POST(path, h.Save)` 和返回 `error` 的处理器。固定提示在路由后追加 `.OnSuccess(key, fallback, args...)`，普通 Action 也可按此声明。数据接口在 JSON 路由后用 `.OnSuccess(key)` 指定成功词条。
- 失败直接 `return nil, err`，共享出口给出真实状态。局部错误进入声明的错误区并保留输入。

#### 断线重试与跨页重复提交

带当前账号标识的后台和工作台页面，普通 `data-write` 表单提交 Action 或 HTML 片段时，由[后台请求脚本](../internal/templates/src/js/write-intent.ts)自动附加 `Idempotency-Key`。模板无需另填字段。访客表单、自动提交、可替换请求、手写 fetch 和 OpenAPI 不走这套浏览器逻辑。

- 在安全上下文中，同一浏览器的同源标签页通过 IndexedDB 共享请求摘要、随机操作标识和时间，不存表单正文。账号、提交地址、工程、站点和业务输入参与匹配，轮换 CSRF 令牌不换键。浏览器存储不可用时停止发送。非安全 HTTP 必须先确认降级，只在当前表单内复用标识。跨设备、清除站点数据或改用其他浏览器后不能依靠本地记录去重。
- 遇到超时、断网或回执不明，先查看最新记录。解除本页限制不会发起请求。相同内容再次提交时复用原键。[服务端台账](../pkg/middleware/admin_idempotency.go)在身份、权限和 CSRF 校验通过后裁决，只回放已确认的 Action，不回放旧 HTML。保存成功后只有侧栏刷新失败时，只重试读取。
- 服务端终态保留 24 小时。收到明确成功的原表单可以继续保存，其他页面再次提交相同内容时须核实后选择“开始新操作”。已确认的业务拒绝允许修正后提交。服务端 `pending` 表示仍在执行或结果待查，不能靠刷新、换键或等待 24 小时认定失败。超期未确认或内容冲突时，先核对业务记录，确认确实要另做一次操作才可开始新操作。

---

## 四、徽标与短标签

| 标签 | 参数 | 说明 |
|---|---|---|
| `<span class="badge badge-info">` | 用 CSS 类选择配色，正文支持 `t` 和嵌套元素 | 通用状态徽标 |
| `taskBadge(status)` | 抓取任务状态枚举 | 状态 → 配色固定映射 |
| `aiJobBadge(state)` | AI 任务状态枚举 | 同上 |
| `severityBadge(severity)` | 严重度枚举 | 同上 |
| `createdLink(message, href, label, link="data-created-link")` | 状态句 / 链接地址 / 文案均已就绪；`link` 是 `a` 上的 data 钩子 | 新建成功的「状态句 + 下一步链接」结论片段 |
| `csrfField()` | — | 原生表单 CSRF 隐藏域 |
| `emptyState(...)` | 见 1.4 | 空态 |

```jet
<span class="badge badge-success" t="discOn">启用</span>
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
调用点 Jet 生成。按权限和业务事实选择下一步，参见[商品创建结果](../internal/templates/admin/product/components/product_created.html)与[文章创建结果](../internal/templates/admin/content/components/article_created.html)。
迁移存量页面时第四个参数传原钩子（如 `data-product-created-link`），发起表单的选择器不必改。

```jet
{{createdLink(t("artOkCreated", "文章已创建。写完正文后记得保存。"),
    route("admin.content.edit", "projectId", .ProjectID, "id", .ID),
    t("artsEdit", "编辑"), "data-article-created-link")}}
```

短标签的实现是「Go 只委托固定 Jet 片段并透传请求级 `t`/`lang`」——新增短标签照
`pkg/view/jet/partial_funcs.go` 的 `taskBadgeGlobal` 模式写，**不得在 Go 里拼 HTML 或属性串**。

---

## 五、原生写表单

整页编辑用 `<form x-write>`，抽屉用 `<form x-drawer>`。两者都可以省略 `method`，也可以显式写 `method="post"`。加上 `x-can` 后，Jet 按同一个 `action` 和 POST 方法鉴权。普通 `<form x-can action="…">` 省略方法时仍按 GET 鉴权。带参数和确认的独立操作用 `<form x-action method="post">`。Jet 输出原生表单、CSRF 隐藏域和反馈区，后台常驻脚本通过事件委托处理提交。动态插入的表单无需单独初始化。

特殊布局可以直接声明原生表单。在模板中独立校验操作权限，服务端提交时再次鉴权。

后台 Jet 对带静态 `data-write` 的原生表单补齐 `data-write-target="result"` 和 `data-write-swap="innerHTML"`，模板保留表单内的结果区和失败区。指定其它目标或交换方式时两项一起写，漏掉其中一个或写空值会在编译时报告模板行号。另有 `formaction` 的按钮独立声明目标、交换方式与成功动作。普通链接、GET 表单、独立文档预览以及构建器发布的访客控件沿用各自的协议。

```jet
<form data-write method="post" action="/admin/inventory/warehouse/create">
    {{csrfField()}}
    <input type="hidden" name="projectId" value="{{.SelectedProject}}">
    {* 仓库编码、名称等业务字段 *}
    {{if canAccess("/api/inventory/warehouse/create", "POST")}}
    <button type="submit" data-requires-js hidden>{{t("invCreateSubmit", "新建仓库")}}</button>
    {{end}}
    <div data-write-result></div>
    <p data-write-status role="status" hidden></p>
</form>
```

| 行为 | 模板声明与执行规则 |
|---|---|
| 成功区域 | `result` 指表单内的 `[data-write-result]`，`this` 指本表单，`#id` 指指定元素。用 `innerHTML` 更新内容，`outerHTML` 替换整个元素，`delete` 在成功后移除目标 |
| 防重复 | 提交期间锁定表单中的按钮，同一表单的重复请求会被忽略。多个表单写入同一区域时只接受最新请求的结果 |
| 确认 | 表单或提交按钮使用 `data-confirm`，确认后保留原提交按钮的名称和值 |
| 请求体 | 默认按表单编码，文件上传声明 `enctype="multipart/form-data"`。复杂对象用 `data-write-builder` 指定已注册的对象提供器 |
| 成功动作 | 模板按需声明 `data-write-next`、`data-write-nav`、`data-write-reload` 或 `data-write-close` |
| 失败 | 保留表单，在本表单的错误区反馈。无有效回执标记的数据 JSON、整页、重定向和错误片段均不能触发成功动作 |

后台和工作台通过共享脚本加载原生控件。表单外的提交按钮通过 `form="表单 id"` 关联，同样参与防重复提交。原本禁用的按钮保持禁用。

工作台编辑器入口静态导入面板请求模块。设置、密码、SEO、全局主题和诊断各用独立的空表单声明请求，保留 `data-write-builder`，通过 `requestSubmit()` 刷新。表单使用 `novalidate`，面板内尚未填完的字段不会阻断刷新。目标用 `data-write-target="#区域ID"` 指定，`data-write-swap="morph"` 使用本地 Idiomorph 更新内容，`data-write-sync="replace"` 让同一目标只接收最近的请求结果。设置和密码共用 `#wb-settings-content`，可见密码框通过 `form` 直接归属密码表单。全局主题保存表单用裸属性 `data-write-snapshot` 向保存回调提供提交时的数据。

### 同一组字段提交到不同地址

独立按钮使用 `type="submit"` 与 `formaction`，自行声明目标、交换方式、确认和成功动作。用 Jet 自动判断权限时还需写 `formmethod="post"`。只做预览或行编辑并允许字段暂时不完整时可指定 `formnovalidate`。示例取自语言清单的新增按钮。

```jet
<button type="submit" formmethod="post" formnovalidate
        formaction="/admin/settings/locales/rows" name="action" value="add"
        data-write-target="#locale-rows" data-write-swap="innerHTML">
    {{t("cfgAddLocale", "添加语言")}}
</button>
```

### 从其他表单取值

`data-write-include` 用空格分隔来源。`article-form` 表示读取这张表单的可提交字段，`ord-list-form:ids` 只取其中名为 `ids` 的字段。来源使用表单 id，不写 `#`。附加字段按控件的实际表单归属收集，跳过其他表单的 `csrf_token`。多个动作共用选中行时，使用独立表单和外部提交按钮，避免嵌套表单。

```jet
<form id="ord-bulk-status-form" data-write method="post" action="/api/order/status"
      data-write-include="ord-list-form:ids ord-bulk-remark-form:remark"
      data-write-target="#ord-bulk-result" data-write-swap="innerHTML" hidden>
    {{csrfField()}}
</form>
```

### 自动读取评分与多区域响应

- 只读的评分表单加 `data-write-auto`，首次挂载时自动提交一次。手动刷新仍使用提交按钮。
- 需要同步多个区域时，在请求宿主用 `data-write-regions` 声明允许更新的全部附加区域 id。响应中每个附加区域带匹配的 `id` 与 `data-write-oob="outerHTML"` 或 `data-write-oob="innerHTML"`。例如创建 MCP 令牌时，明文只进入当前抽屉，`mcp-token-panel` 更新页面列表。对版本字段等按权限输出的区域，发起模板和响应模板使用相同的授权条件。

### 访客表单与工作流

访客页面在发布时生成静态 HTML。构建器按实际使用的属性挑选脚本，`data-write` 引入 `request.js` 和 `native-form.js`，`data-site-read` 引入 `site-data.js`。发布时可以将这些脚本合并到按内容寻址的运行时文件，纯展示页无需加载表单提交逻辑。资源选择见 [ui_script.go](../pkg/builder/ui_script.go)。

访客表单用原生 `method="post"` 和 `action` 指向已注册的界面端点。`data-write-session="visitor"` 让写请求从当前访客会话读取 CSRF 令牌，通过 `X-CSRF-Token` 提交。页面不能把后台令牌写入静态文件。以[账号组件](../pkg/builder/components/userforms/user_forms_widget.html)的找回密码表单为例，外层组件负责读取会话并启用字段。

```jet
<form method="post" action="/api/site/user/ui/forgot" data-user-flow="forgot"
      data-write data-write-session="visitor"
      data-write-target="result" data-write-swap="innerHTML">
    <fieldset data-user-fields disabled>
        <label>{{ t("ufgemail", "注册邮箱") }}<input type="email" name="email" required autocomplete="email"></label>
        <button type="submit">{{ t("ufgsubmit", "发送重置验证码") }}</button>
    </fieldset>
    <div data-user-result data-write-result></div>
    <div data-write-status role="status" aria-live="polite"></div>
</form>
```

- 账号、购物车和订单表单用 `data-write-target="result"` 更新表单内的 `[data-write-result]`，保留各自的业务标记。动态插入的设备撤销表单也由同一个提交监听器处理。
- [通用表单](../pkg/builder/components/form/form.html)用 `data-site-read="/api/site/user/session"` 和 `data-site-view="visitorSession"` 准备会话。提交成功后，`data-write-target="this"` 配合 `data-write-swap="outerHTML"` 将整张表单换成回执。失败只更新 `[data-write-status]` 并保留输入。
- [工作流](../pkg/builder/workflow/enhance.ts)在 `write:start` 时记录满足条件的规则，在响应通过校验且交换完成后，收到同一次提交的 `write:success` 才执行。两个事件的 `detail.owner` 指向原表单，`detail.requestKey` 是仅用于比对身份的对象。整表替换后，成功事件改由 `document` 派发。请求期间继续修改字段不会改变本次规则，失败、取消和已被取代的响应不会触发成功动作。普通同步表单仍在 `submit` 时执行规则。

运行 `bash scripts/check-write-attributes.sh`、`bash scripts/check-write-fields.sh`、`bash scripts/check-write-endpoints.sh` 和 `bash scripts/check-write-combinations.sh` 核对声明、字段、路由与动作组合。

---

## 六、Controller 侧配套（`pkg/view`）

选择出口时对照 [AGENTS.md](../AGENTS.md#响应协议) 和 [请求指南](guide/http-and-writes.md)。

- 仅反馈操作结果时，控制器可直接 `return h.svc.Update(ctx, req)`，绑定失败 `return err`。
- 按请求选择模板时使用 `(web.Result, error)`。整页可写 `return c.View(pageTemplate, data), nil`，局部可写 `return c.Fragment(fragmentTemplate, data), nil`。返回模板内的指定区块用 `c.Block`。
- 固定视图可用 [路由绑定](../pkg/web/view_binding.go) 或模板头 `{* @route GET /admin/example *}`，控制器直接 `return h.svc.List(ctx, req)`。检查实际路由协议、绑定结果和模板字段。
- 有两个返回值时，绑定失败写 `return nil, err`。对照成功、拒绝和重试的实际协议，检查错误区、输入与焦点。HTML 失败布局见[公共错误模板](../pkg/view/ui/templates/admin/errors/)。

---

## 七、模板引擎能力速查（T61）

`pkg/view/engine` 的四组纯展示能力已是全局模板函数（`cmd/jetcheck` 已登记 7 个，静态扫描不再报未注册）。下面是可复制的最小用法与**实测边界**。

### 7.1 具名插槽

调用方把 `template x-slot="名称"` 放在部件内部。Jet 编译时将内容送到对应位置，浏览器只收到展开后的 HTML。插槽中的动态文本沿用 Jet 转义。用普通 `template` 定义浏览器模板时省略 `x-slot`。

- 列表卡接受 `actions`、`toolbar` 和 `footer`。表格用 `head` 放表头单元格。
- 对话框直接调用公共块，`header` 在标题旁显示，`footer` 在底栏按钮前显示。按钮写在 `modalFoot()` 与 `modalClose()` 之间。

```jet
{{import "/admin/partials/modal_shell.html"}}
{{slot("header", .Heading)}}
{{yield modalOpen(id="details", title=t("uiKitParts", "插槽部件"))}}
    <p>{{.Content}}</p>
{{slot("footer", .Hint)}}
{{yield modalFoot()}}
    <button type="button" class="btn" data-modal-close t="wbActionClose">关闭</button>
{{yield modalClose()}}
```

公共块内部用 `hasSlot(name)` 控制可选容器，用 `yieldSlot(name)` 输出内容。直接调用块时，`slot(name, text)` 紧贴消费它的 `yield` 之前，插入其他块会让插槽被提前取走。只有受信任的本站 HTML 才能传给 `slotRaw(name, html)`。

### 7.2 `classList`：条件 class 拼接

```html
<a class="{{ classList("badge badge-mute", "is-active", .FilterFulfillment == "") }}" href="…">
```

- 三种参数形态可混用：无条件类名 `classList("btn btn-sm")`、条件对 `classList("btn btn-sm", "btn-primary", q.Status == "active")`、映射 `classList(map("is-active", .Active, "is-zero", false))`（`map` 形态的键顺序不保证，其余保序去重）。
- **条件对只认 bool**：`("cls", <bool>)` 的第二个参数必须是 bool——比较结果、`not X`、bool 字段都行。传字符串真值时引擎会把它当**类名**拼进输出：实测 `classList("bt-icon", "bt-icon-shift", .Props.Icon.HoverShift)`（值是 `"4px"`）渲染成 `class="bt-icon bt-icon-shift 4px"`。这类一律保留 `{{ if }}`。
- 二选一（`{{if X}}A{{else}}B{{end}}`）不转：要写成两个互补条件对，可读性反而更差。
- 已落地：`workbench/settings_panel.html` 的 36 处 seg-btn，`admin/order/aftersales.html`(6)、`admin/order/order_pending.html`(5)、`admin/dashboard.html`(3)、`admin/order/orders.html`(2)，以及组件侧 `timeline` / `gallery` / `stepper` / `tabs` / `treemenu` / `pricingtoggle` / `breadcrumb` / `hamburger` / `sidebarcollapse` / `infoboxcarousel` / `button`（部分）。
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
| 检查原生空态角色和徽标配色类 | `public/test/architecture/template_partial_test.go` |
| 写表单唯一方法 + 目标/交换 + 属性登记 | `scripts/check-write-attributes.sh` |
| 检查模板和脚本是否重新引入 HTMX 请求属性、运行时调用或事件监听 | `scripts/check-htmx-api.sh` |
| 控件必须有基座类 | `public/test/architecture/templates/admin_form_base_test.go` |
| 模板结构配平 | `public/test/viewtest/templates/admin_template_integrity_test.go` |
| 片段唯一属主 | `public/test/architecture/templates/props_contract_test.go` / `internal/templates/ui_mount_test.go` |

旧的 `date_filter.html` 与 `form_actions.html` 已移除。日期筛选使用 [`div x-date-range`](../pkg/view/ui/templates/admin/partials/date_range.html)，独立操作条使用 [`div x-form-actions`](../pkg/view/ui/templates/admin/partials/form_shell.html)。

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
- 两个槽位各用一个原生 POST 表单，`action` 取自 `bindURL`，成功后更新本表单的 `data-write-result` 并刷新页面。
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

- 提交走编辑器已有的 JSON 请求通道（与 `/api/page/build` 同一条）。
- 后端 `ContentTemplateService.Create` 只存不解释：绑定、集合循环与节点 id 全部原样落库，新建后可在内容模板页继续编辑。
- 未绑定字段的「一键勾选映射到实体字段」尚未做（当前只保留画布现值），需要时在面板里补一步字段映射预览。

### 9.3 组件分层

- **通用基础组件**：`core.heading` / `core.text` / `core.image` / `core.container` / `core.button` / `core.divider` / `core.collectionLoop` / `core.statcard` / `core.datalist` / `core.barlist` 等，默认模板只用这一层拼结构。
- **原子交互件**（不做字段碎片化拆解）：`core.productSelector` / `core.addToCart` / `core.productSpecs` / `core.cartIcon` / `core.cartSection` / `core.checkoutForm` / `core.orderList` / `core.userForms` / `core.searchResults` / `core.entityComments` / `core.articleToc` / `core.nav` / `core.entityExtraSlot`。
- 已下线：`core.product`、`core.productSummary`、`core.productTabsSection`、`core.articleHeader`、`core.authorBox`、`core.productCard`（复用函数留在 `internal/builder/productkit`）。

## 10. 基础选择与自动筛选组件

[订单筛选](../internal/templates/admin/order/orders.html)中的 `x-field filter` 使用无值标记 `filter`，要求提供 `id` 和 `label`，在 `input`、`select`、`textarea` 外输出 `div.filter-field` 和关联的 `label`。控件保留原生 `name`、值与交互属性。日期区间、工程切换等已有布局只需读屏标签时，加 `sr-only`，此时不会再生成外层容器。若原布局有额外提示或多控件共享标签，保留相应结构。

```html
<input x-field filter id="orders-filter-payment" name="paymentMethod"
       t:label="ordColPayment|支付方式" :value=".Filter.PaymentMethod" class="form-input">
```

**查询参数。** 原始键值交给 `queryURL` 编码。多个地址共用键值时，可用 `queryArgs` 按原顺序一次编码，在各地址后追加独立参数，同名键都会保留。用 `withQuery` 追加绑定层按白名单生成的已编码 `ListQuery`，空查询串会保留原地址。两个函数都会把新增参数放在 URL 片段之前。

```jet
{{args := queryArgs("project", selectedProject, "orderId", o.ID)}}
<button x-if="o.Actions.CanPay" x-drawer-trigger size="wide"
        :src='queryURL("/admin/orders/pay-form", args)' t="owConfirmPay">确认付款</button>
<button x-if="o.Actions.CanCancel" x-drawer-trigger size="wide"
        :src='queryURL("/admin/orders/cancel-form", args)' t="owCancelOrder">取消订单</button>
{{saveURL := withQuery("/admin/inventory/warehouse/update", .ListQuery)}}
```

[售后筛选](../internal/templates/admin/order/aftersales.html)用 `<select multiple name="serviceType">` 提交多个同名值。[请求结构](../internal/module/order/dto/order_page_req.go)的 `ListQuery` 字段用 `listquery:"serviceType[]"` 保留该键的多个非空值。方括号只写在白名单里，例如 `serviceType=gift&serviceType=A%26B` 经 `withQuery` 追加后仍保留两项和原编码。

订单列表将生效筛选参数传给 `queryURL(base, .FilterParams)`，再按入口添加状态、页码和起始日期。参数集合按键排序并转义，后续键值对按传入顺序追加，允许同名键。详情用 `dateFrom` 传起始日期，`from=mine` 表示从我的订单进入。查看全部历史时，详情返回和翻页都要保留 `allDates=1`。

**链接筛选。** [客户流失监控](../internal/templates/admin/user/customer_churn.html)的视角入口可以复制或在新标签页打开。用 `x-filter-links` 声明公共地址、查询参数名、当前值和读屏标签，子链接只写选项值和正文。

```jet
<div x-filter-links name="tab" :value="tab" :url='queryURL("/admin/customers/churn", "project", selectedProject)' t:aria-label="custChurnTabs|监控视角">
    <a value="churn" t="custChnTabChn">流失客户明细</a>
    <a value="failed" t="custChnTabFail">下单失败 / 取消监控</a>
    <a value="abandoned" t="custChnTabAbd">弃购与挽回追踪</a>
</div>
```

公共地址只带要保留的条件，上例保留工程。筛选项 `a` 用 `value` 或 `:value` 声明一个值。Jet 输出带 `href` 的普通链接，对当前项同时设置 `btn-primary` 和 `aria-current="page"`。无需脚本。分类导航组可用 `role="navigation"`，此时空值链接直接使用公共地址。并排的独立链接单独写 `href` 或 `:href`，不能再带 `value`。跨页面导航仍要分别声明路径和权限，可参考[审计页导航](../internal/templates/admin/system/components/audit_tabs.html)。

**表单筛选。** [待处理订单](../internal/templates/admin/order/order_pending.html)使用 `method="get"` 和 `data-auto-filter`。分段单选用 `select x-segmented`，多选用 `select x-multiselect multiple`。在 `select` 上用 `:value` 指定当前值，多选传值列表。手写选项只需给出值和正文。按数据生成选项可用 `:options`。两种写法都要写完整的 `</select>`。

```jet
<select x-segmented name="status" :value=".Status" t:label="odColStatus|状态">
    <option value="" t="invFilterAll">（全部）</option>
    <option value="pending" t="odStatusPending">待处理</option>
    <option value="shipped" t="odStatusShipped">已发包</option>
</select>
<select x-multiselect multiple name="provider" :options=".FilterOptions.Providers" :value="f.ProviderKeys"
        t:label="aiSessColProv|供应商" t:placeholder="aiSessAllProv|全部"></select>
```

原生 `select`、`select x-field`、`select x-field filter` 同样支持父级 `:value`。Jet 根据每项的 `value` 或 `:value` 输出选中状态。选项有额外条件、需要逐项判断时，省略父级 `:value` 并在选项上写 `selected` 或 `:selected`。

```jet
<select x-field filter name="project" id="pending-project" t:label="owProject|站点工程" :value=".SelectedProject">
    <option x-for="p in .Projects" :value="p.ID">{{p.Name}}</option>
</select>
```

Jet 按照 [筛选部件](../pkg/view/ui/templates/admin/partials/filter_controls.html) 把分段选项展开成同名单选按钮，把多选项展开成同名复选框。实际提交沿用控件的 `name` 和选项值。单选用 `select x-field`，搜索框和重置链接分别用 `input x-search` 与 `a x-filter-reset`。

- [单选与多选增强](../pkg/view/ui/src/js/ui/select.ts)读取控件上的搜索设置。[筛选部件](../pkg/view/ui/templates/admin/partials/filter_controls.html)的 `selectFilterOpen` 和 `multiFilterOpen` 支持以下参数。
  - `searchable="auto" | "always" | "none"`（对应 `data-wb-search`），默认 `"auto"`；
  - `threshold="4"`（对应 `data-wb-search-threshold`），选项数量达到阈值时自动显示搜索框（默认 4 项即出搜索，少于 4 项保持简洁）。
- 重复明细行共享大目录时，在同一表单内输出一份 `<datalist id="line-options">`，每行使用 `<select name="sku" data-options-from="line-options">`。占位、服务端预选值和逐行推荐仍是原生 `option`，无需打开即可提交。公共单选控件在展开时合并同值项，优先使用行内选项，收起时保留当前值。仅用于已依赖脚本的增强单选，原生直用及多选仍保留完整选项。
- 脚本回填用 `WBUI.select.setValue(select, value)`，值不在目录内时返回 `false`，不派发变更事件。换目录时整体替换 `datalist` 并重置对应行。跨表单、跨工程不得共用目录。逐行表单抽屉用 `x-drawer-trigger` 加载受保护的片段，简单同类写入可用提交按钮的 `name`、`value` 配合外置表单。
- **筛选栏专用部件与 800ms 防抖**：[filter_controls.html](../pkg/view/ui/templates/admin/partials/filter_controls.html) 提供 `searchField`、`segmentedOpen/Opt/Close`、`selectFilterOpen/Opt/Close`、`multiFilterOpen/Opt/Close`、`filterReset`：
  - 配合 `<form data-auto-filter>` 使用时，行内分段与单选点击即刷新；
  - 多选下拉支持「**停顿 800ms 局部刷新 + 点空白关闭立即合并提交**」（`debounce="800"`）：勾选期间弹层不闪关、多次勾选/连续点 `×` 合并为 1 次局部刷新并用 `AbortController` 中止在途旧请求，关闭弹层时若已通过局部防抖同步则不重复发请求。

### 同一筛选栏中组合整页和局部刷新

[商品概览](../internal/templates/admin/product/product_overview.html)在 `section x-list-filter` 内使用一个带 `id="po-filter"` 和 `data-auto-filter` 的 GET 表单。工程和日期会影响整页指标，放在局部容器外。仅影响排行和维度的字段放在同一个容器内。

```html
<div class="filter-split" data-read-src="/admin/products/overview/split"
     data-read-include="#po-filter" data-read-target="#po-split" data-read-swap="outerHTML">
    <select x-segmented name="dim" :value='dimKey == "attr" ? "" : dimKey' t:label="poDim|维度表现">
        <option value="" t="poDimAttr">属性</option>
        <option value="category" t="poDimCat">分类</option>
        <option value="brand" t="poDimBrand">品牌</option>
        <option value="tag" t="poDimTag">标签</option>
    </select>
</div>
```

`data-read-include` 指向当前表单，局部请求带齐工程、日期等条件。交换成功后才更新整页地址。返回的[片段](../internal/templates/admin/product/components/product_overview_split.html)保留目标 ID，方便连续切换。只需整页筛选时可省略这个容器。

列表筛选卡和移动筛选面板中的 `form[data-auto-filter]` 会启用已选条件摘要。要恢复手动提交，移除该属性并保留提交按钮。`x-search` 独立处理防抖搜索，需要完全手动提交时换成带标签的普通搜索输入框。

分段控件用空值表示默认项，移除已选标签时会选回该项。公共摘要的清空链接沿用表单内的 `<a x-filter-reset :href='queryURL(base, "project", selectedProject)' :active="true"></a>`，需要保留的工程或站点由模板写入重置地址。

### 切换工程时清除依赖条件

在同一张 GET 表单中，切换工程后，原工程的站点、分类等 ID 可能已经失效。用表单字段名成对声明依赖关系。例如[重定向列表](../internal/templates/admin/page/page_redirects.html)使用 `data-auto-filter data-filter-scope="project" data-filter-dependent="siteId"`。多个依赖字段用空格分隔，见[订单概览](../internal/templates/admin/order/components/order_settlement_filter.html)的 `paymentMethod utmSource`。

公共脚本仅在范围值变化时从提交参数中移除这些字段。保留工程内其他筛选条件时，重置地址由模板显式指定。服务端仍逐次校验工程与站点归属。需要在禁用脚本时也独立切换工程的页面，可像[礼品卡](../internal/templates/admin/giftcard/giftcards.html)一样分开两个 GET 表单。

## 11. 设计系统尺寸档位、新增原生控件块与离线展示页

### 11.1 三档控件高度与交互边框令牌

- `pkg/view/ui/assets/css/ui.css` 定义 `--ui-control-h-sm: 28px`、`--ui-control-h-md: 36px`、`--ui-control-h-lg: 42px` 与 `--ui-icon-{sm,md,lg}`（14 / 16 / 20px）。
- 同行对齐使用：紧凑 `btn-sm` / `form-input--sm` / `form-select--compact`（28px），默认 `btn` / `form-input` / `form-select` / `.wb-stepper` / `.wbd-trigger`（36px），大号 `btn-lg` / `form-input--lg` / `form-select--lg`（42px）。增强 `.wbs` 自动通过 `:has(> .form-select--compact|--lg)` 继承高度。
- **历史契约保留**：`.form-select.form-select--sm` 保持 36px 双类规则供顶栏语言切换使用；需要 28px 原生或增强下拉时请使用 `.form-select--compact`。
- 可交互控件边框统一消费 `--sky-c-border-input`（浅色 `#89898e` 3.48:1，暗色 `#85858c` 4.44:1/5.02:1，均 ≥3:1）；`--c-border-strong` 仅用于非交互装饰分隔线。

### 11.2 新增纯原生 Jet 控件块（`pkg/view/ui/templates/ui/`）

以下块不新增 `x-*` 模板语法，直接 `import` + `yield` 使用，无 JS 亦可工作：

- `button.html`：`uiButton(label, variant, size, disabled, ...)`
- `input.html`：`uiInput`、`uiSelectOpen` / `uiSelectClose`
- `radio.html`：`nativeRadio`（对应 `.radio`）
- `switch.html`：`nativeSwitch`（纯 CSS `role="switch"`，保留 `name` / `value` / `FormData`；`optimistic=true` 时挂载 `[data-wb-opt-switch]` 异步状态钩子）
- `separator.html`：`uiSeparator(orientation="horizontal"|"vertical")`
- `spinner.html`：`uiSpinner(size="sm"|"md"|"lg", label="")`（传 `label` 输出 `role="status"`，省略保持 `aria-hidden`；减动效模式静止虚环）

### 11.3 四个微交互场景与弹层加固

- **拆分按钮**（`split_button.html` / `split_button.ts`）：新增 `showToggle=true`、`disabled=false` 与 `splitButtonLink`；无可用菜单项时自动隐藏空箭头并标 `data-split-single="1"`，键盘漫游跳过禁用项，`Tab` 关闭非模态菜单，链接点击不抢焦点。
- **数值精调与复位**（`scrub.ts` / `vernier.ts` / `reset_dot.ts`）：`pointercancel` / `lostpointercapture` / `Escape` 恢复拖动前初值且不派发 `change`（`WBUI.dispose` 保留当前值）；`reset_dot` 迁移 `WBUI.mount`，支持 `data-reset-for` / `data-reset-default` 声明式绑定默认值。
- **表格跨行勾选与树表隐藏**（`swipe_check.ts` / `check_count.ts`）：跳过 `pointerType === 'touch'` 避免手机滚屏误选；排除 `disabled` 与 `tr[hidden]` 行；支持外部 `form` 关联的批量表单与 `data-check-all[form]`。
- **乐观状态开关与保险盖**（`guarded_switch.ts`）：增加单调 `seq` 乱序响应丢弃、`aria-busy="true"` 与 220ms 延迟转圈、`wbui:switch-cancel` 事件及定时器清理；保护盖按 `Escape` 合盖并恢复焦点。保护盖与动画不可替代服务端鉴权或危险操作二次确认。
- **弹层叠层**：`modal.ts` 对无 `id` 弹窗生成唯一层 ID；`confirm.ts` 入/出 `WBUI.layer` 并恢复焦点；`drawer.ts` 在打开脏改确认框前重新压栈以保证取消确认后 `Esc` 仍可关闭抽屉；`primitives.ts` 补齐断链裁剪与 `popover` 滚动/resize 清理。

### 11.4 独立离线组件展示页与回归测试

```bash
go run ./cmd/ui-showcase
# 默认仅监听回环：http://127.0.0.1:18080/
node --test pkg/view/ui/assets/js/ui/design-system-browser.test.cjs
```

对照表与验收报告见 [docs/ui-design-system/](ui-design-system/report.md)（[shadcn-66-audit.tsv](ui-design-system/shadcn-66-audit.tsv)、[extra-gowp-controls.tsv](ui-design-system/extra-gowp-controls.tsv)、[dawnui-audit.tsv](ui-design-system/dawnui-audit.tsv)）。

### 11.5 `x-action` 四类行操作模式（二期 A0 公共层增强）

`pkg/view/ui/templates/admin/partials/resource.html`、`pkg/view/jet/sugar_components.go`、`pkg/view/jet/resource_directives.go` 与 `request.ts` / `native-form.ts` 现已统一支持四类声明式行操作（`hidden`、`host-status`、`danger`、`dirty-guard`、`feedback`）：

```jet
{* 1. 普通内联（默认 1 个 result + 1 个 status） *}
<form x-action method="post" action="/admin/knowledge/documents/delete" t:confirm="kbDeleteConfirm|确认删除？" reload>
    <input type="hidden" name="project" :value="sel">
    <input type="hidden" name="document_id" :value="d.ID">
    <button type="submit" class="btn btn-sm btn-ghost" t="kbDelete">删除</button>
</form>

{* 2. 外置隐藏（要求 id，省略内部 status，错误走 [data-write-host] 或 toast） *}
<form x-action method="post" :id='sprintf("bot-del-%s", b.ID)' action="/api/imbot/bot/delete" hidden reload>
    <input type="hidden" name="id" :value="b.ID">
</form>

{* 3. 外置共享宿主（外部 target + host-status，省略内部 result/status，避免截走宿主错误） *}
<form x-action method="post" :id='sprintf("seg-del-%s", sg.ID)' action="/admin/mail/segment/delete"
      target="#seg-write-result" host-status dirty-guard t:confirm="mailSegDelAsk|删除该分群？" reload>
    <input type="hidden" name="id" :value="sg.ID">
</form>

{* 4. 危险确认（danger 必须配合 confirm 或 t:confirm） *}
<form x-action method="post" :id='sprintf("reason-del-%s", r.ID)' action="/admin/inventory/reason/delete"
      hidden t:confirm="invWhyDelAsk|删除该变动原因？" danger reload>
    <input type="hidden" name="projectId" :value="selectedProject">
    <input type="hidden" name="id" :value="r.ID">
</form>
```

- 编译期校验：`hidden` 必须配合 `id`/`:id` 且禁止 `feedback="inline"` 或 `label`/`icon-name`/`params`/`class`；`hidden` 与 `host-status` 仅接受静态布尔值；`danger` 必须配合非空 `confirm`/`t:confirm`；`feedback` 仅接受静态 `toast`/`inline`/`silent`（模板按互斥分支输出有限静态值，无需门禁文件名豁免）；禁止在开标签或直属正文节点（含动态分支）手写 `data-write-status` / `data-write-result`（独立 `[data-write-host]` 嵌套容器与外部结果区保留）；同时禁止在开标签重复写 `data-write-target` / `data-write-swap` / `data-write-reload` / `data-write-feedback` / `data-confirm-danger` / `data-dirty-guard`。
- 运行期归属与安全兜底：`request.ts` 使用私有 `statusOf(owner)`，`native-form.ts` 使用私有 `statusBoxOf(form)`（保持 `WBUI.writeBase` 键集合契约不变），两者均跳过 `.hidden-form` 与隐藏祖先节点；同一宿主有多个候选状态区时不猜测归属而回退 `toast` 一次；共享反馈区通过独立 `statusGenerations` 分代保护，旧请求晚到（失败、成功或异步网络失败）或换宿主重挂不得覆盖/清空新提示、误滚动或抢焦点，同时不吞掉自身 `target` 内容交换。当 `errorBox === target` 时成功交换不再清空/隐藏新写入的 HTML。动态 `:confirm` 运行期为空/空白/缺失或手写仅 `data-confirm-danger` 时，`resource.html`（`uiDangerAsk`）与 `confirm.ts` 均强制弹出危险确认，绝不静默放行。
- 回归测试：`pkg/view/jet`（`TestResourceActionA0ScenariosAndDiagnostics`、`TestResourceActionBodyDuplicateHooksDiagnostic`、`TestResourceActionDangerConfirmDynamicFallback`）、`internal/templates`（`-tags uitest -run '^TestXAction(A0Candidate|DangerConfirmSafety|SharedHostFeedbackRace|SixSampleParity)Browser$'`）、`pkg/builder`（`-tags uitest -run '^TestSiteThemeIsolationAndOfflineArtifactBrowser$'`）。二期三张工作表与对照报告见 [docs/ui-design-system-ii/](ui-design-system-ii/)。

### 11.6 三期六组成熟组件能力与真实业务试点

三期交付台账见 [docs/ui-design-system-iii/](ui-design-system-iii/)（`研究对照.tsv`、`组件与微交互.tsv`、`六组能力验收.tsv`、`回归与性能.tsv`）：

- **A 高级表格**（`/admin/products`、`/admin/inventory/warehouses`、`/admin/menus`）：使用稳定非文案 `data-col-key`（忽略旧版数字位置索引）；提供指针/键盘列宽调整（`ArrowLeft/Right`、`Shift` 加速、`Home/Enter`/双击复位、`Escape`/取消恢复）与 `comfortable/compact` 密度切换及一键复位；存储不可用时回退本页内存；提供已用筛选条件摘要与单项移除（保留 `project`/`site` 范围）。
- **B 长表单纠错与动态行**（`/admin/products/edit`、`/admin/orders/new`）：`request.ts` 从 422 Action JSON 渲染可点击错误摘要，自动展开非权限 `<details>` 与 `[role="tabpanel"]` 并聚焦首错（`data-authz-hidden`/`data-permission-hidden` 严禁展开），支持动态行索引错误键与逐字段清除，有可见错误区时不重复弹 toast；`order_lines.ts` 支持上下重排与删除清错。
- **C 资源选择与搜索**（`select.ts`、`mediafield.ts`）：补齐 IME 组合输入保护、`AbortController` 取消过期请求、加载失败重试按钮、多选清空与取消焦点恢复；`ui.css` 为 `[data-closing]` 退出层增加 `pointer-events: none` 防止拦截紧随其后的点击。
- **D 工具栏与命令入口**（`/admin/products/edit`）：`priority_toolbar.ts` 接入真实业务页，补齐方向键漫游、禁用项跳过、激活点透传与 `Esc` 焦点恢复，并提供仅搜索当前工具栏动作的快捷命令入口（`[data-wb-cmd-trigger]` / `Ctrl+K`，保护 IME，不劫持 `Ctrl+F`）。
- **E 画布精调与复位**（`pkg/builder/editor`）：`spacingControl` 接入 `WBUI.scrub` 并区分 `zero`/`inherited`/`override`，四向联动与设备覆盖复位各自合并为 1 条语义历史；`colorControl` 仅在 `final=true` 提交历史并新增一键复位圆点。
- **F 主题设置与隔离预览**（`/admin/themes/settings`）：新增仅写入 `[data-theme-preview-scope]` 的实时样例预览卡（安全值过滤，不污染后台外壳）、继承/覆盖标识、单项复位与「放弃未保存变更」。


### 11.7 媒体上传队列

[媒体上传页](../internal/templates/admin/media/media_upload.html) 负责上传地址、分类和限制事实。其他业务页面通过媒体库选取资源。离线展示页只访问模拟接口。

- [队列模板](../pkg/view/ui/templates/ui/upload_queue.html) 提供原生文件输入、拖拽区域、状态列表和操作按钮。模板参数 `maxBytes` 使用字节数，`accept` 用于浏览器选择提示，服务端仍会验证文件。
- 媒体页使用 `serial=true`、`retry=false`、`requireId=true`。选取或拖入文件时记录同一队列内带有 `data-uq-field-value` 的具名字段。更改分类只影响之后选取的文件，未分类不发送 `category_id`。
- [上传脚本](../pkg/view/ui/src/js/ui/upload_queue.ts) 按需加载。成功条目的 `wb:upload:settled` 事件在 `detail.data` 中提供回执对象。取消只中止浏览器请求，不能保证服务器已经回滚。
- [浏览器测试](../internal/templates/static/js/media-admin-upload.test.cjs) 使用真实 Jet 页面与模拟 HTTP 回执。[隔离库测试](../public/test/media/feature/media_queue_test.go) 验证真实文件、分类、CSRF 和撤权后的数据状态。

## 附：x-* 指令收缩记录（2026-12，80 → 53 → 42 → 38）

按 [HTML 编辑器数据](html-custom-data.json) 中各标签属性和全局属性的 `x-*` 名称去重，首轮从 80 个减至 53 个。排除授权指令 `x-can` 和 `x-resource` 后，原统计口径为 78 → 51。首轮删除 25 个指令、合并 2 个。公共块继续由模板通过 `import` 和 `yield` 复用。

### 删除（25 个）

| 指令 | 去向 |
|---|---|
| `x-aspect-lock` `x-dismiss-chip` `x-forecast-band` `x-hold-btn` `x-inline-edit` `x-private-val` `x-push-range` `x-reset-dot` `x-select` `x-split-btn` `x-token-search` | 未在实际页面模板中调用，从注册表删除 |
| `x-stepper` `x-vernier` `x-guarded-switch` | [展示页](../cmd/ui-showcase/templates/demos/)分别调用 `numberStepper`、`vernierRange`、`guardedSwitch`，保留算式求值、游标精调和防误触保护盖 |
| `x-bind` | 工程简介使用 [nativeTextarea](../pkg/view/ui/templates/ui/textarea.html)，保留首行换行保护 |
| `x-time-range` | 折扣规则调用 [timeRange](../pkg/view/ui/templates/admin/partials/time_range.html) 显示起止时间 |
| `x-dot-bars` | `import "/ui/dot_bars.html"` + `yield dotBarsOpen/Close` |
| `x-budget-gauge` | `import "/ui/budget_gauge.html"` + `yield budgetGauge` |
| `x-count-ring` | `import "/ui/count_ring.html"` + `yield countRing` |
| `x-spending-donut` | `import "/ui/spending_donut.html"` + `yield spendingDonutOpen/Close` |
| `x-scan-ring` | `import "/ui/scan_ring.html"` + `yield scanRing` |
| `x-selection-count` | `import "/admin/partials/badge_shell.html"` + `yield badgeSelectionCount` |
| `x-thumb` | `import "/admin/partials/table_thumb.html"` + `yield tableThumb` |
| `x-options` / `x-choice` | 导航编辑复用 [nativeSelect 和 selectOption](../pkg/view/ui/templates/ui/select.html)，按 `current` 选中当前项 |

### 合并（2 个）

| 原指令 | 合并到 |
|---|---|
| `x-row-check-for` | `x-row-check`（新增 `form` 参数） |
| `x-data-cell` | `x-data-item`（双形态：叶子 `value` 或容器正文） |

### 同期写法统一

- 静态属性取词统一用 `t:attr="key|兜底"`，包括 `data-*` 词条与组件参数。需要具名插值、动态 key 或按条件选择不同译文时保留表达式。[旧写法门禁](../public/test/architecture/template_legacy_migration_gate_test.go)覆盖应用模板、公共 UI、编辑器、构建器组件与展示页。
- 远程抽屉触发器统一 `x-drawer-trigger`（订单支付、取消、地址、备注已按各自的写入权限拆分抽屉入口）；本地 `<template>` 抽屉保留 `data-drawer-open="#id"`。

### 第二轮（53 → 42）

按包含 `x-can`、`x-resource` 的同一口径，移除 9 个指令，另将 2 个字段指令并入 `x-field`。

| 退役名称 | 现行写法 |
|---|---|
| `x-card` | `card_shell.html` 的 `cardOpen`、`cardClose` |
| `x-modal` | `modal_shell.html` 的 `modalOpen`、`modalFoot`、`modalClose` |
| `x-dropdown`、`x-dropdown-link`、`x-dropdown-item`、`x-dropdown-separator` | `dropdown_menu_shell.html` 中的菜单起止块、链接、按钮和分隔线 |
| `x-popover`、`x-skeleton` | `popoverOpen`、`popoverClose` 和 `skeletonCard` |
| `x-stat-grid` | 原生 `div.stat-grid`，按需追加三列或六列类，保留 `x-stat` |
| `x-filter-field`、`x-checkbox-field` | `x-field filter` 和 `<input x-field type="checkbox">` |

### 第三轮（42 → 38）

退役 `x-badge`、`x-empty`、`x-data-list`、`x-bulk-btn`。原生写法及保留行为见[逐项审查](jet-directives.md)。
