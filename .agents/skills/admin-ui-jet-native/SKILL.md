---
name: admin-ui-jet-native
description: 开发或排查 go_wp 后台 Jet 页面、原生 HTML 控件与 TypeScript 交互，涉及权限入口、表单、局部读取、抽屉、调试或按需加载时使用。
---

# 后台 Jet 与原生交互

从[模板索引](../../../internal/templates/CLAUDE.md)定位入口，对照[部件手册](../../../docs/ui-components.md)与[公共骨架](../../../pkg/view/ui/templates/admin/partials/)选择现有部件。业务结果、[金额有效性](../business-consistency/SKILL.md)和分页由服务给齐。Jet 声明结构、路由、[取词](../i18n-and-copy/SKILL.md)和纯显示格式，TS 处理交互。不要手写等价表单壳或裸成功 HTML。

## 先看展开后的页面

- `internal/templates/admin/<mod>/` 顶层整页继承 `../layout.html`，抽屉片段放 `drawers/`，其他专用片段放 `components/`。二级目录引用 `../../partials/…`。核对[路由与响应](../binding-and-write-actions/SKILL.md)，整页和片段共享区域结构，独立响应保留路由及片段根。
- 按阅读顺序写筛选、列表和操作。优先原生标签配 `x-for`、`x-if`、`:attr`、`t`、`t:attr`，同一目标属性只声明一次。同一字段多项字符串比较可用 `<template x-switch="表达式">`，直接子级用 `<template x-case="静态值">`，末尾可加无值 `<template x-default>`。徽标如 `<span class="badge badge-success" t="discOn">启用</span>`。
- 多分支、循环和格式化分行，复杂单元格可提同文件具名块。用 `<template x-slot="actions">` 或 `yield` 配具名参数与默认值。禁止新增 `include + map(...)` 传组件参数。仅合并单点空转发，保留必要上下文传递、递归、作用域及取词的具名插值。
- 侧栏用授权资源树，指定资源用 `<a x-resource href="/admin/inventory/warehouses"></a>`，链接和表单用 `x-can`，成组条件用 `canAccess(path, method)`。按实际地址分别核对 GET、POST、业务资格和额外写权限。用[调拨入口](../../../internal/templates/admin/inventory/inventory_transfers.html)测试[复合授权](../auth-and-site-face/SKILL.md)，既看页面未输出，也直接请求看拒绝。

## 控件与表单

- 原生 input、select、textarea 上用 `x-field`，普通字段和紧凑筛选 `x-field filter` 均需 id 与 label。已有容器且仅需读屏标签的筛选加 `sr-only`。单复选如 `<input x-field type="checkbox" name="enabled" value="1" t:label="discOn|启用">`，与 filter 互斥。复合控件保留分组、标签与交互属性。
- `data-show-if-field` 和 `data-show-if-value` 在 x-field 上成对声明，作用于字段外层。`field-hidden` 控制外层初始隐藏，原生 hidden 只控制控件。多字段共用条件保留容器。帮助和错误非空时自动关联，`aria-describedby` 只补额外说明。切换后核对已填值、提交键、错误清除与 `aria-invalid`。
- `x-tabs` 仅指定一次 active，按钮与面板共用 panel。`<div x-date-range>` 内依次放两个原生起止日期输入，`<div class="empty-state" role="status">` 内写实际正文。测禁用脚本、嵌套标签组、键盘焦点、同页双日期区间。销毁增强控件释放监听并恢复原生结构，重挂后复测快捷日期与重置。
- `<form x-action method="post" action="…">` 内写原生字段和提交按钮，禁止嵌套表单。外部按钮用 form 指向唯一 ID，与表单权限一致。独立 `<div x-form-actions>` 用 `:allowed` 绑定保存权限。非默认 swap 指定目标，保留错误区。
- 远程入口优先 `x-drawer-trigger`。按展开后的引用检查 `[data-drawer-body]` 接收的最终 HTML，编译期分支和插槽可用 template，最终响应不得带受限标签。运行时预览控件独立引入，远程抽屉不用缩略图预览块。整页可导入抽屉内定义的表单块。只共享字段时提交地址、权限、关闭行为各自保留，核对隐藏字段只随所属表单提交。

## 表格与批量选择

`<table x-table>` 按授权和资格声明 `:selectable` 与 `:actions`，不由部件猜测。表头插槽只放业务列，树表保留 `data-tree-table`。行首 `x-row-check` 用静态 name 对齐请求。外部批量表单的 ID 同时给表格 check-form 和行内 form。行级 `:selectable` 为假时保留空格，disabled 保留禁用框。行末 `x-row-actions` 内分别判断单项操作。`x-empty-row`、`x-empty-cell` 按实际表头跨列，不手算或重复传开关。

`x-bulk-bar` 默认取已选数量词条，批量按钮用原生 `button type="submit"` 和正文，确认提示用 `t:data-confirm`，危险操作另加 `data-confirm-danger`。用只读、只编辑和批量权限核对列位与提交 ID。窄屏普通单行表头由脚本补 `data-label`，自定义标签、无脚本必显、多层表头或复杂合并行由模板显式提供。

## 编译与提示

更新[指令注册表](../../../pkg/view/jet/sugar_components.go)或组件声明后运行 `go run ./cmd/jet-html-data` 并同步生成物。编辑器 `html.customData` 指向 [docs/html-custom-data.json](../../../docs/html-custom-data.json)。参数、插槽和表达式以 Jet 编译及真实渲染为准。

保存模板后在仓库根目录运行 `go run ./cmd/jetcheck -file internal/templates/admin/dashboard.html` 并换成目标路径。编译该文件并检查内置公共块展开后的 HTML 结构，首个错误按绝对路径、行、列定位，缺列信息时定位到行首。业务布局、跨文件引用、常量 include 的父子关系、动态 URL 和页面字段等检查另跑 `bash scripts/check-jetcheck.sh`，模板实际输出仍由渲染用例验证。

## 沿实际事件排查

提交后只需提示时，沿返回 `error` 的控制器核对 [操作回执](../../../docs/guide/http-and-writes.md)。在 `x-action` 上用 `feedback`，展开后检查 `data-write-feedback`。验证 toast、inline 和 silent 的成功反馈，三种模式下字段错误与批量拒绝都必须可见。需要替换界面时检查真实片段和成功动作，错误页查[公共模板](../../../pkg/view/ui/templates/admin/errors/)。

- 写入从 `form x-write` 或 `form x-drawer` 展开后的 method、action、提交按钮和目标查起。在 [native-form.ts](../../../pkg/view/ui/src/js/ui/native-form.ts) 对照确认、防重、独立动作与失败保留输入。
- 局部读取在 [read.ts](../../../pkg/view/ui/src/js/ui/read.ts) 核对 `data-read-*` 与 `div x-widget`，实测折叠、切页、筛选、重试与移除后的请求次数。在 [drawer.ts](../../../pkg/view/ui/src/js/ui/drawer.ts) 区分本地 `data-drawer-open="#id"` 与远程 `data-drawer-open` 配 `data-drawer-src`，检查关闭、切换、迟到和焦点恢复。
- 对照 [共享请求](../../../pkg/view/ui/src/js/ui/request.ts) 与 [控件入口](../../../pkg/view/ui/src/js/ui/index.ts) 检查动态插入、按需加载和重复初始化。启用 `interactionDebug` 的页面可用 `console.table(window.interactionDebug.records())` 查看阶段、耗时、reason 和 requestID，[调试记录](../../../pkg/view/ui/src/js/ui/interaction-debug.ts) 的 `control-error` 只记编号与阶段，定位控件时在[事件发出点](../../../pkg/view/ui/src/js/ui/_util.ts)核对 `wbui:error` 的 error 与 scope。复测前可调用 `window.interactionDebug.clear()`。
- 改源资产后运行 `go run ./cmd/assetbuild`，用 `go run ./cmd/jetcheck` 与受影响的[真实浏览器用例](../../../internal/templates/static/js/ui/) 验证，分别记录首屏、动态插入和失败重试。
- 按[前端契约](../../../docs/frontend-typescript.md)从真实 Go 序列化与请求编码生成声明，不另抄字段。网络输入从未知值核验结构和消费字段，DOM、焦点与未完成输入归 TS，普通表单不生成 SDK。用 Go 模块锁定工具检查声明本身，候选版本只在隔离快照试验。
- 从[公共控件](../../../pkg/view/ui/src/js/ui/lazy-controls.ts)和[业务入口](../../../internal/templates/src/js/ui/admin-lazy.ts)追到实际触发事件与构建产物。参照[首页切换测试](../../../internal/templates/static/js/ui/dashboard-home-browser.test.cjs)统计请求，另测并发、失败重试和卸载重挂。
- 主内容随页输出，独立权限或重查询区域按需加载。检查构建产物的传递依赖和实际浏览器请求，普通页面不加载画布整包，隐藏面板不能触发重资源。验证未启用、首次使用、重复进入与切走迟到，按作用域初始化，重复扫描不重复注册。
