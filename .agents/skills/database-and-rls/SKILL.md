---
name: database-and-rls
description: 设计 go_wp 表结构、模型查询、事务、分页与工程作用域，核对 RLS 和跨站点数据隔离。
---

# 数据库与 RLS

## 从表归属和查询范围入手

沿 `public/schema/` 的表定义找到所属 model，确认实际过滤条件、约束和引用方。结构调整分别考虑空库载入与存量数据。核验现有结构和登记水位是不同动作，修改表定义不自动授权改库或刷新水位。

先分清全局共享、经营主体所有权、工程经营与站点投放。共享原稿及必要关联资料、仓储资源以本域实体的主体归属为真源；未迁移实体仍按工程隔离，不能推断历史主体。同主体仍需明确的成员、资源能力与目标站点授权。看到 `project_id` 时查它用于隔离还是筛选，再核对授权入口和策略。

按使用场景核对批量投影、分页总数和聚合粒度。对照空集、末页与越界时返回的实际行。索引看查询表达式、排序和执行计划。

## 沿同一连接验证写入

- 从 service 的事务边界追踪每个 model 调用实际收到的句柄，检查嵌套路径是否退回原连接。多行写入比较各入口的锁顺序，并发时按实际更新行核对计数。
- 用 [ProbeIdentity](../../../pkg/rls/identity.go) 核对实际角色的超级用户和 BYPASSRLS 标记。表属主还要查目标表的 FORCE ROW LEVEL SECURITY，探针只统计属主表数量。跨工程隔离与同工程跨站点筛选分别取证。
- 用隔离数据库构造会越界的数据和中途失败的写入，另开事务读回最终状态。角色绕过策略时明确哪些行为仍无证据。

按[词库升级流程](../../../docs/i18n-l10n-upgrade.md)操作前，从实际连接读取 `current_database()`，核对环境覆盖和已授权目标。用同一版本先做文件检查和只读对账，确认变化范围后再接受摘要并同步。保留计数、版本和复核结果，分开判断结构水位与词库摘要。

## 结构与隔离

- [public/schema](../../../public/schema/schema.go) 维护终态，不新增逐版本迁移链，base.sql 放全局对象，一表一文件按 `-- @phase pre|ddl|constr|idx|fk|comment|data` 分段，由 `schema.Apply` 排序。权限、菜单、字典与默认配置写 data，装载时关闭用户触发器。系统数据按 order.txt 装载，恢复触发器后写水位。每次成功执行末尾用 defaults.sql 按工程补齐默认内容模板。业务数据与[系统词条](../i18n-and-copy/SKILL.md)不写入表文件。
- 空库一次事务建表并写 `sys_baseline`，已有同摘要水位只跳过建表与系统数据重放，摘要不同拒绝重放。存量库用 [schema-adopt.sh](../../../scripts/schema-adopt.sh) 默认只核验。工程 RLS 先包 `pkg/rls.InProjectScope`；主体资源须独立主体作用域并重验实际授权，不回退工程权限、不放宽异工程事务拒绝。再换非超级且无 BYPASSRLS 的连接角色，最后启用 `require_rls_role=true`。作用域设置不等于权限证明；验证跨主体与同主体不同授权，不能以超级用户测试证明 RLS。
- 对外实体用应用生成的 UUID，内部流水与字典用 bigint identity，只增分区流水用 UUIDv7。新表 `create_time/update_time`，业务时刻 `*_at`，软删除 `deleted_at`。用 timestamptz 和 time.Time，外部 JSON 用 `utils.JSONTime` 给 Unix 毫秒。model 不声明列型，裸 SQL 只减不增，JSON 只用 `pkg/jsonx`。
- 一次用户操作多处持久化必须同事务，service 决定边界，model 的 `…Tx` 接同一 tx 不自开。带返回值用 `rls.InProjectScopeTx[R]` 或 `database.WithTx[R]`。读改写用行锁或原子 SQL。`tx_boundary_scan_test.go` 只作筛查，核对[回滚与外部补偿](../business-consistency/SKILL.md)。

## 查询与分页

同模块 model 可直接 JOIN，轻量 Basic 读口与重列表、聚合 SQL 分开。跨模块走批量契约，只有商品模块两处列表只读例外，不扩展到写入或其他用途。

- [公开目录](../../../internal/module/product/model/product_public_catalog.go) 关联 `presentation_instances` 和 `presentation_publications`，单语句收敛有效发布候选并分页。
- [发布记录](../../../internal/module/product/model/publish_record_page.go) 另读 `presentation_artifacts`，同一语句快照完成商品筛选、精确 total、越界夹页及多实例多语言明细。

service 归一条件、页码和每页条数，以[共享分页](../../../pkg/pagination/pagination.go) `NewPage` 或 `NewResult` 确定范围并交付总数、总页数、当前范围、前后页、窗口与省略位置、当前项、可用状态和目标参数。model 按相同条件计数与取数。模板给[公共分页](../../../pkg/view/ui/templates/admin/partials/pagination.html)路径和参数名，沿用筛选直接遍历。控制器、DTO 方法、视图与浏览器不重算或补查，不由业务 Go 拼界面链接。
