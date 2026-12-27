# membership 模块

会员等级配置、条件匹配、有效期与手工身份由本模块管理。客户界面位于 `internal/templates/admin/user/`；等级规则与权益界面位于 `internal/templates/admin/membership/`。

- `inbound/http/membership_router.go`：API、等级页和配置抽屉注册；纯写操作使用 Action 回执。
- `inbound/tasks/`：批量评估任务，由组合根统一启停。
- `contract/`：会员读取、批量筛选与订单统计契约；订单按多个周期一次性交付消费事实。
- `dto/`：请求与序列化结果；表单金额与结构适配在 service。
- `service/membership_rules.go`：组合条件、窗口、固定有效期、升级和降级决策。
- `service/membership.go`：手工指定、恢复自动和批量评估事务。
- `model/`：会员表原子查询与写入；评估共享锁保护等级配置，不同客户可并发。

行为、存量数据回填与受控升级 SQL 见[会员升级说明](../../../docs/membership-rules-upgrade.md)。分层与事务要求以 [AGENTS.md](../../../AGENTS.md) 为准。
