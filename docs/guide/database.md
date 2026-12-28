# 数据库结构、工程隔离、事务与分页

结构与字段约定、跨表边界和分页结果见[数据库与 RLS 技能](../../.agents/skills/database-and-rls/SKILL.md)。这里用实际读写路径说明如何确认数据归属和事务范围。

## 结构与水位

以[库存变动原因表](../../public/schema/tables/inventory_change_reasons.sql)为例，从表文件查看列、索引、约束、策略和系统数据，再从[库存声明](../../internal/module/inventory/inbound/http/inventory_router.go)确认所属模块。结构改在 `public/schema/tables/<表名>.sql`，不在 Model 声明列型，不用 AutoMigrate 或增加隐式 Model Hook。

[装载器](../../public/schema/schema.go)用 walkStructure 按阶段处理全部表的结构，用 [order.txt](../../public/schema/order.txt) 排列系统数据。已有相同摘要时仍执行 [defaults.sql](../../public/schema/defaults.sql)，不重放结构与系统数据。水位不匹配或非空库没有水位时，先核对实际结构，再按[现有库接入](../../scripts/README.md#结构与现有库接入)处理。词条默认源另走[词库升级](../i18n-l10n-upgrade.md)。

## 工程作用域

- 从可信请求上下文和已授权工程开始。只有 ID 且上层确实无法给出工程时，才在已知候选范围内用 [LocateProject](../../pkg/rls/locate.go) 逐个切换作用域做轻量点查。命中仍需核验实际权限与站点归属。
- [InProjectScope 与 InProjectScopeTx](../../pkg/rls/rls.go) 将工程作用域设在事务内。已有事务用 ScopeTx 明确设置，同工程嵌套复用，禁止跨工程复用。用[嵌套测试](../../pkg/rls/rls_scope_ctx_test.go)检查连接和工程变化，真实行可见性再用非绕过角色在隔离库验证。
- [release 配置](../../config/snapshot.go)要求业务连接启用 `database.require_rls_role`，用[启动探针](../../pkg/database/database.go)核查当前角色。仅迁移、运维管理连接可显式声明 `allow_rls_bypass_in_release=true` 且 `require_rls_role=false`，会记录警告。不要用管理连接证明隔离有效。

## 核对写事务

[库存服务 CreateReason](../../internal/module/inventory/service/inventory_change.go)选定事务边界，用 ScopeTx 指定工程，将同一个 tx 传给[库存模型 CreateReasonTx](../../internal/module/inventory/model/inventory_change_model.go)。核对业务校验、竞争写入和回滚后状态。固定列更新需要写零值时用语义明确的列映射或 Select，避免结构体更新跳过零值。

需要返回结果时，工程内看 InProjectScopeTx，通用事务看 [database.WithTx](../../pkg/database/tx.go)。回调失败时不交付半成品结果。已有事务不能重新指定隔离级别或只读选项。

- 显式传事务句柄时，Model 的写原语用 `…Tx`，不自行开启第二个事务。
- 依赖上下文传递时，回调里沿 `tx.Statement.Context` 传递。通过 [ActiveTx、DB 与 Query](../../pkg/database/tx_ctx.go) 核对 Model 最终拿到的连接。继续传外层请求上下文可能使查询退回默认连接。
- 同一事务内按序访问数据库。需要回滚时放弃的轻量任务用[提交后回调](modules.md#并发与提交后任务)，持久化副作用按[业务一致性](../../.agents/skills/business-consistency/SKILL.md)核对幂等、重试和恢复。

## 分页

从[库存变动分页](../../internal/module/inventory/service/inventory_change.go)的 ListMovementsPage 查筛选和分页，再从 [Model](../../internal/module/inventory/model/inventory_change_model.go) 核对计数与行查询。用空集、单页、跨窗口、越界请求比对总数、页码和实际明细。[分页部件](../../pkg/view/ui/templates/admin/partials/pagination.html)按给定参数生成入口，切页保留筛选。

## 定向验证

```bash
go test ./pkg/rls -run 'TestInProjectScopeReusesSameProjectTx|TestInProjectScopeRejectsCrossProjectNesting' -count=1
go test ./pkg/database -run 'TestDBPrefersActiveTx|TestWithTxRunsAfterCommitOnSuccess|TestWithTxDiscardsAfterCommitOnFailure' -count=1
go test ./public/test/architecture -run 'TestNoAutoMigrateInInternal|TestNoNewGORMModelHooks|TestModelMustNotDeclareInferableColumnType|TestServiceWritePathsHaveTransactionBoundary' -count=1
```
