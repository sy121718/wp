---
name: browser-e2e
description: 为 go_wp 真实用户操作选择或编写浏览器端到端验收，区分通用交互、实际业务写入和访客访问。
---

# 浏览器验收

## 让夹具覆盖要证明的结果

从目标路由和用户动作找已有浏览器场景。可用 `rg -n 'go:build|[Bb]rowser|[Cc]hromedp' public/test internal/routers -g '*_test.go'` 缩小范围。读夹具实际启动方式、构建标签、配置来源、跳过条件和清理范围，按当前环境选用。

通用交互夹具适合验证协议。要证明权限和落库，确认使用真实接线并能独立读回。访客场景检查主机、站点和已激活产物。区分测试自建应用与连接现有服务，写入前确认目标和依赖均为可写的隔离环境。

## 用用户能看见的结果验收

按目标身份从可见入口操作，等待请求完成或页面状态变化。把初始值、操作、响应、局部变化和刷新后的事实串起来。按风险加入拒绝、重试或切换上下文，观察是否误导航或重复提交。

报告实际执行的场景、环境限制和未覆盖的链路。截图、请求和日志只保留必要的脱敏证据。若只验证了模板输出，明确浏览器行为仍未验证。

[读取夹具](../../../pkg/view/ui/assets/js/ui/read-browser.test.cjs)支持 `GOWP_CHROME` 与 `GOWP_PUPPETEER_MODULE`。[写入夹具](../../../internal/templates/static/js/ui/write-base-browser.test.cjs)直接使用固定路径，运行前核对其浏览器与 puppeteer-core 是否存在。结合启用时的 `window.interactionDebug.records()` 与实际网络请求定位失败。画布从 [编辑器测试](../../../pkg/builder/editor/) 查宿主与隔离帧的消息和可见结果。

迁移列表后，使用实际 Jet 渲染的父子行点击展开、收起、全选和取消，核对隐藏行勾选状态。外部表单同时检查全选框和行勾选框的 `.form`、计数及 `FormData`。筛选字段检查关联标签和提交参数，尤其是仅供读屏的标签。

[AGENTS.md](../../../AGENTS.md) · 响应协议、测试 · [写操作](../binding-and-write-actions/SKILL.md)
