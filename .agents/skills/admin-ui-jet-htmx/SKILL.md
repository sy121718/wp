---
name: admin-ui-jet-htmx
description: 编写 go_wp 后台页面与局部界面：声明式 <x-*> 部件、canAccess 权限门控、<x-widget> 按需加载与 HTMX 4 写表单配对。
---

# 后台 UI：Jet + HTMX

## 先读

- [docs/ui-components.md](../../../docs/ui-components.md)：部件字典与 `<x-...>` 声明式标签用法。
- [internal/templates/CLAUDE.md](../../../internal/templates/CLAUDE.md)：模板目录三分层（顶层整页、`drawers/`、`components/`）与契约。
- 样板：`internal/templates/admin/ai/sessions.html`、`internal/templates/admin/inventory/drawers/inventory_reason_{new,edit}.html`。

## 核心规则

1. **声明式部件优先**：整页 `{{extends "../layout.html"}}`，优先使用编译期标签 `<x-list-filter>`、`<x-list-card>`、`<x-table>`、`<x-bulk-bar>`、`<x-form>`、`<x-drawer>`、`<x-field>`、`<x-modal>`、`<x-widget>`、`<x-search>`、`<x-segmented>`、`<x-multiselect>`，以及 `:href`/`:action`（自动 `safeURL`）、`t="key"`、`x-if`、`??`；日期统一 `include` `partials/date_filter.html`；短标签复用 `badge` / `emptyState` / `pagerBar` / `csrfField` / `createdLink`。
2. **纯 `canAccess` 权限门控与只读收敛**：
   - 统一用 `canAccess("/api/...", "POST")` 判定行内动作、批量操作与写表单；模板禁止任何权限码写法。
   - 无行内写权时隐藏 `.col-actions`，无批量权时隐藏 `.col-check` 与 `<x-bulk-bar>`，空态 `colspan` 按实际可见列动态计算，表头常驻。
   - 读门禁页面/抽屉的 `formClose`/`drawerClose` 必须传 `allowed=canAccess(...)`；仅 GET 已挂 `PageAuthzAs`/`GuardPageAs`/`GuardFragmentAs` 的专页写抽屉允许 `allowed=true`。
3. **按需加载 vs 首屏直出**：
   - 跨页复用、独立数据源/权限或慢查询区块拆独立 `c.Fragment(...)`（`PrepareFragment` 自动注入 `canAccess`/CSRF/nonce/资产版本），外层 `{{if canAccess(...)}}` + `<x-widget>` 懒加载；隐藏子页签禁止提前预取。
   - 主列表与轻量 KPI 保持首屏直出，复用片段拆进 `components/*.html` 用 `{{include}}`。
4. **写表单标准配对**：
   - 唯一 `hx-post`，带 `data-write`、`hx-target="find [data-write-result]"`、`hx-swap="innerHTML"`、`hx-sync="this:drop"`、`hx-disable="findAll button:not(:disabled)"`。
   - 失败只进 `[data-write-status]`；成功去向由模板 `next` / `reload` / `close` 声明，新建成功用 `{{createdLink(...)}}`。
   - 抽屉标题栏由 layout 统一提供，片段只放 `drawerOpen`/`drawerClose` 与根标记。
5. **多站点上下文**：站点作用域页面按当前站点（`project`）显式隔离读写，列表筛选、写表单与按需 `<x-widget>` 一致透传当前站点参数；无站点时页面 GET 安全回退空态。
6. **样式与 CSP 红线**：
   - 零内联样式（禁止 `style="..."` 与 `<style>`）；CSS 消费 `theme.css` 的 `--c-*` / `--sky-c-*` 令牌以适配亮/暗双主题。
   - 列宽与分栏用 `%` / `fr` / `clamp()`；`.data-table .col-actions` 固定 `width: 20%` 并允许操作按钮换行。
   - Jet 管界面、文案与 URL（`route(...)`）；Go 不拼 HTML/属性/界面 URL，不做 SPA 或 JSON→DOM 解释器。

## 验收

```bash
go run ./cmd/assetbuild && go run ./cmd/assetbuild -check   # 改动 CSS/TS 时
bash scripts/check-ts-typecheck.sh
go test ./internal/templates/... ./public/test/viewtest/...
go test ./public/test/architecture -run 'TestControlPlaneHasNoInlineStyle|TestAdminTemplate'
bash scripts/check-write-attributes.sh && bash scripts/check-htmx-api.sh
bash scripts/check-empty-state-table-head.sh && bash scripts/check-i18n-keys-seeded.sh
```
