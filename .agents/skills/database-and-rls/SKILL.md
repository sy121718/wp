---
name: database-and-rls
description: 修改 go_wp 数据库表结构、RLS 工程作用域、事务、高并发索引与分页：schema 分段、model 约束、泛型事务与 pagination.Result。
---

# 数据库与 RLS

## 先读

- [AGENTS.md](../../../AGENTS.md)「数据库」。
- [docs/guide/database.md](../../../docs/guide/database.md)。
- `pkg/rls/rls.go`、`pkg/database/tx.go`、`pkg/pagination/`。

## 核心规则

1. **Schema 唯一来源**：
   - 一表一文件 `public/schema/tables/<表>.sql`，分段顺序：`pre → ddl → constr → idx → fk → comment → data`（不写逐版本迁移链）。
   - 系统词条唯一默认源在 `public/lang/{zh-CN,en-US}/<module>.json`，不进 schema；改表结构后本地库执行 `bash scripts/schema-adopt.sh --db <库> --refresh --apply`。
2. **Model 与写原语**：
   - Model tag 只声明列名与约束，**不写列型**（`TestModelGormTags`）；时间列统一 `timestamptz`（`create_time/update_time`、`*_at`、`deleted_at`）；JSON 统一走 `pkg/jsonx`；裸 `Raw/Exec` 只减不增。
   - 基础写原语按语义拆分（`CreateTx`/`CreateBatchTx`/`PatchTx`/`DeleteTx`/`DeleteBatchTx`），固定列更新下沉为语义写原语，禁止 `service` 拼裸列名 `map[string]any` 调泛 `Update(map)`（动态 JSONB 字段除外）。
   - 本模块内多表鼓励 SQL `JOIN`；**跨模块禁止直连或 `JOIN` 他表**，一律走对方 `contract` 批量取数。
3. **RLS 与事务**：
   - 工程内读写必包 `rls.InProjectScope` / `rls.InProjectScopeTx[R]`（事务内补作用域用 `rls.ScopeTx`）；`server.mode=release` 启动探针强制校验非超管 RLS 角色。
   - 多写同事务用 `database.WithTx[R]` / `rls.InProjectScopeTx[R]`，接 `tx` 的方法以 `Tx` 结尾、不自开事务；读-改-写用行锁或原子 SQL。
4. **高并发与分页**：
   - 并发递增编号用 PostgreSQL Sequence 替代应用层 `MAX()+1`；高频按 IP/时间窗口限流或热点过滤必建组合索引。
   - 后端分页走 `ParsePageParams → ClampPage → PageOffset`，返回嵌入 `pagination.Result[T]` 的列表结构（自动满足 `view.PageList`）；统计/金额求和归后端，页码窗口与金额显示归模板。

## 验收

```bash
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run <Case>
go test ./public/test/architecture -run 'TestModelGormTags|TestRawSQL|TestTxBoundary'
bash scripts/check-service-db-boundary.sh && bash scripts/check-i18n-keys-seeded.sh
```
