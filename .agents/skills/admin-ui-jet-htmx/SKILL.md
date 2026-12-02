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

- [docs/ui-components.md](../../../docs/ui-components.md)：唯一部件字典（参数表 + 复制即用示例）。
- [internal/templates/CLAUDE.md](../../../internal/templates/CLAUDE.md)：模板侧契约。
- 黄金样板：`internal/templates/admin/inventory/inventory_reason_{new,edit,reasons}.html`、`inventory_warehouse_edit.html`。

## 操作清单

1. 整页：`{{extends "../layout.html"}}`，覆盖 `pageTitle` / `topbarTitle` / `head` / `body`。
2. 列表：`import "../partials/list_shell.html"` → `listFilterOpen/Close`、`listCardOpen(title)`、`listCardTools`、`listCardHeadClose`、`listCardClose`。
3. 表单：`form_shell.html` + `form_field.html`
   ```jet
   {{yield formOpen(id="reason-new-form", action=sprintf("/admin/inventory/reason/create?%s", .ListQuery), next=cancelHref)}}
       <div class="form-grid">
           {{yield fieldOpen(id="rs-new-code", label=t("admin.inventory.reasons.labelCode", "原因 code"), required=true)}}
           <input class="form-input" id="rs-new-code" type="text" name="code" required>
           {{yield fieldClose()}}
       </div>
   {{yield formClose(cancelHref=cancelHref, cancelLabel=t("admin.common.action.cancel", "取消"), saveLabel=t("...", "保存"), allowed=isset(.Buttons["inventory.reason_create"]))}}
   ```
4. 抽屉片段：`drawer_shell.html` 的 `drawerOpen` / `drawerClose`；标题栏与关闭按钮由 layout 全局抽屉提供，片段不重复。
5. 新建成功：一行 `{{createdLink(message, href, label, link)}}`；`link` 只允许 `data-[a-z0-9-]+`，发起表单用 `data-write-nav="[data-...]"` 声明。
6. 全局短标签：`badge` / `taskBadge` / `aiJobBadge` / `severityBadge` / `emptyState` / `pagerBar` / `csrfField` / `createdLink`。
7. 写表单标准属性：`data-write` + 唯一 `hx-post` + `hx-target="find [data-write-result]"` + `hx-swap="innerHTML"` + `hx-sync="this:drop"` + `hx-disable="findAll button:not(:disabled)"`。
8. 失败只进 `[data-write-status]`；成功去向由 `next` / `reload` / `close` 声明。
9. 空态整行进 `tbody`（`colspan`），表头常驻。

## 边界红线

- Jet 定义界面：Go 不拼 HTML/属性/界面 URL；模板直接 `t(key, 兜底)`。
- 不引入 SPA；不写 JSON→DOM 解释器；不恢复 v2 属性或驼峰事件。
- 公共片段只在 `pkg/view/ui/templates/admin/partials/` 一份，应用目录不保留副本。
- `pkg/view/ui/templates/ui/*.jet` 是组件控件，不是后台表单控件。

## 验收

```bash
go test ./internal/templates/... ./public/test/viewtest/...
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-empty-state-table-head.sh
bash scripts/check-i18n-keys-seeded.sh
go run ./cmd/assetbuild   # 改了 CSS/TS 源时
```

## 抽屉入口示例

```html
<button type="button" class="btn btn-sm btn-ghost"
        data-drawer-open data-drawer-size="wide"
        hx-get="/admin/inventory/warehouses/edit?project={{selectedProject}}&amp;id={{w.ID}}"
        hx-target="#admin-drawer-body" hx-swap="innerHTML"
        data-drawer-title="{{ t("admin.common.action.edit", "编辑") }}">{{ t("admin.common.action.edit", "编辑") }}</button>
```

## 自查

- 每个写表单只有一个 hx 写方法、错误槽在表单内、保存按钮 `data-requires-js hidden`。
- 新增文案 `t(key, 兜底)` 的 key 已 seed（zh-CN + en-US）。
- 空态、分页、徽标没有第二份手写实现。
