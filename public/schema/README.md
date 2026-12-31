# public/schema

数据库结构的唯一来源。一表一文件，改结构直接改表文件，不再追加逐版本迁移。

## 结构

- `base.sql`：扩展（`ext_shared` / `pg_trgm`）、schema、触发器函数、`sys_baseline` 水位表。
- `defaults.sql`：启动期补齐脚本，给每个工程补 product / article 默认内容模板（等价旧 seed 085/159）。不是表数据段，不参与 order.txt。
- `tables/<表>.sql`：一张表的全部 DDL 与系统数据，按 `-- @phase` 分段：
  `pre`（序列）→ `ddl`（建表）→ `constr`（约束/触发器/策略）→ `idx`（索引）→
  `fk`（外键）→ `comment`（注释）→ `data`（系统数据）。
- `order.txt`：系统数据装载顺序；只列有 data 段的表，父表在前。

`schema.Apply` 按固定段序执行：全部表的 pre → ddl → constr → idx → fk → comment，再按
`order.txt` 装数据，最后写 `sys_baseline` 水位。系统数据装载期 `SET LOCAL session_replication_role = replica`，
避免插入触发业务写入；该设置需要管理连接权限。

## 水位

- 空库：一次事务建完并写 `sys_baseline(version, manifest_sha256, note)`。
- 同摘要：不重放结构与系统数据，但仍执行 `defaults.sql`（给新工程补默认模板）。
- 摘要不符或已有表但没有水位：**拒绝执行**，提示走 `scripts/schema-adopt.sh`。历史结构不可可靠回退，不能在存量库上重放。
- 现有库接入：`bash scripts/schema-adopt.sh --db <库> [--refresh] --apply`，默认只核验（混库、结构、必需业务键）。

## 既有订单权益核对

已有 `order_benefit_facts` 的库先备份、停写，在副本完成结构同步后，用能核验全部行的管理连接执行一次 `psql -X -v ON_ERROR_STOP=1 -d <库> -f scripts/reconcile-order-benefits.sql`。
新增的 `orders.has_benefit_fact` 列对尚未核对的旧订单保留 NULL。脚本只处理这些旧订单，以原卡扣款、实际积分批次、已归因的佣金和登录者购买的对应文库商品确认资格，不为缺少凭证的订单补发权益。核对异常整批回滚，重复执行不会覆盖新订单的开关记录。
核对前后检查退款、积分、佣金与文库访问，再按上节核验水位。脚本不会开启工程或站点功能。

## 后台资源合并

旧库先备份、停写并在副本上运行 `psql -X -d <库> -f scripts/merge-admin-resources.sql`。
脚本把菜单、操作与授权目录合并为 `sys_resource`，删除已退役的入口及其策略，保留有效授权目标和方法。
旧 iframe 或无法确定授权目标的记录会使事务回滚。核对自定义入口后，用 `scripts/check-permission-gaps.sh`
和 `scripts/check-menu-page-binding.sh` 对照实际路由。转换不会修改结构水位，核验并刷新水位仍按上节执行。

## 系统数据范围

只放启动与界面必需的系统数据：`sys_resource` /
`sys_casbin_rule` / `sys_dict` / `sys_area` / `sys_config` / `sys_admin` / `sys_i18n_revision`、
字典 `inventory_change_reasons`、系统邮件模板 `mail_templates`、showcase `blueprints` / `blueprint_versions`。
业务数据（订单、商品、会员、邮件联系人、访问流水等）不在这里，对应表只保留 DDL。

`sys_i18n_revision` 的系统数据只初始化修订号。种子摘要和首次分类时间由[词库同步流程](../../docs/i18n-l10n-upgrade.md)登记，结构核验不会接受或替换词库摘要。

## 重新生成

生成器只用于首次切分与漂移核对，日常改结构直接改表文件。

```bash
# 1. 在临时空库载入当前 public/schema
createdb wp_schema_tmp
GOWP_DATABASE_DBNAME=wp_schema_tmp go run ./cmd -migrate-only

# 2. 从临时库切分（必须显式 -db；不要指向业务库）
go run ./cmd/schema-split -db wp_schema_tmp

# 3. 校验与接入
go test ./public/schema/
go run ./cmd/schema-digest
bash scripts/schema-adopt.sh --db wp --refresh --apply
dropdb wp_schema_tmp
```

生成物含时间戳与序列当前值，重生成后摘要会变；确认差异后刷新业务库水位。测试不跑迁移链：
`support.NewMigratedPGTestDB` 克隆的模板库由 `schema.Apply` 建。

### 主体授权前置

完整 `Apply` 必须由具备创建角色、转移函数属主及全局结构安装能力的管理连接执行（建议超级管理连接）。base.sql 严格核验独立 `businessentity_checker`：NOLOGIN/NOSUPERUSER/NOBYPASSRLS/NOINHERIT、无角色成员关系；属性冲突直接失败。安装在事务内短暂授予 public CREATE 以转移函数属主，随后撤销，只保留五表 SELECT 和 sys_admin 三列 SELECT。运行连接不得继承或 SET ROLE checker。

五表的固定 be_* 判定函数在 comment 阶段收尾，依赖五表、sys_admin、projects、sites 与 base.sql 全局前置。`TableStructureSQL` 不包含 base.sql；子集装载调用者必须先执行全局前置并提供完整依赖，缺少会明确报 role/function/relation 不存在，不得略过角色准备。固定函数撤销 PUBLIC EXECUTE；安装后运行 `scripts/rls-role-setup.sh` 按实际 `$ROLE` 逐函数授予 EXECUTE，或由测试管理装配给随机运行角色同样授权。缺少函数执行权限按拒绝处理。GUC 只承载可信服务设置的事务范围，并不抵抗数据库凭据泄露。

治理目录是唯一无 subject 的读取：仅 business_entities SELECT 允许 active 真实超管且 app.subject_governance 严格等于 actor 文本；其他授权表及所有写入仍要求显式匹配的主体范围。该目录标志不授予业务数据权限。

`public.be_lock_scope(subject uuid, actor bigint) RETURNS boolean` 是第八个固定函数：VOLATILE、checker SECURITY DEFINER、无表写权限。先核验匹配scope的active成员或严格治理，再以 `hashtextextended(subject::text,7640891576956012809)` 获取事务级advisory锁并重新核验。所有治理写与普通授权Scope必须共用此函数；仅调用判定函数不构成撤权并发保护。UUID哈希碰撞只保守串行。锁持续到事务结束，目录读取无主体时不得调用。
