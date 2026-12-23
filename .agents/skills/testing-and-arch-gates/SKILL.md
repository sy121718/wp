---
name: testing-and-arch-gates
description: 为 go_wp 改动补测试或排查 public/test/architecture 与 scripts/check-*.sh 门禁失败：选层、定向命令与高频门禁定位。
---

# 测试与门禁排错

## 选层与原则

| 目标 | 位置 |
|---|---|
| 纯逻辑 / 装配 / DTO 校验 | `internal/module/<mod>/...` |
| 页面与模板真实渲染 | `internal/templates/...`、`public/test/viewtest` |
| 真实 PG 业务链路 | `public/test/<mod>/feature`（`support.NewMigratedPGTestDB(t)`） |
| 分层 / 形状 / 契约静态门禁 | `public/test/architecture` |

- 表结构来自 `public/schema`（不手抄 `CREATE TABLE`），PG 不可用时 `t.Skip` 不 mock；无外部中间件优先用内存替身：`cache.UseMemory(t)`、`queue.UseMemory(t)`、`mailer.NewMemorySender()`、`clock.NewFake(t0)`。
- 先改实现再按新契约更新测试；按批验证节奏：改模块 → 改测试 → `go build ./internal/module/<mod>/...` → 模块单测 → `feature -run` 定向 → 模块 feature 整包（日常不顺手全仓 `go test ./...`）。

## 高频门禁速查

| 门禁 | 排查要点 |
|---|---|
| `TestDTO*` | 文件名须为 `<域>_req.go` / `<域>_resp.go` |
| `TestContractStructsAliasDTO` | `contract` 须用 `type X = dto.X` 别名，禁复制结构体 |
| `TestCrossModuleOutboundAllowlist` / `TestServiceDownstreamContractFieldCap` | 禁假 `outbound` 二传手；单 Service 对同一下游 contract 字段 ≤ 2 |
| `TestModelGormTags` / `TestRawSQL` / `TestTxBoundary` | model 不写列型、不增 `Raw/Exec`、多写同事务 |
| `TestAdminTemplate*`（`template_authz_gate_test.go`） | 写动作须 `canAccess` 门控、读门禁页禁 `allowed=true`、禁残留权限码 |
| `TestControlPlaneHasNoInlineStyle` | 控制面模板零 `style=` / `<style>` |
| `TestHTTPClientSafetyRejectsUnlistedCustomTransport` / `TestNoBareHTTPClient` | 外部 HTTP 请求须用 `pkg/httpclient` 安全 Transport |
| `check-write-attributes.sh` / `check-htmx-api.sh` / `check-write-fields.sh` | 写表单单 `hx-*` + target/swap；先 `go run ./cmd/write-contracts` |
| `check-i18n-keys-seeded.sh` | key 为 1–15 字符扁平 ASCII，zh-CN / en-US 成对 |
| `check-permission-gaps.sh` | 后台路由与 `sys_permission.sql` / `sys_casbin_rule.sql` 对齐 |
| `check-service-db-boundary.sh` | `service` 不拼裸列名 `Update(map)`、不持 `*gorm.DB` |
| `go run ./cmd/assetbuild -check` / `check-ts-typecheck.sh` | TS 零诊断、嵌入静态产物与源码一致 |

## 常用命令

```bash
go build ./internal/module/<mod>/...
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run '<Case>'
go test ./public/test/architecture -run '<Gate>'
bash scripts/check-all.sh            # 明确需要全量门禁时（--with-db 含数据库组）
```
