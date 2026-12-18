---
name: auth-and-site-face
description: 新增 go_wp 后台接口权限或访客面端点时使用：Casbin 数据库策略、sys_permission/sys_casbin_rule、/api/site 访客会话与 guard.json 访问守卫。
---

# 鉴权与访客面

## 何时触发

- 新增后台路由/页面，需要补权限与菜单数据。
- 新增 `/api/site/**` 访客业务端点、访客会话/CSRF/限流。
- 页面访问控制（公开 / 密码 / 会员）或 `guard.json` 相关。
- `check-permission-gaps.sh` 报缺口。

## 先读

- [AGENTS.md](../../../AGENTS.md)「数据库（鉴权）」「架构不变量 1」「响应协议」。
- [docs/guide/auth-and-site-face.md](../../../docs/guide/auth-and-site-face.md)。
- `pkg/middleware/page_authz.go`、`pkg/middleware/casbin.go`、`internal/middleware/builtin/access_guard.go`、`pkg/publish/guard_core.go`。

## 操作清单

1. 路由注册只声明 handler 与中间件：
   ```go
   g.POST("/reason/create", mw.CasbinMiddlewareForPath("/api/inventory/reason/create"), handle.CreateReason)
   pages.GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), h.InventoryReasonsPage)
   pages.GET("/inventory/reasons/new",
       mw.PageAuthzAs("/api/inventory/reason/create", http.MethodPost), h.InventoryReasonNewPage)
   ```
2. 数据库补两行（缺了就所有角色 403，含超管）：
   - `public/schema/tables/sys_permission.sql`：`(code, api_path, api_method, …)`；
   - `public/schema/tables/sys_casbin_rule.sql`：p 策略 `(sub, obj, act, code)`。
   需要后台菜单再补 `sys_menus.sql`。
3. 代码里不写权限码；新入口的鉴权结果只由数据库策略决定。
   - **模板侧统一探针**：整页渲染与 `PrepareFragment` 都会向 Jet 注入 `canAccess(rawURL, method...)`（底层走 Casbin 策略口径，默认 `GET`），配合 `.Buttons` 隐藏只读账号无权操作的操作列、多选列、写表单与按需 `<x-widget>`；前端隐藏仅优化交互体验，后端 Casbin 中间件依然独立硬拦截（改前端无法越权）。
4. 访客面 `/api/site/**`：
   - 与后台管理员会话隔离；不挂后台 Casbin；
   - 写请求由共享基座声明 `data-write-session="visitor"`，CSRF 从访客会话取并消费轮换；
   - 数据消费者返回 JSON `{code,message,data}` + 真实状态码；
   - 不回读页面/区块 AST，不执行任意文档渲染。
5. 认证/自助端点（login/logout/profile/captcha）不挂 Casbin；新增这类前缀必须同步
   `scripts/check-permission-gaps.sh` 并写明理由。
6. 访问守卫：页面 `Access`（public/members/password）→ `internal/builder/publish` 的
   `BuildGuardEntries` 写 `guard.json` / `guard.html`；运行时
   `access_guard.go` 校验解锁、`gw_access` cookie、fingerprint 与 fail-closed；守卫元数据按产物真实目录缓存，路径大小写折叠查找使用原子快照与小写索引。
   受保护页面响应 `private, no-store`，站点缓存让开。
7. 控制面 CSP 与静态资源响应头：控制面 CSP 已去掉 `unsafe-inline` 并移除 jsdelivr 外链（支付回调等特例路由复用既有 per-route 追加）；字体静态与存储响应保留 CORS 头以支持沙箱 `iframe` 不透明源预览。

## 边界红线

- 401/403 按已声明协议输出，不跳转、不把登录页塞进局部界面。
- 不按 `/api` 前缀或请求头猜协议；不因客户端头改变鉴权结果。
- `POST /analytics/collect` 是既有特例，不据此开新口子。

## 验收

```bash
go test ./internal/middleware/builtin -run 'TestAccessGuard|TestAccessCookie|TestAccessUnlock'
go test ./pkg/view/... ./internal/middleware/adminctx/...
go test ./public/test/<mod>/feature -run <Case>
bash scripts/check-permission-gaps.sh
go test ./public/test/architecture -run 'TestRouter|TestPublication|TestHTTPClientSafetyRejectsUnlistedCustomTransport'
```
