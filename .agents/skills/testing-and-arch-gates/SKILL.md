---
name: testing-and-arch-gates
description: 为 go_wp 改动补测试或排查 public/test/architecture 与 scripts/check-*.sh 门禁失败时使用：分层选择、定向命令与报错定位。
---

# 测试与门禁排错

## 何时触发

- 新增功能需要单测/feature 测试。
- 架构门禁或 `check-*.sh` 报红，需要定位与修复。
- 准备收尾验收，不知道跑哪些命令。

## 先读

- [AGENTS.md](../../../AGENTS.md)「测试」「门禁」「流程」。
- [public/test/CLAUDE.md](../../../public/test/CLAUDE.md)。
- [docs/guide/testing-and-gates.md](../../../docs/guide/testing-and-gates.md)。

## 选层

| 目标 | 放哪 |
|---|---|
| 纯逻辑/装配/DTO 校验 | `internal/module/<mod>/...` |
| 页面真实渲染 | `internal/templates/...`、`public/test/viewtest` |
| 真实 DB 链路 | `public/test/<mod>/feature`（`support.NewMigratedPGTestDB(t)`） |
| 分层/形状/契约 | `public/test/architecture`（纯静态） |

- 不为旧断言弯曲业务；先改实现，再按新契约更新测试。
- 表结构来自 `public/schema`，禁止手抄 `CREATE TABLE`。
- 无外部中间件测试优先使用内置内存替身：`cache.UseMemory(t)`、`queue.UseMemory(t)`（含 `Drain(ctx)`）、`mailer.NewMemorySender()`、可控时钟 `clock.NewFake(t0)`。
- PG 不可用 `t.Skip`，不要 mock 掩盖。
- 断言等式；错误断言状态码 + 对外文案且不含内部原文；页面断言真实 HTML 片段。

## 常用命令

```bash
# 按批验证节奏：模块代码一次改完 → 统一改测试 → go build ./internal/module/<mod>/... → 模块单测 → feature -run 定向 → 收尾该模块 feature 整包一次
# 日常不顺手跑全量 go test ./...；涉及 model/service 边界改动补跑 bash scripts/check-service-db-boundary.sh
# 本地低并发执行重型命令可加 GOMAXPROCS=2 nice -n 15（多包测试加 -p 1）

# 开发期：只跑相关包/用例
go build ./internal/module/<mod>/...
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run 'TestA|TestB'
go test ./public/test/architecture -run 'TestContractStructsAliasDTO'

# 收尾：每个 feature 包整包一次
go test ./public/test/<mod>/feature

# 全量（用户明确要求时）
bash scripts/check-all.sh            # 含 go vet 与 workbench
bash scripts/check-all.sh --with-db
```

## 高频门禁定位

| 门禁 | 首查 |
|---|---|
| `TestDTO*` | 文件名/结构是否符合 `<mod>_req.go` / `<mod>_resp.go` |
| Controller 形状/语句数 | handler 是否超 6 语句、方法超 60 行；取数下沉 service |
| `check-write-attributes.sh` | 写表单是否唯一 hx 方法 + 非空 target/swap；旧 data-write-* |
| `check-htmx-api.sh` | v2 属性/驼峰事件/未登记 hx-* |
| `check-i18n-keys-seeded.sh` | key ≤15 字符、zh-CN + en-US 成对、无动态拼接 |
| `TestRawSQL` | 新增 `Raw/Exec`（只减不增） |
| `TestTxBoundary` | 两次以上写入是否同一事务 |
| `TestModelGormTags` | model tag 是否写了列型 |
| `TestTemplatesDoNotComputeMoney/Accumulate` | 模板里是否做金额/求和 |
| `TestAdminReadonlyTablesHideActionsAndChecksAcrossDomains` | 后台列表在无写权限时是否隐藏 `col-actions` / `col-check` / 批量条并动态对齐空态 `colspan` |
| `TestAdminTemplateWriteActionsRequireAuthz` / `TestAdminWriteShellAllowedTrueOnlyOnWriteGatedTemplates` / `TestAdminTemplatesForbidPermCodes` | 后台模板写动作是否全量经 `canAccess` 门控、读门禁页是否误写 `allowed=true`、是否残留旧权限码（`data-perm`/`hasPerm`/`perm=`） |
| `admin_ui_defect_regression_test.go`（`TestTemplatesDoNot*` / `TestDrawerFragments*`） | 模板是否拼接裸 query、双重 `safeURL(route(...))`、`sprintf` 数字动词或抽屉缺少根标记/含禁标签 |
| `TestControlPlaneHasNoInlineStyle` | 控制面模板是否出现 `style=` / `<style>` 内联样式（CSP 禁用 `unsafe-inline`） |
| `TestNoDanglingDocsPointers` / `TestDocsPointerGateCatchesRelativeMarkdown` | `docs/*.md` 及 Markdown 相对链接是否存在死指针 |
| `TestHTTPClientSafetyRejectsUnlistedCustomTransport` | 出站 HTTP 客户端自定义 Transport 是否在白名单内 |
| `TestIframeSandboxGate` | 编辑器画布 `iframe` 沙箱边界与白名单是否被破坏 |
| `TestCrossModuleOutboundAllowlist` / `TestServiceDownstreamContractFieldCap` | 是否偷建假 `outbound` 二传手，或单 Service 持有超 2 个下游 contract 字段 |
| `check-contract-deps.sh` | contract 是否反向依赖 builder/core |
| `TestContractStructsAliasDTO` | contract 是否复制 dto 结构体 |
| `check-empty-state-table-head.sh` | 空态是否吃掉表头（空态整行进 tbody） |
| `check-permission-gaps.sh` | 路由 ↔ 策略/权限目录是否对齐 |
| `check-write-fields.sh <mod>` | 先 `go run ./cmd/write-contracts`，再对字段名 |
| `check-ts-typecheck.sh` | 前端 TS 严格类型检查（`tsgo`/`tsc` 零诊断，禁止 `as any` / `@ts-ignore`） |
| `check-automation-canvas-js.sh` | 营销自动化画布 6 模块、无 `location.reload`、保存/布局端点各 1 处、自上而下树状纯函数布局 |
| `go run ./cmd/jetcheck -dir pkg/view/ui/templates -lang-dir=` | Jet 模板渲染字段类型与绑定静态检查 |
| `go run ./cmd/assetbuild -check` | TS/CSS 源文件与 `.js`/`.min.css`/`.gz` 嵌入产物是否一致 |
| `TestSidebarFocusVisibleAndReducedMotion` | `theme.css` 首个 `@media (prefers-reduced-motion: reduce)` 块须包含 `.subnav`/`.rail`/`.tree-toggle .caret` |
| `scripts/build-pgo.sh --check` | PGO 生产构建脚本自检与基准覆盖 |

## 排错顺序

1. 读失败信息里的文件与判据，不先改测试。
2. 判断「实现未迁移」还是「判据过期」：前者修实现；后者按证据更新判据并说明。
3. 只跑失败用例；修好后该包再跑一次。
4. 收口：反查过期注释、重复实现与形状漂移。

## 验收（按改动面）

```bash
go build ./...
go test ./internal/module/<mod>/... ./public/test/<mod>/feature -run <Case>
bash scripts/check-no-internal-error-leak.sh
bash scripts/check-service-db-boundary.sh
```
