---
name: auth-and-site-face
description: 新增 go_wp 后台权限、审计或访客面端点：Casbin 数据库策略、canAccess、/api/site 访客会话与限流、guard.json 与边缘缓存。
---

# 鉴权、审计与访客面

## 先读

- [AGENTS.md](../../../AGENTS.md)「响应协议」「架构不变量 1」。
- [docs/guide/auth-and-site-face.md](../../../docs/guide/auth-and-site-face.md)。
- `pkg/middleware/page_authz.go`、`pkg/middleware/casbin.go`、`internal/middleware/builtin/access_guard.go`、`internal/middleware/builtin/site_cache.go`。

## 核心规则

1. **路由与数据库策略**：
   - API 用 `mw.CasbinMiddlewareForPath(...)`，页面用 `mw.PageAuthz(...)` / `mw.PageAuthzAs(obj, method)`。
   - 新增后台端点同步补 `public/schema/tables/sys_permission.sql` 与 `sys_casbin_rule.sql`（缺行则全角色 403），需要菜单再补 `sys_menus.sql`。
   - 认证/自助免鉴权前缀改动同步登记 `scripts/check-permission-gaps.sh`。
2. **模板鉴权与硬拦截**：
   - 整页与 `PrepareFragment` 统一注入 `canAccess(rawURL, method...)`（走 Casbin 口径，默认 `GET`）；代码中不写权限码，前端隐藏仅优化体验，后端 Casbin 始终独立硬拦截。
3. **访客面 `/api/site/**`**：
   - 与管理员会话隔离、不挂后台 Casbin；写请求声明 `data-write-session="visitor"` 并校验轮换 CSRF。
   - 公开写入口（评论、表单、认证）挂载显式 429 限流；密码哈希/校验统一走 `pkg/crypto/password.go`（内置 CPU 并发信号量）。
   - 数据消费者返回 JSON `{code,message,data}` + 真实状态码；禁止回读页面/区块 AST。
4. **访问守卫与边缘 HTML 缓存**：
   - 受 `guard.json`（public/members/password）保护的页面由 `access_guard.go` fail-closed 拦截，恒返回 `private, no-store`。
   - 公开静态 HTML 由 `builtin.SiteCacheMiddlewareWithProvider` 动态输出 `s-maxage`，发布变更经 `pkg/publish/change_observer.go` → `CloudflarePurger` 防抖刷新；配置托管于后台「系统设置 → 边缘缓存与 CDN」（`sysconfig` `cdn` 分组，免重启热生效，环境变量兜底）。
5. **审计、脱敏与协议红线**：
   - 后台写请求经 `audit_middleware_handle.go` 记入 `sys_audit_logs`；系统配置敏感字段（`*_enc`/`token`/`secret`/`password`）AES-256-GCM 加密存库、页面不回显、审计脱敏为 `[REDACTED]`。
   - 401/403 严格按声明协议输出，不跳转、不把登录页塞入局部区，不按请求头猜协议。

## 验收

```bash
go test ./internal/middleware/builtin -run 'TestAccessGuard|TestAccessCookie|TestAccessUnlock|TestSiteCache'
go test ./pkg/view/... ./pkg/publish/... ./internal/middleware/adminctx/...
bash scripts/check-permission-gaps.sh
go test ./public/test/architecture -run 'TestRouter|TestPublication|TestAdminTemplate|TestHTTPClientSafetyRejectsUnlistedCustomTransport'
```
