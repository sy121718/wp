# 共享后台入口的授权迁移

[入口盘点](ssr-route-audit.md)中本批退役的 54 个 JSON 入口，按[迁移脚本](../scripts/move-ssr-grants.sql)的四列清单逐一替换授权方法和路径。新库按[资源](../public/schema/tables/sys_resource.sql)与[策略](../public/schema/tables/sys_casbin_rule.sql)种子直接建立。存量库无需重放种子。

- 删除草稿站点和解绑域名由 DELETE 改为对应的 POST 表单权限。相同路径的 `GET /api/sites/{id}` 仍是独立详情权限。其余映射保留方法。
- 多个菜单可以共用一个授权目标。例如仓库列表和仓库设置一起改用 `GET /admin/inventory/warehouses`，保留各自入口和权限码。定价工具等没有独立权限码的导航也保留。只迁移匹配原方法及路径的有效资源和 `p` 策略。角色分组、启用状态、个人授权范围、软删除记录和开放接口直调授权不变。
- 开放接口代调仍按业务授权逐项核验，复合入口保留附加守卫。对仓外客户端先确认是否使用已退役地址。后台页面、抽屉和操作回执不能替代 JSON 响应协议。

## 存量库切换

1. 先在隔离副本演练，备份并验证可恢复。核对版本和目标库名，停止全部实例与其他授权写入。若尚未应用[前一批管理员授权迁移](admin-authorization-upgrade.md)，先执行其中的授权 SQL，再执行本批。两批完成前不要刷新摘要或启动服务。
2. 明确指定管理连接并执行 `psql -X -v ON_ERROR_STOP=1 -d "$DB" -f scripts/move-ssr-grants.sql`。单条 DO 锁定两表并原位改绑，保留记录 ID 与个性化字段。目标已迁完时可重复运行。新旧授权并存或入口绑定其他权限时，本批整体回滚。逐项核实主体、方法和路径后解决冲突，不自动合并权限或补发已撤销授权。
3. 按[已有库升级流程](quickstart.md#配方-4已有库受控升级不重放终态-ddl)核对结构和系统键，完成其余版本差异后刷新摘要。脚本本身不修改水位。启动新版本重载策略和缓存，按[权限对账说明](guide/auth-and-site-face.md)验证运行时路由、资源与授权。分别用只读、单项写入、无授权身份测试直接访问、菜单、抽屉、附加权限和代调。回退时停止写入，同时恢复原库快照和原版本。

[隔离 PostgreSQL 回归](../public/test/feature/ssr_grants_test.go)可运行 `GOWP_REQUIRE_PG=1 go test ./public/test/feature -run '^Test(MoveSSRGrants|AssembledRouteProtocols)$' -count=1`。用例校验真实路由、出厂授权、旧数据回放、整批回滚、重复执行、两表完整快照和 Casbin 判定。
