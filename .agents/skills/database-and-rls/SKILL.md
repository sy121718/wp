---
name: database-and-rls
description: 改 go_wp 数据库结构、RLS 工程作用域、事务与分页时使用：schema 分段、model 约束、泛型事务与 pagination.Result。
---

# 数据库与 RLS

## 何时触发

- 新建/修改表、约束、索引、外键、系统数据或模块词条。
- 需要工程作用域（RLS）、事务边界、行锁或原子更新。
- 需要后端分页（count/limit/offset）或统一分页容器。

## 先读

- [AGENTS.md](../../../AGENTS.md)「数据库」「写操作」。
- [docs/guide/database.md](../../../docs/guide/database.md)。
- `pkg/rls/rls.go`、`pkg/database/tx.go`、`pkg/pagination/`。

## 操作清单

1. 表结构只改 `public/schema/tables/<表>.sql`，按段序：`pre → ddl → constr → idx → fk → comment → data`。
2. 系统数据写 `data` 段；业务数据不进 schema；**系统词条默认源只维护在 `public/lang/{zh-CN,en-US}/<module>.json`**（`public/schema` 不承载 `sys_i18n` 数据）。
3. 单体默认站点与模板：`public/schema/defaults.sql` 在启动期幂等执行——若 `projects` 为空自动创建唯一默认本站（`00000000-0000-0000-0000-000000000001`「默认站点」）并补齐 5 套默认内容模板。改动 `public/schema/**` 后，已有本地库执行 `bash scripts/schema-adopt.sh --db <库> --refresh --apply` 刷新水位。
4. model 只写列名与约束语义，**不写列型**：
   ```go
   ID string `gorm:"column:id;primaryKey"`
   ```
5. 工程内读写一律包 RLS：
   ```go
   err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
       return tx.Model(&Row{}).Limit(limit).Offset(offset).Find(&rows).Error
   })
   ```
   事务内补作用域用 `rls.ScopeTx(tx, projectID)`。
   - **生产模式强制 RLS 身份校验**：`server.mode=release` 下未开启 `require_rls_role` 会直接拒绝启动，连接身份是超级用户 / `BYPASSRLS` 同样由启动探针拒绝；运维/迁移连接须显式设置 `database.allow_rls_bypass_in_release=true`（配 `require_rls_role=false`）。
6. 多写同事务：`database.WithTx[R]` 或 `rls.InProjectScopeTx[R]`；传 tx 的方法以 `Tx` 结尾。
7. 读-改-写用行锁或原子 SQL；批量要么全成要么全败，拒绝时把可定位数据放 `data.items`。
8. 后端分页：`ParsePageParams` → `ClampPage` → `PageOffset`（或 `pagination.Slice`）。
9. 列表返回统一容器：
   ```go
   type PageResp struct {
       Rows []*RowResp
       pagination.Result[*RowResp]
   }
   ```
   它满足 `pkg/view.PageList`，渲染时自动注入 `Pagination`。
10. 时间列 `create_time/update_time`、业务时刻 `*_at`、软删除 `deleted_at`，统一 `timestamptz`。
11. 高并发编号与高频查询索引：并发递增编号优先使用 PostgreSQL Sequence（如 `livechat_conversations` 会话序号序列）替代应用层 `MAX()+1`；高频限流或热点条件查询（如 `site_form_submissions` 按 IP 限流）须配齐对应组合索引。
12. 审计与敏感字段：`sys_audit_logs` 记录后台写操作审计；系统配置变更审计（`setting_audit_logs`）由 `sysconfig_audit_model.go` 对 `*_enc` / `token` / `secret` / `password` 自动脱敏为 `[REDACTED]`。
13. 评论与评分聚合：`comments` 与 `product_ratings` / `product_settings` 联动维护商品评分汇总、已购认证与多语言维度，禁止在模板侧二次计算。

## 边界红线

- 不新增逐版本迁移链；改结构直接改表文件。
- 裸 SQL（`Raw/Exec`）只减不增；JSON 只经 `pkg/jsonx`。
- 跨模块不读别人的表；聚合口径在多语句间必须一致。
- 金额求和、库存合计、数据库筛选/count 归 service；页码窗口/金额显示归模板。
- 禁止 `service` 拼裸列名 `map[string]any`（如 `map[string]any{"status": ...}`）调用 `model` 泛 `Update(map)`；固定列更新一律下沉为 `model` 语义写原语（如 `MarkVariantFailedTx`、`MarkVariantReadyTx`、`UpdateAttachmentStatusTx`），并随之收缩或删除泛 `Update(map)`（`content`/`project`/`skill` 明确设计的动态 JSONB 业务字段除外）。
- `model` 与 `service` 写原语收敛后必须跑 `bash scripts/check-service-db-boundary.sh`。

## 验收

```bash
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run <Case>   # 真实 PG，按用例下探
go test ./public/test/architecture -run 'TestModelGormTags|TestRawSQL|TestTxBoundary'
bash scripts/check-service-db-boundary.sh
bash scripts/check-i18n-keys-seeded.sh
```
