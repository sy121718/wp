# 后台独立按需组件与只读列表无操作列改造任务书（给执行模型分批落地）

> **权威规则**：所有改动必须严格遵守根目录 [AGENTS.md](../AGENTS.md)、[internal/templates/CLAUDE.md](../internal/templates/CLAUDE.md) 与 [docs/ui-components.md](ui-components.md)。本文档不另造规则，仅作排期拆解、样板对齐、文件清单与批次验收口径。

---

## 一、背景与目标

当前项目已完成后台「独立、按权限隔离、按需懒加载」组件的基础设施建设：
1. **后端片段渲染瘦身**：[internal/middleware/adminctx/context.go](../internal/middleware/adminctx/context.go) 在 `.Fragment()` 路由跳过 `BuildAuthorizedTree`；[pkg/view/admin_page.go](../pkg/view/admin_page.go) 提供 `PrepareFragment` / `CanAccess`，`RenderFragment` 与 Fragment 协议的 `PrepareResult` 不再构造整页侧栏树、命令面板与当前用户壳事实，同时保留 `t`、`csrf_token`、`PermSet`、`Buttons` 与每请求独立闭包 `canAccess`。
2. **前端 HTMX 4 懒加载闭环**：[pkg/view/ui/src/js/ui/wp-htmx.ts](../pkg/view/ui/src/js/ui/wp-htmx.ts) 补齐 `[data-widget]` GET 加载/4xx/5xx/网络失败内联错误展示、`[data-widget-retry]` 重试（触发 `wb:widget-retry`），并修复 `hx-swap="outerHTML"` 后 `wb:content-ready` 事件的触发目标，使懒加载换入的图表与重型 JS 控件自动激活。
3. **声明式外壳**：[pkg/view/ui/templates/admin/partials/widget_shell.html](../pkg/view/ui/templates/admin/partials/widget_shell.html) 与 `<x-widget>` 语法糖（[pkg/view/engine/tag_sugar.go](../pkg/view/engine/tag_sugar.go)）默认按 `src`（或显式 `authz`）路径实时走内存 Casbin 判定是否渲染占位壳，不绑定易被修改的权限 `code`。

在此基础上，本任务书分 4 个 Phase 将全仓后台页面统一改造完成：
- **Phase 0**：扩展 `canAccess(rawURL, method ...string)` 支持可选 HTTP 方法（默认 `GET`），使列表页写操作按钮、多选列与操作列也能直接按真实 `(接口路径, 方法)` 走内存 Casbin 判定，彻底摆脱对易变权限 `code` 或菜单按钮码的依赖。
- **Phase 1**：将仓内既有的手写 `hx-trigger="load"` 异步片段收口为声明式 `<x-widget>`。
- **Phase 2**：将全仓 **65 个**含操作列（`.col-actions`）或勾选列的后台列表/表格模板统一升级为 **「只读角色不出现操作列、不出现多选列与批量条、同步准确计算空态行 `colspan`」**（注：`product_rating_panel.html` 已条件化，共 66 个清单文件）。
- **Phase 3**：将概览页/详情页底部重型、跨模块且非首屏核心的次要区块按需拆分为独立 `<x-widget trigger="intersect once" />`。

---

## 二、给执行模型（DeepSeek）的硬红线（违反即判不合格）

1. **零内联样式**：绝对禁止 `style="..."`、`<style>`、`setAttribute('style', ...)`（门禁 `TestControlPlaneHasNoInlineStyle` 硬拦截）。
2. **仅用 HTMX 4 原生语法**：禁止出现 HTMX 2 属性/事件（如 `hx-disabled-elt`、`htmx:afterSwap`）；`data-write-status` 必须写成裸属性。
3. **禁止在 `<x-widget>` 使用已退役的 `perm="..."`**：必须省略（默认校验 `src` 去查询串后的路径）或使用 `authz="/api/..."`。
4. **严禁猜测权限路径与 HTTP 方法**：每一次 `canAccess(path, "POST")` 或 `authz="..."`，**必须**先在对应模块的 `internal/module/<mod>/inbound/http/*_router.go` 核对路由上真实挂载的 `CasbinMiddleware` / `CasbinMiddlewareForPath` / `PageAuthz` 对象与方法（`GET` 或 `POST` 等），写错会导致拥有权限的用户也看不到按钮或卡片。
5. **严禁「拆半截」或把首屏核心改成异步**：
   - 严禁把「操作列」「表头」「分页条」单独拆成 `<x-widget>`；
   - 严禁把页面首屏核心 KPI 卡或列表主体改成 `hx-trigger="load"`（会导致明显 CLS 布局抖动）。
6. **区分「查看详情」与「写操作」**：如果原本 `<td class="col-actions">` 里包含**只读用户也有权访问的「查看/详情」链接**：
   - 要么将该读链接的路由加入 `canViewDetail := canAccess("/admin/.../detail")` 并计入 `hasActions`（保证只读用户依然进得去详情页）；
   - 要么按照列表常规写法把标题列做成 `<a class="row-title-link" href="...">`，再在无写权限时隐藏整列 `col-actions`（**绝不能**把只读用户唯一能点进去看详情的入口一并隐藏）。
7. **不改无关文件、严格按 Batch 推进**：
   - 每次对话**只执行用户指定的 1 个 Batch**；
   - 遇到已知与本任务无关的存量失败测试，不许越界修改其他模块代码；
   - 完成后跑通本批全部验收命令，更新本文档中对应清单项为 `[x]`，并列出改动文件与真实测试输出。

---

## 三、标准代码样板（直接对照抄写）

### 样板 0：Phase 0 —— `canAccess` 支持可选 HTTP 方法

1. 在 [pkg/view/admin_page.go](../pkg/view/admin_page.go) 更新 `AdminPort.CanAccess`、`CanAccess` 与 `PrepareFragment`：

```go
// AdminPort 字段：
// CanAccess 返回当前请求用户是否对指定 (path, method) 具备权限；未装配时 fail-closed 返回 false。
CanAccess func(c *web.Ctx, path, method string) bool

// CanAccess 判定当前请求用户是否可访问站内指定路径；method 可省略（默认 GET），支持 GET/POST/PUT/PATCH/DELETE。
func CanAccess(c *web.Ctx, rawURL string, method ...string) bool {
	raw := strings.Trim(rawURL, " ")
	if raw == "" {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return false
	}
	act := http.MethodGet
	if len(method) > 0 && strings.TrimSpace(method[0]) != "" {
		act = strings.ToUpper(strings.TrimSpace(method[0]))
	}
	switch act {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	if c == nil || adminPort.CanAccess == nil {
		return false
	}
	return adminPort.CanAccess(c, u.Path, act)
}

// PrepareFragment 内注入的每请求闭包（兼容只传 1 个参数 canAccess(url) 与 2 个参数 canAccess(url, "POST")）：
if _, ok := data["canAccess"]; !ok {
	data["canAccess"] = func(rawURL string, method ...string) bool { return CanAccess(c, rawURL, method...) }
}
```

> 注意同步核对 [pkg/view/admin_prepare_view_test.go](../pkg/view/admin_prepare_view_test.go) 与 [internal/routers/view_ports.go](../internal/routers/view_ports.go#L43-L50)：
> ```go
> CanAccess: func(c *web.Ctx, path, method string) bool {
>     uid := mw.GetUserID(c)
>     if uid <= 0 {
>         return false
>     }
>     ok, err := mw.EnforceForUser(uid, path, method)
>     return err == nil && ok
> },
> ```
> 以及全仓仅用于测试的 `canAccess` 签名（[shell_parts_test.go](../internal/templates/shell_parts_test.go) 里的 test helper 如写 `func(string) bool`，记得改为 `func(string, ...string) bool` 以保证与 Jet 调用或扩展用例一致）。

---

### 样板 1：既有 `hx-trigger="load"` 收口为 `<x-widget>`

**改造前（手写占坑、无骨架、无错误隔离与重试）**：
```html
{{if selectedProject}}
<section class="card card-body" hx-get="/admin/traffic/index/crawl/evidence?project={{selectedProject}}"
         hx-trigger="load" hx-target="this" hx-swap="innerHTML">
    <p class="form-hint">…</p>
</section>
{{end}}
```

**改造后**：
```jet
<x-widget x-if='selectedProject != ""'
          :src='queryURL("/admin/traffic/index/crawl/evidence", "project", selectedProject)'
          authz="/api/analytics/summary"
          lines="3" />
```

**后端片段路由与模板自查要求**：
1. 路由必须显式声明 `.Fragment()`（例如 `pages.Group("").Fragment().GET(...)`），且挂了 `mw.CasbinMiddlewareForPath(...)` 或 `mw.PageAuthz(...)`；
2. 控制器统一用 `view.RenderFragment(c, tpl, data)`（或返回 `c.Fragment(tpl, data), nil`）；
3. **关键对齐检查**：`<x-widget>` 默认使用 `hx-swap="outerHTML"`，请核对被拉取的片段模板根节点是否自带 `<section class="card card-body">...</section>` 卡片外壳！如果目标片段原本只配合 `hx-swap="innerHTML"` 写的、根部没有 `.card` 外壳，有两种选型（二选一，不可弄混）：
   - 方案 A：给该片段模板包一层 `<section class="card card-body">...</section>`（**仅当**没有其他页面以 `innerHTML` 方式套用同一卡片壳时）；
   - 方案 B：或直接在 `<x-widget>` 保留 `class="card card-body"` 且传 `swap="innerHTML"`（确保已换入的卡片样式与原本完全一致，不丢边框和内边距）。

---

### 样板 2：列表/表格只读无操作列（两类模板对照）

先核对路由里对应的真实权限路径，推荐在列表模板顶部声明语义变量（既可使用 `isset(canAccess)` 走 `(path, method)`，也可在对应按钮确为菜单按钮授权时结合 `.Buttons`）：

```jet
{{canCheck := isset(canAccess)}}
{{canEdit := canCheck && canAccess("/admin/xxx/edit", "GET")}}       {* 示例：按真实路由核对 *}
{{canDelete := canCheck && canAccess("/api/xxx/delete", "POST")}}   {* 示例：按真实路由核对 *}
{{canBulk := canDelete}}
{{hasActions := canEdit || canDelete}}
```
> **注意**：在单元测试（`internal/templates/*_test.go`）只传 `.Buttons` 而未传入 `canAccess` 时，请评估该模板既有测试的断言依赖！
> - 若该模板及其既有单测已经用 `isset(.Buttons["..."])` 控制按钮显隐（全仓 66 个中有 34 个如此），可**直接沿用/补齐同口径**（例如 `canCreate := isset(.Buttons["..."])`、`canUpdate := isset(.Buttons["..."])`、`canDelete := isset(.Buttons["..."])`），重点是把 `hasActions` 和 `canBulk` 正确收敛上去、同时藏掉 `col-actions` 和 `col-check` 整列！
> - 对目前 `btns=0`（完全没有做过权限按钮判断）的列表页，或者需要精准按路由放行写按钮时，优先使用 `isset(canAccess) && canAccess("/api/...", "POST")`（并在对应模板单测中覆盖有/无 `canAccess` 两种渲染）。
> - **永远先读对应 `*_router.go` 与 `internal/templates/*` 既有测试再改，不破坏已有测试契约！**

#### 类型 A：原生 `<table>` 列表样板

```jet
{* 操作列开关与多选开关 *}
{{hasActions := canEdit || canDelete}}
{{canBulk := canDelete}}
{{emptyCols := 5 + (canBulk ? 1 : 0) + (hasActions ? 1 : 0)}}

{{if canBulk}}
<x-bulk-bar ...>...</x-bulk-bar>
{{end}}

<div class="table-wrap table-scroll" tabindex="0">
<table class="data-table data-table-wide"{{if canBulk}} data-selectable{{end}}>
    <thead><tr>
        {{if canBulk}}<th class="col-check"><input type="checkbox" data-check-all aria-label="{{ t("uiSelectAllRows", "全选") }}"></th>{{end}}
        <th>列 1</th>
        <th>列 2</th>
        <th>列 3</th>
        <th>列 4</th>
        <th>列 5</th>
        {{if hasActions}}<th class="col-actions">{{ t("uiColActions", "操作") }}</th>{{end}}
    </tr></thead>
    <tbody>
    {{if len(.Rows) == 0}}
        <tr><td colspan="{{emptyCols}}" class="cell-wrap">{{include "../partials/empty_state.html" map("title", t("emptyKey", "暂无数据"))}}</td></tr>
    {{else}}
    {{range _, r := .Rows}}
        <tr>
            {{if canBulk}}<td class="col-check"><input type="checkbox" name="ids" value="{{r.ID}}" data-check-item aria-label="{{ t("uiSelectListRow", "选择该行") }}"></td>{{end}}
            <td>{{r.Col1}}</td>
            ...
            {{if hasActions}}
            <td class="col-actions">
                {{if canEdit}}...{{end}}
                {{if canDelete}}...{{end}}
            </td>
            {{end}}
        </tr>
    {{end}}
    {{end}}
    </tbody>
</table>
</div>
```

#### 类型 B：`table_shell.html` 样板（`yield tableOpen` / `tableRowCheck` / `tableEmptyRow`）

> 提醒：`tableEmptyOpen` / `tableEmptyRow` 的 `cols` 参数传的是**业务列数（不含 `col-check` 勾选列，但必须把当前显示的 `col-actions` 算进去）**；`selectable=canBulk` 会在勾选列显示时自动 `cols + 1`！

```jet
{{import "../partials/table_shell.html"}}
{{hasActions := canEdit || canDelete}}
{{canBulk := canDelete}}
{{dataCols := 4 + (hasActions ? 1 : 0)}}

{{yield tableOpen(cls="data-table data-table-wide", selectable=canBulk)}}
    <th>列 1</th>
    <th>列 2</th>
    <th>列 3</th>
    <th>列 4</th>
    {{if hasActions}}<th class="col-actions">{{ t("uiColActions", "操作") }}</th>{{end}}
{{yield tableHeadClose()}}
{{if len(.Rows) == 0}}
    {{yield tableEmptyRow(cols=dataCols, title=t("emptyKey", "暂无数据"), selectable=canBulk)}}
{{else}}
    {{range _, r := .Rows}}
    <tr>
        {{yield tableRowCheck(value=r.ID, selectable=canBulk)}}
        <td>{{r.Col1}}</td>
        ...
        {{if hasActions}}
        <td class="col-actions">
            ...
        </td>
        {{end}}
    </tr>
    {{end}}
{{end}}
{{yield tableClose()}}
```

---

## 四、分阶段与分批任务清单

> **注意**：`internal/templates/admin/product/components/product_rating_panel.html` 已做好条件隐藏 `{{if canDelete}}<th class="col-actions">...</th>{{end}}`，可直接作为参考样本，不计入待改造清单。

### Phase 0：底座 `canAccess` 扩展可选 HTTP 方法（必先完成）

- [ ] **Batch 0**
  - `pkg/view/admin_page.go`：`AdminPort.CanAccess` 与 `CanAccess` 增加可选 `method ...string` 参数（默认 `GET`，白名单 `GET/POST/PUT/PATCH/DELETE`）
  - `internal/routers/view_ports.go`：接线调用 `mw.EnforceForUser(uid, path, method)`
  - `pkg/view/admin_prepare_view_test.go`：补充测试覆盖 `canAccess(url)` 与 `canAccess(url, "POST")` 及非法方法拦截

---

### Phase 1：收口既有的手写 `hx-trigger="load"` 异步区块

- [ ] **Batch 1**：共 3 个模板（4 处替换）
  - [ ] `internal/templates/admin/analytics/seo.html`（L89：`/admin/traffic/index/crawl/evidence`，路由 `readAuth` 为 `/api/analytics/summary`）
  - [ ] `internal/templates/admin/project/settings.html`（L292：`/admin/system/traffic-bindings`，路由权限 `/api/sysconfig/get`）
  - [ ] `internal/templates/admin/traffic/indexing.html`（L49：`/admin/traffic/index/sitemap` 与 L59：`/admin/traffic/index/crawl`，路由 `readAuth` 为 `/api/analytics/summary`）
  - **显式排除（不改造）**：
    - `internal/templates/admin/l10n/translations.html:110`（带 `every 2s` 的 AI 进度轮询区，属于实时任务进度追踪）；
    - `internal/templates/admin/product/components/product_seo_form.html:18`（POST 自动算分表单，不是独立只读业务卡）。

---

### Phase 2：全仓 65 个列表/表格模板「只读无操作列 + 无多选列」改造

#### Batch 2A：系统管理模块（6 个）
- [ ] `internal/templates/admin/system/administrators.html`
- [ ] `internal/templates/admin/system/roles.html`
- [ ] `internal/templates/admin/system/menus.html`
- [ ] `internal/templates/admin/system/permissions.html`
- [ ] `internal/templates/admin/system/datarules.html`
- [ ] `internal/templates/admin/system/fx_settings.html`

#### Batch 2B：商品与目录域（8 个）
- [ ] `internal/templates/admin/product/products.html`
- [ ] `internal/templates/admin/product/product_categories.html`
- [ ] `internal/templates/admin/product/product_brands.html`
- [ ] `internal/templates/admin/product/product_tags.html`
- [ ] `internal/templates/admin/product/product_attributes.html`
- [ ] `internal/templates/admin/product/product_detail.html`
- [ ] `internal/templates/admin/product/product_edit.html`
- [ ] `internal/templates/admin/product/product_publish_records.html`

#### Batch 2C：订单与购物车域（7 个）
- [ ] `internal/templates/admin/order/orders.html`
- [ ] `internal/templates/admin/order/returns.html`
- [ ] `internal/templates/admin/order/coupons.html`
- [ ] `internal/templates/admin/order/discounts.html`
- [ ] `internal/templates/admin/order/order_carriers.html`
- [ ] `internal/templates/admin/order/order_new.html`
- [ ] `internal/templates/admin/cart/abandoned_carts.html`

#### Batch 2D：库存与采购域（9 个）
- [ ] `internal/templates/admin/inventory/inventory_warehouses.html`
- [ ] `internal/templates/admin/inventory/inventory_stock_skus.html`
- [ ] `internal/templates/admin/inventory/inventory_reasons.html`
- [ ] `internal/templates/admin/inventory/inventory_transfers.html`
- [ ] `internal/templates/admin/inventory/inventory_outbound.html`
- [ ] `internal/templates/admin/inventory/inventory_return_inbound.html`
- [ ] `internal/templates/admin/purchase/purchases.html`
- [ ] `internal/templates/admin/purchase/sources.html`
- [ ] `internal/templates/admin/overview/purchase_overview.html`

#### Batch 2E：页面、内容、导航、全局块与模板（12 个）
- [ ] `internal/templates/admin/page/pages.html`
- [ ] `internal/templates/admin/page/pages_stale.html`
- [ ] `internal/templates/admin/page/page_redirects.html`
- [ ] `internal/templates/admin/page/page_translation_misses.html`
- [ ] `internal/templates/admin/page/form_inbox.html`
- [ ] `internal/templates/admin/content/articles.html`
- [ ] `internal/templates/admin/content/article_categories.html`
- [ ] `internal/templates/admin/navigation/navigations.html`
- [ ] `internal/templates/admin/block/blocks.html`
- [ ] `internal/templates/admin/contenttemplate/content_templates.html`
- [ ] `internal/templates/admin/partials/alert_table.html`
- [ ] `internal/templates/admin/partials/stale_pages_drawer.html`

#### Batch 2F：邮件营销域（7 个）
- [ ] `internal/templates/admin/mail/mail.html`
- [ ] `internal/templates/admin/mail/mail_templates.html`
- [ ] `internal/templates/admin/mail/mail_contacts.html`
- [ ] `internal/templates/admin/mail/mail_segments.html`
- [ ] `internal/templates/admin/mail/mail_campaigns.html`
- [ ] `internal/templates/admin/mail/mail_automation.html`
- [ ] `internal/templates/admin/mail/mail_automation_runs.html`

#### Batch 2G：客户、会员、评论、媒体、主数据与主题（7 个）
- [ ] `internal/templates/admin/user/customers.html`
- [ ] `internal/templates/admin/membership/membership.html`
- [ ] `internal/templates/admin/membership/membership_assignments.html`
- [ ] `internal/templates/admin/comment/comments.html`
- [ ] `internal/templates/admin/media/media.html`
- [ ] `internal/templates/admin/masterdata/masterdata_changes.html`
- [ ] `internal/templates/admin/project/theme.html`

#### Batch 2H：AI、知识库、支付与流量域（9 个）
- [ ] `internal/templates/admin/ai/review.html`
- [ ] `internal/templates/admin/ai/skills.html`
- [ ] `internal/templates/admin/ai/tasks.html`
- [ ] `internal/templates/admin/knowledge/index.html`
- [ ] `internal/templates/admin/knowledge/vectors.html`
- [ ] `internal/templates/admin/payment/transactions.html`
- [ ] `internal/templates/admin/payment/webhooks.html`
- [ ] `internal/templates/admin/traffic/reports.html`
- [ ] `internal/templates/admin/traffic/components/crawl.html`

---

### Phase 3：概览页与详情页底部次要区块独立化（按需懒加载 `<x-widget trigger="intersect once" />`）

> **拆解原则**：只拆分**位于首屏下方（滚动后才进入视口）**的重查询卡片或**跨模块附挂面板**，首屏 KPI 卡片与核心趋势图维持服务端同步直出。拆出的每一个后端接口必须在路由上声明 `.Fragment()` + `mw.PageAuthz(...)`。

- [ ] **Batch 3A：概览页底部次要卡片按需拆出（先逐页评估再拆，避免冗余接口）**
  - [ ] `internal/templates/admin/dashboard.html`（底部跨模块非首屏卡片/榜单，如待办提醒或最近动态明细）
  - [ ] `internal/templates/admin/product/product_overview.html`（底部维度分析/排行卡片，如支持时间筛选用 `include` 联动）
  - [ ] `internal/templates/admin/order/order_overview.html`
  - [ ] `internal/templates/admin/user/customer_overview.html`
  - [ ] `internal/templates/admin/overview/warehouse_overview.html`
  - [ ] `internal/templates/admin/ai/overview.html`

- [ ] **Batch 3B：重型详情页次要关联面板按需拆出**
  - [ ] 检查 `product/product_detail.html`、`user/customer_detail.html`、`purchase/purchase_detail.html` 等详情页底部的关联记录区（仅把原本随页面重查询的底部次要面板抽成 `.Fragment()` + `<x-widget trigger="intersect once" />`）。

---

## 五、每批必跑验收命令与无关存量说明

### 每批完成后必须执行的检查

```bash
# 1. 编译检查（若改动了 Go 路由/控制器/pkg）
go build ./cmd ./internal/routers/...

# 2. 模板与视图渲染测试（含 CSS 类审计、发布加载器、组件渲染契约）
go test -count=1 ./pkg/view/... ./internal/templates/... ./public/test/viewtest/...

# 3. 本批所改模块的后端测试（例如改商品模板则跑 product，改系统则跑 admin/sysconfig）
go test -count=1 ./internal/module/<涉及的模块>/...

# 4. 架构门禁（确保零内联 style、无模板越界）
go test -count=1 ./public/test/architecture -run "TestControlPlaneHasNoInlineStyle|TestTemplatesDoNot|TestEmptyState|TestCSS|TestRouter"

# 5. 前端与模板静态脚本门禁
bash scripts/check-htmx-api.sh
bash scripts/check-write-attributes.sh
bash scripts/check-template-presentation.sh
go run ./cmd/jetcheck -dir pkg/view/ui/templates -lang-dir=

# 6. 仅当 Phase 1 / Phase 3 新增或调整路由权限策略时额外执行（需本地数据库可达）：
bash scripts/check-permission-gaps.sh
```

> **测试补充要求**：每个改造完成的 Batch，请在对应模块或 `internal/templates` 的渲染测试中至少挑 1 个代表页验证：
> 1. 仅传读权限（无写权限、无 `Buttons`/`canAccess` 放行写路径）时，渲染产物**不包含** `class="col-actions"` 与 `class="col-check"`，且空态行的 `colspan` 与实际表头 `<th>` 数量严格相等；
> 2. 传入写权限时，`col-actions` 与对应写按钮正常输出。

### 已知与本任务无关的存量状况（不要在本次任务中越界修改）
- `public/test/architecture` 中已有 `TestComponentCSSHasWebkitPrefixPairs`、`TestMediaSingleSourceGate`、`TestBadgeMarkupStaysInPartial`、`TestControllerMethodSize` 等存量非本次范围内问题，因此上述命令定向 `-run` 子集；
- 工作中未改 TS/CSS 源文件时不需要重跑 `cmd/assetbuild`，如果改动了 `pkg/view/ui/src/**` 或 `pkg/view/ui/assets/**`，则必须执行 `go run ./cmd/assetbuild && go run ./cmd/assetbuild -check`；
- 全量 `cmd/jetcheck` 输出包含 1 个无关的存量解析失败与若干历史未入库词条，请核对告警中**绝对不能包含本批修改或新增的文件**。

---

## 六、给 DeepSeek 的开箱即用派活 Prompt 模板

每次只让 DeepSeek 做一个 Batch（把 `<Batch 编号>` 改成例如 `Batch 0`、`Batch 1` 或 `Batch 2A`）：

```text
请先阅读以下规则和任务书，再严格执行指定批次：
1. 规则源：AGENTS.md、internal/templates/CLAUDE.md、docs/ui-components.md
2. 任务书：docs/admin-widget-and-readonly-taskbook.md

本次任务：只完成【<Batch 编号>】中的所有打勾项（不要越界修改其他批次或无关文件）。

执行要求：
- 动每个模板前，必须先读取对应的模板原文、所属模块 inbound/http/*_router.go（核对真实的权限路径与方法）以及相关的 *_test.go；
- 严格对照任务书第三节样板与第二节红线改造，特别注意：
  1) 零内联 style；
  2) 若操作列内原本包含只读用户也能查看的「详情」链接，不能直接删掉入口（需转移到标题链接或保留查看权限判定）；
  3) 多选列与批量条同步按写权限隐藏，空态行 colspan 必须与显示列数一致；
- 改完后运行任务书第五节全部验收命令并确保全部通过；
- 同步在 docs/admin-widget-and-readonly-taskbook.md 中把本批次完成的条目勾选为 [x]；
- 最后汇报：改动文件列表、每个文件的权限口径核对依据、补充的单测情况、实际跑过的命令与输出摘要。
```
