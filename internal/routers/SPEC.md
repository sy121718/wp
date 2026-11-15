---
id: go-wp-mod-routers
type: module-design
title: routers — 唯一装配层
status: active
parent: go-wp-arch
---

# routers — 唯一装配层

## 职责

把模块、中间件、前端模板与渲染基础设施装配成一个进程：路由注册、依赖接线、渲染器装配、装配期自检、站点访问面挂载。

装配是**线性且顺序敏感**的：基础层 → 核心 CRUD → 身份与交易 → 商品库存端口 → 运行时访问面 → 发布模块 → 发布端口 → 内容模板影响面 → 运行时端口 → 统一启动后台任务 → 后台页面 → 自检 → 站点访问面。顺序错了表现为「端口注入到空实现上」，编译不报错。

后台循环只**登记**（`lifecycle.BackgroundTask`），由装配收尾统一起动；停止由 `Assembly.Stop` 先取消装配级 `bgCtx`、再逆序等待各任务退出，禁止模块在 `Setup*Routes` 里私起 goroutine 或自行关闭数据库。

## 边界

- **只装配，不含业务逻辑与 SQL**。
- **渲染基础设施在这里装一次**（`pkg/view` 的请求级接线与后台壳键注入）。模板路径与业务数据由控制器给 —— 控制器可以直接 `c.HTML`，也可以走共享渲染基础设施；**两者都合法**，不要求统一走某一个包装函数。渲染调用只服务页面视图与页面内部复用，不承载非页面请求的 HTML 响应。
- 端口台账是本模块的资产：每个未注入就降级的能力必须登记「未注入时用户看到什么」；必需端口在自检阶段失败即拒绝启动。
- 装配顺序与路由集合由快照测试守护，改动会产生可审阅的 diff。

## 依赖

全部模块的 `inbound` 与 `contract`、`internal/middleware`、`internal/templates`、`internal/pipeline`、`pkg/lifecycle`。