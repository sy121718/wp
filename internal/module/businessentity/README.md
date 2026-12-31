# businessentity · 经营主体基础

主体、成员、工程唯一归属、资源及目标站点四能力授权的真源。资源所有权仍归各域实体，`AccessPort.Require`只证明明确资源键的授权，不证明对象存在。授权写口只供已在本域验证真实owner的治理操作，不提供任填key的公共入口。

会话复用`actor.From`，actor0拒绝；路由仍须Casbin，Service同时核验active账号、主体/成员、明确能力及业务资格。超管仅用于显式治理，不默认读取业务资源。创建人只登记成员，不隐含资源或站点授权。

纯主体操作用`WithinSubjectTx`；经营组合用`WithinBusinessTx`，保持同主体、单工程、单站、同事务，不切换到仓库旧工程。治理变更锁主体revision，审计失败一并回滚。撤成员同时撤其grant，重新登记不复活；有资源授权历史的主体停用在本基础批保守拒绝，等待真实业务未结判据接入。

不物理删除、不转让已绑定工程、不猜历史映射；尚未迁移的商品/文章/仓储仍按原工程隔离。本模块不建业务资源注册表、依赖图、快照或履约源单镜像。

定向测试：`go test ./internal/module/businessentity/... ./public/test/businessentity/...`。PG集成必须显式`GOWP_BUSINESSENTITY_PG=1`并提供独占PG环境，使用仓内已迁移模板克隆；跳过不代表真实数据库已验证。
