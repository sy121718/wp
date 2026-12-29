# 后台鉴权、访客面与静态访问守卫

判据见 [AGENTS.md](../../../AGENTS.md)「数据库（鉴权）」「架构不变量 1」「响应协议」。真实实现：
`pkg/middleware/page_authz.go`、`pkg/middleware/casbin.go`、`internal/middleware/builtin/access_guard.go`、`pkg/publish/guard_core.go`。

## 后台鉴权只读数据库

在后台「资源管理」中维护名称、图标、排序、上级和导航显隐。目录、内部路由和外链都可以没有地址。内部路由和外链留空时保留原类型，无子项时仅显示名称与图标，有子项时可以展开。没有可见子项的目录自动隐藏。

- 内部路由从已注册入口选择。服务端校验方法和路径并解析守卫，只有可导航的 GET 页面能成为链接。隐藏导航不撤销已有授权。
- 外链允许完整的 HTTP 或 HTTPS 地址。可见外链对已登录的后台用户展示，第三方服务独立鉴权。
- 角色和用户只勾选需要的授权资源。父项不会随子项自动获权。共享同一目标的入口共用授权。已经授予的目标需要先撤销授权才能变更。
- `sys_resource` 保存资源，`sys_casbin_rule` 的策略按实际目标与方法执行。内部标识仍用于令牌范围和既有业务契约，浏览器不接收权限码集合。

```go
// API 端点：显式鉴权对象（默认为真实路径 + 方法）
g.JSON().POST("/reason/create", mw.CasbinMiddlewareForPath("/api/inventory/reason/create"), handle.CreateReason)

// 后台页面：GET 鉴权；复用别的操作权限时用 PageAuthzAs
pages.Page().GET("/inventory/reasons", mw.PageAuthz("/api/inventory/reason/list"), h.InventoryReasonsPage)
pages.Fragment().GET("/inventory/reasons/new",
	mw.PageAuthzAs("/api/inventory/reason/create", http.MethodPost), h.InventoryReasonNewPage)
```

新增独立授权目标时，按 [AGENTS.md](../../../AGENTS.md) 在资源和策略种子里登记。旧库升级先备份并停写，在目标库执行 [资源转换脚本](../../scripts/merge-admin-resources.sql)，再按 [结构核验脚本](../../scripts/schema-adopt.sh) 核对摘要和水位。遇到无法转换的旧节点，脚本会回滚整批操作。词库变更另按 [词库升级说明](../i18n-l10n-upgrade.md) 处理。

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
- B. `sys_resource` 中带地址的内部入口必须匹配已注册的路由及其实际授权目标。

> 典型失败包括缺少策略导致 403，以及内部资源仍指向已删除的端点。

## 访客面 `/api/site/**`

- 访问面与控制面分离：普通访客整页请求不查控制面数据库、不运行 Jet 渲染任意页面文档；明确注册的访客业务端点按自身鉴权、CSRF、限流与模块契约处理。
- 访客会话与后台管理员会话隔离：不得仅按 URL 前缀混用身份。
- 核对 [原生表单](../../pkg/view/ui/src/js/ui/native-form.ts) 与 [请求层](../../pkg/view/ui/src/js/ui/request.ts) 的访客会话声明，分别检验 CSRF 获取与轮换。
- 数据消费者输出 JSON `{code,message,data}` + 真实状态码；实时业务区域只执行固定受控 Jet 模板，不回读页面/区块 AST。
- `POST /analytics/collect` 是既有特例（只写一条、恒 204），不是新例外的许可。

```html
<!-- 访客写请求：会话类型显式声明，令牌由共享基座从访客会话取 -->
<form data-write data-write-session="visitor"
      method="post" action="/api/site/cart/ui/quantity"
      data-write-target="result" data-write-swap="innerHTML">
  <!-- 业务字段、提交按钮和 data-write-result 区域 -->
</form>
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

> 发布期不变量见 [AGENTS.md](../../../AGENTS.md) 不变量 1（控制面/访问面分离）与不变量 2（两条发布路径共享同一管线）。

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
pages.Fragment().POST("/inventory/reason/create",
	builtin.CasbinMiddlewareForPath("/api/inventory/reason/create"),
	h.InventoryReasonCreate)
```

## 常见失败与修法

| 现象 | 根因 | 修法 |
|---|---|---|
| 接口在、一点就 403（含超管） | `sys_casbin_rule` 缺 `(obj, act)` 行 | 补 p 策略行；重跑 `check-permission-gaps.sh` |
| 授权界面能勾但无效 | `sys_resource` 指向已删端点 | 删目录行或修正 `api_path/api_method` |
| 页面能打开但接口 403 | 页面与接口用了不同的鉴权对象 | 用 `PageAuthzAs` 指到接口同一对象 |
| 访客端点被后台策略拦截 | 误用了 `CasbinMiddlewareForPath` | 访客面走访客会话/CSRF/限流，不挂 Casbin |
| 守卫页循环跳转 | `guard.json` 路径/指纹不一致或损坏 | 重新发布；守卫元数据损坏按 fail-closed 处理 |

## 安全边界

- 401/403 不泄漏登录页或内部原文；错误模板不递归。
- 访客 CSRF 令牌随会话轮换消费；后台从表单/meta 取，不能按 URL 前缀混用身份。
- 访问守卫 cookie 有签名与有效期（12h）；改密码后 fingerprint 变化使旧 cookie 失效。
