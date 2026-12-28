---
name: builder-components
description: 新增或调整 go_wp 可视化组件、绑定与编辑器契约，核对预览、静态编译和交互增强。
---

# 可视化组件

## 先决定组件属于哪一层

通用结构与渲染能力查 `pkg/builder/`，依赖应用业务的数据与扩展查 `internal/builder/`。沿同类组件追踪注册、属性、模板、样式和编辑器声明。需要新骨架或生成目录时，从 `cmd/` 查当前生成器及参数，先确认哪些产物由命令自动维护。

- 从最终输出反推必要属性与绑定。Document 只存白名单 FieldBinding、CollectionSource、MediaBinding，动态数据查构建期契约，避免把查询逻辑写进文档或组件。Blueprint 用完即弃，ContentTemplate 每次构建参与。共享形状放 `pkg/builder/source`，contract 禁止传递依赖 builder/core。
- 静态结构先独立成立。确有交互才引入增强，按实际加载方式检查重复挂载、隔离画布通信和资源归属。修改源文件后只刷新对应生成物。
- 固定文档、站点、语言和资源快照，比较重复编译的字节。对照预览与发布，验证缺失绑定、默认值及交互未加载时仍有合理结果。若变化来自应用数据，回查依赖记录与失效范围。

检查 [面板模板](../../../pkg/builder/editor/templates/fragments/) 时按 [前端层与入口](../../../AGENTS.md#前端层与入口) 区分字段结构、条件显隐与分组取词。使用 `x-switch` 时覆盖已知值和兜底值，验证切换后未选分支不求值、无多余模板壳，控件名称、焦点、提交路径和翻译槽位保持可用。

对照 [编辑器](../../../pkg/builder/editor/src/js/) 与 [宿主](../../../internal/templates/src/js/editor-app/) 核查控件、消息和焦点保持。对比入口包与可选资源的内容，再用浏览器延迟响应，切换面板、搜索后核对当前结果和请求次数。沿 [文档](../../../pkg/builder/document.html)、[脚本选择](../../../pkg/builder/ui_script.go)、[发布接线](../../../internal/builder/publish/publisher.go) 与 [运行时资产](../../../pkg/publish/runtime_assets.go) 比较无交互、只读预览和交互发布的 HTML、内联 CSS 与内容寻址脚本，验证缓存命中和损坏恢复。

从[最小提示组件](../../../docs/adding-a-component.md)的注册、控件定义、文档值和编译结果反查，分别测试未完成输入、条件显隐与保存重开。检查增强脚本只在使用该能力的页面出现。

从编辑器的 [wbText](../../../pkg/builder/editor/src/js/editor/i18n.ts) 追到[宿主词典](../../../internal/templates/workbench/editor_texts.html)与[默认词库](../../../public/lang/)。用不同的后台语言和编辑语种验证初始标题、控件重绘、动态选项和错误提示。

Page 与 PresentationInstance 同走 Publish Compiler → ArtifactStore → PublicationStore。`internal/builder/publish` 只向 `pkg/publish` 注入编译、守卫、主题、语言与路由快照，不反向依赖 build/artifact。构建器不做控制面数据库写入、不处理访客请求。
