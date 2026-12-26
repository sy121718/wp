---
name: admin-ui-jet-native
description: 开发或排查 go_wp 后台 Jet 页面、原生 HTML 控件与 TypeScript 交互，涉及权限入口、表单、局部读取、抽屉、调试或按需加载时使用。
---

# 后台 Jet 与原生交互

先读 从[可选控件](../../../internal/templates/static/js/ui/optional-controls-browser.test.cjs)和[编辑面板](../../../internal/templates/static/js/ui/mail-canvas-browser.test.cjs)选取复测路径。分别切换权限与语言，打开弹窗、查看错误态和下载参数。沿[词条引用](../../../scripts/check-i18n-keys-seeded.sh)和[模板覆盖](../../../scripts/check-i18n-coverage.sh)检查默认值、动态键来源及浏览器实际显示。

[AGENTS.md](../../../AGENTS.md) 的响应协议与前端入口。从 [部件手册](../../../docs/ui-components.md) 找同类控件，在真实路由和浏览器中核对展开结果。

## 从入口追到模板

1. 对照生产路由和 [视图绑定](../../../pkg/web/view_binding.go)，核对返回 `(any, error)` 的处理器及其模板头或路由绑定。用带 `block=` 的声明验证只输出目标块。对照 [诊断面板](../../../internal/templates/workbench/diagnostics_list.html) 验证 `bare` 独立片段的取词和拒绝响应。另查显式选择模板的 `web.Result` 出口。检查整页、片段和错误响应的实际状态与区域。
2. 侧栏核对授权后的资源树。正文资源链接试用 `<a x-resource href="/admin/inventory/warehouses"></a>`，单个动作查 `x-can`，成组内容查 `canAccess`。用受限账号确认无权内容未输出，再直接请求验证服务端拒绝。
3. 在 [公共模板](../../../pkg/view/ui/templates/admin/partials/) 找可复用骨架。字段从原生 input、select、textarea 上的 `x-field` 开始，命名插槽用 `<template x-slot="actions">`。检查标签关联、必填、空值、取词和特殊字符转义。
   单字段条件显示可按[字段示例](../../../docs/ui-components.md#22-字段-form_fieldhtml)将条件移到控件。切换来源值，核对标签、帮助、错误、已填值与提交键一起变化。多字段分组保留共同容器。
   紧凑筛选参照[订单页](../../../internal/templates/admin/order/orders.html)核对 `x-filter-field` 的可见标签和 `sr-only` 两种布局。复合控件先查外层元素的事件、分组与标签归属。
4. 对照[公共表格示例](../../../docs/ui-components.md#131-公共表格)，先列出批量操作和行内操作各自的可用条件。用只读、只能编辑、可批量操作的账号核对表头、勾选格、操作格和空态。确认不能勾选的行仍对齐，外部表单提交只包含实际选中的 ID。
   对照迁移前的实际 HTML，核对树表的 `data-tree-table` 和逐行开关。外部批量表单同时核对 `check-form` 和 `x-row-check-for` 的 `form`。
5. 对照[标签页](../../../pkg/view/ui/templates/admin/partials/tabs_shell.html)核对容器初始面板，在禁用脚本时检查选中、焦点顺序与面板可见性。启用脚本后再测嵌套组、键盘切换与权限隐藏。
6. 在[批量栏](../../../pkg/view/ui/templates/admin/partials/bulk_bar.html)核对默认计数与自定义占位符。检查实际提交按钮的表单归属、目标和字段值。字段含已有说明时，核对帮助、初始错误、操作回执与清除后的 `aria-describedby` 和 `aria-invalid`。
7. 检查[资源控件](../../../pkg/view/ui/templates/admin/partials/resource.html)的两种写法。空正文核对默认资源名称和图标，自定义正文核对按钮标题、字段、提交目标和权限拒绝。若抽屉可读而保存另有权限，再用只读账号验证编辑入口。确认页面无嵌套表单，失败时不刷新。
   复合授权用[调拨入口](../../../internal/templates/admin/inventory/inventory_transfers.html)核对。检查无读权、无写权、其他动作有权时的入口和直接请求。外部操作表单核对动态 ID 与每行按钮的归属。
8. 对照[只读时间区间](../../../pkg/view/ui/templates/admin/partials/time_range.html)复核起止端点、显示精度和空值。观察窄屏下独立表、同页多表、嵌套表及局部换行后各自的列名，禁用脚本再核对需要保留的显式标签。

合并抽屉文件前，查模板头、路由绑定、显式模板常量和整页导入。按[抽屉示例](../../../docs/ui-components.md#32-抽屉片段-drawer_shellhtml)分别渲染抽屉和整页，核对片段根、返回链接、表单数量和成功动作。分配场景对比 `assignFields()` 与 `projectAssignFields()` 的真实提交字段，特别检查邮件活动没有工程隐藏域。

遇到金额字符串，沿[折扣列表示例](../../../internal/templates/admin/order/discounts.html)追查服务交付的单位与有效状态，分别观察零值、非法值和大额的实际输出。

按 [前端层与入口](../../../AGENTS.md#前端层与入口) 核对模板可读性。遇到长参数表，先追踪调用点是否已有原生表单和实际数据。对照 [日期区间](../../../pkg/view/ui/templates/admin/partials/date_range.html)、[空态](../../../pkg/view/ui/templates/admin/partials/empty_state_shell.html) 与[操作条](../../../pkg/view/ui/templates/admin/partials/form_shell.html)，用同页双区间、禁用脚本、无保存权限和外部表单提交验证结果。销毁并重挂同一个日期容器，再点快捷日期并重置表单，确认按钮、日期值和事件次数。

保存模板后在仓库根目录运行 `go run ./cmd/jetcheck -file internal/templates/admin/dashboard.html` 并换成目标路径。只展开这一个文件，首个错误按绝对路径、行、列定位，缺列信息时定位到行首。完整 Jet 语法、外部引用、动态 URL 和页面字段等检查另跑 `bash scripts/check-jetcheck.sh`，模板实际输出仍由渲染用例验证。

## 沿实际事件排查

提交后只需提示时，沿返回 `error` 的控制器核对 [操作回执](../../../docs/guide/http-and-writes.md) 和表单的 `data-write-feedback`。用成功、字段错误、批量拒绝分别验证 toast、inline 和 silent。需要替换界面时检查真实片段和成功动作，错误页查[公共模板](../../../pkg/view/ui/templates/admin/errors/)。

- 写入从 `form x-write` 或 `form x-drawer` 展开后的 method、action、提交按钮和目标查起。在 [native-form.ts](../../../pkg/view/ui/src/js/ui/native-form.ts) 对照确认、防重、独立动作与失败保留输入。
- 局部读取在 [read.ts](../../../pkg/view/ui/src/js/ui/read.ts) 核对 `data-read-*` 与 `div x-widget`，实测折叠、切页、筛选、重试与移除后的请求次数。在 [drawer.ts](../../../pkg/view/ui/src/js/ui/drawer.ts) 区分本地目标和远程 `data-drawer-src`，检查关闭、切换、迟到和焦点恢复。
- 对照 [共享请求](../../../pkg/view/ui/src/js/ui/request.ts) 与 [控件入口](../../../pkg/view/ui/src/js/ui/index.ts) 检查动态插入、按需加载和重复初始化。启用 `interactionDebug` 的页面可用 `console.table(window.interactionDebug.records())` 查看阶段、耗时、reason 和 requestID，遇到 `control-error` 从 [调试记录](../../../pkg/view/ui/src/js/ui/interaction-debug.ts) 追到对应控件。复测前可调用 `window.interactionDebug.clear()`。
- 改源资产后运行 `go run ./cmd/assetbuild`，用 `go run ./cmd/jetcheck` 与受影响的[真实浏览器用例](../../../internal/templates/static/js/ui/) 验证，分别记录首屏、动态插入和失败重试。
- 有结构化请求时按[契约流程](../../../docs/frontend-typescript.md)检查声明与实际响应。
- 从[公共控件](../../../pkg/view/ui/src/js/ui/lazy-controls.ts)和[业务入口](../../../internal/templates/src/js/ui/admin-lazy.ts)追到实际触发事件与构建产物。参照[首页切换测试](../../../internal/templates/static/js/ui/dashboard-home-browser.test.cjs)统计请求，另测并发、失败重试和卸载重挂。
