# 管理员、角色、数据规则与资源管理的授权迁移

新库由[资源种子](../public/schema/tables/sys_resource.sql)和[策略种子](../public/schema/tables/sys_casbin_rule.sql)直接建好。旧库在切换路由前运行[授权迁移](../scripts/move-administrator-grants.sql)。下表按列内顺序一一对应，列表用 GET，写操作用 POST。

| 范围 | 旧目标 | 新目标 |
|---|---|---|
| 管理员 | `/api/admin/{list,create,edit,delete}` | `/admin/administrators` 及其 `/create`、`/update`、`/delete` |
| 角色 | `/api/role/{list,create,update,delete}` | `/admin/roles` 及其 `/create`、`/update`、`/delete` |
| 数据规则 | `/api/datarule/{list,create,update,delete}` | `/admin/datarules` 及其 `/create`、`/update`、`/delete` |
| 资源 | `/api/menu/{create,update,delete}` | `/admin/menus/{create,update,delete}` |

这些 JSON 入口已退役。核查仓外调用方，不要将 JSON 请求直接改发给后台表单。独立详情和资源列表不在本次迁移范围内。角色和菜单分配的读取权限另见[后续共享授权迁移](ssr-authorization-upgrade.md)。

## 存量库切换

1. 先在隔离副本演练。确认目标库已有 `sys_resource`，其余结构和系统数据已按目标版本对齐。备份数据库并验证可恢复，停止所有实例及其他授权写入。切换时不要混跑新旧实例。
2. 使用明确指向目标库的管理连接，确认库名和角色。运行 `psql -X -v ON_ERROR_STOP=1 -d "$DB" -f scripts/move-administrator-grants.sql`。单条语句锁定两张表，将现有资源和个人、角色策略原位改绑。只替换指向旧地址的入口，保留借用授权的抽屉、资源 ID、权限码、角色分组与自定义名称。
3. 新旧授权目标并存，或同一入口已绑定其他授权时，整批回滚。逐条核对现有主体、目标与方法，解决冲突再重跑。脚本不合并、补授或恢复已撤销权限。
4. 按[已有库升级流程](quickstart.md#配方-4已有库受控升级不重放终态-ddl)只读核对结构与系统键，再刷新结构摘要。示例词条 `permPhApiPathEx` 已调整，另按[词库升级流程](i18n-l10n-upgrade.md)核对并同步默认值。授权脚本本身不更新摘要和词条。
5. 启动目标版本全部实例以重新加载策略与缓存。按[权限对账指南](guide/auth-and-site-face.md)检查路由与策略。分别用只读账号、单项写权限账号和无权限账号验证导航、抽屉、直接提交与批量操作。若必须回退，停写后同时恢复原库快照及原版本。

[真实 PostgreSQL 回归](../public/test/admin/feature/administrator_grants_test.go)覆盖出厂数据、历史目标、策略冲突、入口冲突、重复执行、整表对比及 Casbin 授权结果。运行 `GOWP_REQUIRE_PG=1 go test ./public/test/admin/feature -run '^TestMoveAdministratorGrants$' -count=1`。
