---
name: writing-gowp-modules
description: 新增或扩展 go_wp 业务模块：目录六件套、单一 Deps、contract=dto 别名、组合根显式接线与边界红线。
---

# 编写 go_wp 模块

## 先读

- [AGENTS.md](../../../AGENTS.md)「分层判据」「架构不变量 8/9」。
- [docs/guide/modules.md](../../../docs/guide/modules.md)、[internal/module/CLAUDE.md](../../../internal/module/CLAUDE.md)。
- 装配样板：[inventory_router.go](../../../internal/module/inventory/inbound/http/inventory_router.go)。

## 操作清单

1. **目录六件套**：`contract/ dto/ enums/ model/ service/ inbound/http/`，按需加 `inbound/mcp`、`inbound/tasks`、`outbound/`。
2. **契约直透**：`contract` 只放接口与 `type X = dto.X` 类型别名，禁止复制结构体与逐字段转换（`TestContractStructsAliasDTO`）。
3. **单一 `<Mod>Deps` 与入口四件套**：
   - `Deps` 直接声明 `Platform *platform.Platform` 与跨模块窄契约接口（不 import 他模块 `service`/`model`）；
   - `inbound/http/<mod>_router.go` 暴露 `New<Mod>Module(d)`、`Link(d)`（晚接关键依赖缺失须 fail-closed）、`Setup()`、`Tasks()` 与 `Manifest() modulekit.Manifest`；
   - 在 `internal/routers` 按依赖顺序显式装配（不反射、无全局单例）。
4. **路由、数据与权限**：
   - 同一模块一个主 Handle，按协议链注册 `.Page()` / `.Fragment()` / `.JSON()` / `.Stream()`；非 CRUD 动作拆 `<subresource>_handle.go`，列表流式导出复用 `pkg/utils/export` 拆 `*_export_handle.go`。
   - 表放 `public/schema/tables/<mod>.sql`，词条放 `public/lang/{zh-CN,en-US}/<mod>.json`（`go run ./cmd/lang-seed --accept --write`），权限登记 `sys_permission.sql` / `sys_casbin_rule.sql`（及 `sys_menus.sql`）。

## 边界红线

- **分层与数据访问**：`service` 不持 `*gorm.DB`、不取词、不拼 HTML；跨模块一次性批量取数本地计算（`ByIDs`/`ListAllBasic`，Fetch-First），单 `Service` 对同一下游 `contract` 字段 ≤ 2，不建假 `outbound` 二传手。
- **类型复用**：请求/列表行与 `dto` 同形状时 `service` 直接复用 `dto`；仅当存在真实语义差异或加工转换（如掩码、外部解码、领域行为）时另建类型，替换后立即删除零引用旧类型。
- **运行态与高并发**：业务时间用 `clock.Now(ctx)`，同请求复用查用 `reqscope.Once`；敏感配置加密存库并在缓存失效后经 `onChanged` 热刷新；公开高并发写入口配齐 PG Sequence/路径锁、`pkg/crypto/password.go` 限流与 429 速率限制。

## 验收

```bash
go build ./internal/module/<mod>/...
go test ./internal/module/<mod>/... ./public/test/<mod>/feature -run <Case>
go test ./public/test/architecture -run 'TestContractStructsAliasDTO|TestModule|TestCrossModuleOutbound|TestServiceDownstreamContractFieldCap'
bash scripts/check-contract-deps.sh && bash scripts/check-permission-gaps.sh
```
