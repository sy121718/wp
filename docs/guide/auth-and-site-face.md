# 后台鉴权、访客面与静态访问守卫

判据见 [AGENTS.md](../../AGENTS.md)「数据库（鉴权）」「架构不变量 1」「响应协议」。真实实现：
`pkg/middleware/page_authz.go`、`pkg/middleware/casbin.go`、`internal/middleware/builtin/access_guard.go`、`pkg/publish/guard_core.go`。

## 后台鉴权只读数据库

- 策略表 `sys_casbin_rule` 的 p 策略：`p = sub, obj, act, code`；`obj` 是请求路径，`act` 是方法。
  `mw.CasbinMiddleware` 用 `(路径, 方法)` enforce，`code` 只供后台界面展示。
- `sys_permission` 是权限码目录：`code, api_path, api_method`；后台授权界面读它。
- **代码里不写权限码**：路由注册只声明 handler 与中间件，`middleware.RouteGroup` 不带权限参数。

```go
// API 端点：显式鉴权对象（默认为真实路径 + 方法）
g.POST("/reason/create", mw.CasbinMiddlewareForPath("/api/inventory/reason/create"), handle.CreateReason)

// 后台页面：GET 鉴权；复用别的操作权限时用 PageAuthzAs
pages.GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), h.InventoryReasonsPage)
pages.GET("/inventory/reasons/new",
	mw.PageAuthzAs("/api/inventory/reason/create", http.MethodPost), h.InventoryReasonNewPage)
```

新入口必须在数据库补两行（缺了就是所有角色 403，含超管）：

```sql
-- public/schema/tables/sys_permission.sql（data 段）
-- (code, api_path, api_method, …)
('inventory.reason_create', '/api/inventory/reason/create', 'POST', …)

-- public/schema/tables/sys_casbin_rule.sql（data 段）
-- p = sub, obj, act, code
('role:admin', '/api/inventory/reason/create', 'POST', 'inventory.reason_create')
```

- 失败按已声明协议输出：401/403 不跳转，不把登录页塞进局部界面。
- 访客面与认证/自助端点不挂 Casbin：
  - `^/api/site/`：访客会话、CSRF 与限流各自处理；
  - `^/api/(admin/(login|logout|profile)|captcha)$`：登录前/会话自助。
  新增这两类前缀必须改 `scripts/check-permission-gaps.sh` 并写明理由。

## 对账与门禁

```bash
bash scripts/check-permission-gaps.sh
```

判据（两条都硬失败，需本地库）：

- A. 受保护面每条运行时路由必须命中策略 `(obj, act)`，或在源码里由 `CasbinMiddlewareForPath` 显式指向别的鉴权对象；
- B. `sys_permission` 每条 `(api_method, api_path)` 必须指向真实运行时路由。

> 典型失败：接口在、点一下 403 → 库里缺策略行；目录里有权限码但端点已删 → B 报红。

## 访客面 `/api/site/**`

- 访问面与控制面分离：访客请求不查控制面数据库、不运行 Jet 渲染任意页面文档；明确注册的访客业务端点按自身鉴权、CSRF、限流与模块契约处理。
- 访客会话与后台管理员会话隔离：不得仅按 URL 前缀混用身份。
- 界面写请求遵循 `write-base` 的访客会话声明：发起元素写 `data-write-session="visitor"`，CSRF 从访客会话取并消费轮换。
- 数据消费者输出 JSON `{code,message,data}` + 真实状态码；实时业务区域只执行固定受控 Jet 模板，不回读页面/区块 AST。
- `POST /analytics/collect` 是既有特例（只写一条、恒 204），不是新例外的许可。

```html
<!-- 访客写请求：会话类型显式声明，令牌由共享基座从访客会话取 -->
<form data-write data-write-session="visitor"
      hx-post="/api/site/cart/ui/quantity"
      hx-target="find [data-write-result]" hx-swap="innerHTML"
      hx-sync="this:drop" hx-disable="findAll button:not(:disabled)">
```

## 静态访问守卫（公开 / 密码 / 会员）

页面访问设置来自 `pkg/builder` 的 `PageSettings.Access`（`AccessPublic` / `AccessMembers` / `AccessPassword`），
发布期由 `internal/builder/publish` 的 `BuildGuardEntries` 写出守卫产物：

- `pkg/publish.GuardMetaFileName = "guard.json"`：`Version` / `Type` / `Lang` / `PasswordHash` / `Fingerprint`；
- `GuardPageFileName = "guard.html"`：解锁页模板，`GuardBackPlaceholder` 由回跳路径替换并 HTML 转义；
- `GuardFingerprint(passwordHash)` 绑定密码版本：改密码后旧 cookie 自动失效。

运行时 `internal/middleware/builtin/access_guard.go`：

- 受保护目录（含显式 index 路径与内容变体）在会话未解锁时返回守卫页；
- 解锁端点 `AccessUnlockPath = "/access/unlock"`：校验 bcrypt、拒绝开放重定向，写 `gw_access` cookie（12h，最多 20 条路径，签名防篡改）；
- 会员可见页只认已登录的访客身份（登录探测 `SetAccessGuardLoginProbe`）；
- `guard.json` 损坏时 **fail closed**；守卫元数据本身不对外提供；
- 受保护页面响应 `private, no-store`，站点缓存中间件让开（`SiteCacheMiddleware`）。

> 发布期不变量见 [AGENTS.md](../../AGENTS.md) 不变量 1（控制面/访问面分离）与不变量 2（两条发布路径共享同一管线）。

## 验收

```bash
go test ./internal/middleware/builtin -run 'TestAccessGuard|TestAccessCookie|TestAccessUnlock'
go test ./public/test/<mod>/feature -run <Case>     # 访客链路
bash scripts/check-permission-gaps.sh
go test ./public/test/architecture -run 'TestPublication|TestRouter'
```

## 中间件装配顺序（页面与 API）

1. 平台基础：会话、CSRF、限流、请求体上限 → 由 routers 统一装配。
2. 鉴权：API 用 `mw.CasbinMiddlewareForPath(obj)`；页面用 `mw.PageAuthz` / `PageAuthzAs`。
3. 控制器：绑定 → service → 出口；不重复鉴权、不在控制器里查策略。
4. 失败：按路由声明的协议输出（HTML 错误模板或 JSON），不重定向。

```go
// 页面：GET 默认；复用写操作权限时显式给方法
pages.POST("/inventory/reason/create",
	builtin.CasbinMiddlewareForPath("/api/inventory/reason/create"),
	pageview.HTMLFragment, h.InventoryReasonCreate)
```

## 常见失败与修法

| 现象 | 根因 | 修法 |
|---|---|---|
| 接口在、一点就 403（含超管） | `sys_casbin_rule` 缺 `(obj, act)` 行 | 补 p 策略行；重跑 `check-permission-gaps.sh` |
| 授权界面能勾但无效 | `sys_permission` 指向已删端点 | 删目录行或修正 `api_path/api_method` |
| 页面能打开但接口 403 | 页面与接口用了不同的鉴权对象 | 用 `PageAuthzAs` 指到接口同一对象 |
| 访客端点被后台策略拦截 | 误用了 `CasbinMiddlewareForPath` | 访客面走访客会话/CSRF/限流，不挂 Casbin |
| 守卫页循环跳转 | `guard.json` 路径/指纹不一致或损坏 | 重新发布；守卫元数据损坏按 fail-closed 处理 |

## 安全边界

- 401/403 不泄漏登录页或内部原文；错误模板不递归。
- 访客 CSRF 令牌随会话轮换消费；后台从表单/meta 取，不能按 URL 前缀混用身份。
- 访问守卫 cookie 有签名与有效期（12h）；改密码后 fingerprint 变化使旧 cookie 失效。
