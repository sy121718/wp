# 二开快速上手（Quickstart）

> 下面三个高频配方直接对应当前仓库的自动化脚手架与门禁；详细规则见 [`AGENTS.md`](../AGENTS.md) 与 [`docs/framework-contracts.md`](framework-contracts.md)。
>
> 按主题查完整开发手册见 [`docs/guide/README.md`](guide/README.md)（模块装配 / 数据库与 RLS / 写端点 / 鉴权与访客面 / 可视化与发布 / 测试与门禁）。

## 配方 1：新增一个可视化组件

1. 运行脚手架生成组件目录（加 `-interactive` 可带交互 JS）：
   ```bash
   go run ./cmd/make-component mycard -interactive
   ```
2. 编辑 `pkg/builder/components/mycard/` 下的 `.go` / `.jet` / `.css` 与测试，并在 `public/schema/tables/sys_i18n.sql` 补齐词条。
3. 重新生成组件注册表与前端资产并验证：
   ```bash
   go generate ./pkg/builder/... ./internal/builder/...
   go run ./cmd/assetbuild
   go test ./pkg/builder/components/mycard/... ./pkg/builder/...
   ```

## 配方 2：给模块新增一个跨模块依赖

1. 在**消费方**（例如 `product` 或 `order`）定义一个只包含所需方法的窄接口（或复用提供方 `contract/` 里的 `ProjectLister` / `ProjectIDs` 等窄接口）。
2. 在消费方 `inbound/http/<mod>_router.go` 的 `<Mod>Deps` 结构体加 1 个字段，并传给 `service`。
3. 在 `internal/routers/install_*.go`（或 `install_wiring.go` 的 `linkModules`）把上游服务赋值传入。
4. 运行编译与架构审计确认无环边/越界：
   ```bash
   go test ./internal/routers/... ./public/test/architecture/...
   ```

## 配方 3：新增一个后台管理页面（照 `masterdata` 模式）

> 新模块可先用 `go run ./cmd/make-module <name>` 生成标准六件套、后台模板桩与 schema/词条分片；再按下面步骤接组合根与权限。

1. 在 `internal/module/<mod>/dto/` 定义强类型 `Query` 与 `*PageResp`，在 `internal/templates/admin/<mod>/` 新增 Jet 模板（文案直接用 `t("key", "中文兜底")`）。
2. 在 `internal/module/<mod>/inbound/http/` 建页面 handler，使用 `binding.ParseQuery[T]` + `projectcontract.PickSelected` 选工程，调 `pageview.RenderPage(c, Tpl, data)`。
3. 在 `<mod>_router.go` 的 `Setup` 挂 `adminPages.GET("/...", mw.PageAuthz("/api/..."), h.Page)`，并在 `public/schema/tables/sys_permission.sql` / `sys_casbin_rule.sql` / `sys_menus.sql` 补权限与菜单行。
4. 验证页面渲染与权限对账：
   ```bash
   go test ./internal/module/<mod>/... ./public/test/<mod>/...
   ```

> 页面里的列表壳、表单壳、字段、抽屉、空态、分页与徽标一律按部件手册写：
> [后台 UI 部件手册](ui-components.md)。黄金样板是 `masterdata`（列表）与
> `inventory` 变动原因 / 仓库抽屉（表单与抽屉）。
