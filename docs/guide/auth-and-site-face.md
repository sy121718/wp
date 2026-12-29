# 后台鉴权、访客面与静态访问守卫

授权目标和访客隔离见[鉴权与访问面技能](../../.agents/skills/auth-and-site-face/SKILL.md)。

## 后台资源与策略

在后台「资源管理」中维护名称、图标、排序、上级和导航显隐。目录、内部路由和外链都可以没有地址。内部路由和外链留空时保留原类型，无子项时仅显示名称与图标，有子项时可以展开。没有可见子项的目录自动隐藏。

- 内部路由从已注册入口选择。服务端校验方法和路径并解析守卫，只有可导航的 GET 页面能成为链接。隐藏导航不撤销已有授权。
- 外链允许完整的 HTTP 或 HTTPS 地址。可见外链对已登录的后台用户展示，第三方服务独立鉴权。
- 角色和用户只勾选需要的授权资源。父项不会随子项自动获权。共享同一目标的入口共用授权。已经授予的目标需要先撤销授权才能变更。
- `sys_resource` 保存资源，`sys_casbin_rule` 的策略按实际目标与方法执行。内部标识仍用于令牌范围和既有业务契约，浏览器不接收权限码集合。

## 对照真实路由

从[平台接线](../../internal/routers/platform.go)查 API 组上的会话、CSRF 和 Casbin，再看[库存路由](../../internal/module/inventory/http/inventory_router.go)。[库存请求示例](http-and-writes.md#库存原因的读取与写入)区分了这几个入口的响应。

| 入口 | 守卫与授权目标 |
|---|---|
| GET `/admin/inventory/warehouses` | [mw.RouteAuthz()](../../pkg/middleware/authz_meta.go) 直接检查入口自身的 GET 权限 |
| GET `/admin/inventory/settings` | PageAuthz 借用 GET `/admin/inventory/warehouses` |
| GET `/admin/inventory/reasons` | [PageAuthz](../../pkg/middleware/page_authz.go) 检查 GET `/api/inventory/reason/list` |
| GET `/admin/inventory/reasons/new` | PageAuthzAs 显式检查 POST `/admin/inventory/reason/create`，能读列表不代表能打开抽屉 |
| POST `/admin/inventory/reason/create` | [CasbinMiddleware](../../pkg/middleware/casbin.go) 在提交时按实际路径独立检查 POST 权限 |
| GET `/api/inventory/reason/list` | API 组按请求路径和 GET 方法鉴权 |

单个入口按自身授权时用 `mw.RouteAuthz()`。它按含分组前缀的注册模式和方法登记授权目标，参数保留占位符。整组已用 Casbin 和授权元数据统一守卫时无需再逐条挂载。借用其他路径或方法的权限时显式指定目标。复合入口先挂主守卫，再按顺序挂附加守卫，各项都须通过。

故障排查先查当前身份和工程范围，再查实际守卫、授权目标及角色策略。逐个撤销权限，对比入口显隐、打开抽屉与直接提交。401/403 按声明协议处理，局部失败不跳转或返回登录页。令牌调用还要核对 scope 与账号权限的交集。

## 第三方开放 API

第三方带 Bearer 令牌直接访问 HTTP 接口，无需在业务模块中增加 MCP 入口。将对外端点显式挂到 `p.OpenAPI`，用 `.OpenAPI(...)` 声明领域、授权目标与参数。见[页面路由](../../internal/module/page/http/page_router.go)和[网关装配](../../internal/routers/openapi_install.go)。只注册后台页面不会自动开放第三方访问。

先以令牌请求 `GET /api/v1/capabilities.json`，再按可见领域读取 `GET /api/v1/openapi/pages.json` 等[接口说明](../../pkg/middleware/openapi_discovery.go)。可见范围取令牌 scope 与账号权限的交集。发现接口使用项目的 `endpoints` 字段列出端点，接入时按实际响应解析。业务端点仍独立鉴权并校验数据范围。

## 对账与门禁

在隔离配置下按[脚本说明](../../scripts/README.md#巡检与守卫脚本)核对受保护路由、显式目标、仅代调入口和授权目录。另查可导航页面资格。策略种子见[角色策略](../../public/schema/tables/sys_casbin_rule.sql)与[资源](../../public/schema/tables/sys_resource.sql)。

[旧资源转换](../../scripts/merge-admin-resources.sql)仅用于相应旧结构的升级。先核实目标结构、备份与授权，在隔离副本演练。结构水位和词库摘要分开验收，见[数据库指南](database.md)和[词库升级说明](../i18n-l10n-upgrade.md)。

## 访客面 `/api/site/**`

- 访问面与控制面分离：普通访客整页请求不查控制面数据库、不运行 Jet 渲染任意页面文档；明确注册的访客业务端点按自身鉴权、CSRF、限流与模块契约处理。
- 访客会话与后台管理员会话隔离：不得仅按 URL 前缀混用身份。
- 核对 [原生表单](../../pkg/view/ui/src/js/ui/native-form.ts) 与 [请求层](../../pkg/view/ui/src/js/ui/request.ts) 的访客会话声明，分别检验 CSRF 获取与轮换。
- 数据消费者输出 JSON `{code,message,data}` + 真实状态码；实时业务区域只执行固定受控 Jet 模板，不回读页面/区块 AST。
- [采集处理器](../../internal/module/analytics/http/analytics_handle.go)进入后恒回 204，不能据此断言事件已落库。前置拒绝另查[路由](../../internal/module/analytics/http/analytics_router.go)。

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
发布期由 [BuildGuardEntries](../../internal/builder/publish/guard.go) 写出[守卫产物](../../pkg/publish/guard_core.go)：

- `pkg/publish.GuardMetaFileName = "guard.json"`：`Version` / `Type` / `Lang` / `PasswordHash` / `Fingerprint`；
- `GuardPageFileName = "guard.html"`：解锁页模板，`GuardBackPlaceholder` 由回跳路径替换并 HTML 转义；
- `GuardFingerprint(passwordHash)` 绑定密码版本：改密码后旧 cookie 自动失效。

运行时查[访问守卫](../../internal/middleware/builtin/access_guard.go)：

- 受保护目录（含显式 index 路径与内容变体）在会话未解锁时返回守卫页；
- 解锁端点 `AccessUnlockPath = "/access/unlock"`：校验 bcrypt、拒绝开放重定向，写 `gw_access` cookie（12h，最多 20 条路径，签名防篡改）；
- 会员可见页只认已登录的访客身份（登录探测 `SetAccessGuardLoginProbe`）；
- `guard.json` 损坏时 **fail closed**；守卫元数据本身不对外提供；
- 受保护页面响应 `private, no-store`，站点缓存中间件让开（`SiteCacheMiddleware`）。

> 发布期不变量见 [AGENTS.md](../../AGENTS.md) 不变量 1（控制面/访问面分离）与不变量 2（两条发布路径共享同一管线）。

## 验收

```bash
go test ./internal/middleware/builtin -run 'TestAccessGuard|TestAccessCookie|TestAccessUnlock' -count=1
go test ./internal/module/inventory/http -run '^TestInventoryDrawerFailureReturnsActionError$' -count=1
```

守卫单测不含角色策略对账。访客业务、后台资源或令牌权限改动另选对应模块的真实请求和隔离库用例。
