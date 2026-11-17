# Explicit construction decisions

## 当前收尾阻断（领域与集成共同执行）

会员与订单存在真实构造环：membership.NewService 第三个参数依赖 order，order.NewService 最后参数依赖 membership.Reader。保留必要的 membership.SetPurchaseSource，不引入代理或容器：先 membership.NewService(db, projects, nil)，再 order.NewService(..., membership)，随即 membership.SetPurchaseSource(order)，全部完成后再启动日结。领域报告关于删除此 setter 的条目需同步纠正。此项是已有方案允许的循环端口，不是新增兼容层。

2026-11-16 16:45 已复核 AI 权限索引源码不再含 NUL 字节。启动层 modules.go 仍是旧容器，集成负责人继续原写域，其他代理勿重复编辑。

API routes keep *mw.RouteGroup and existing middleware semantics; avoid duplicate SessionAuth. Application startup creates admin/workbench groups using existing adminctx.PermContextMiddleware(adminSvc); no SetupAdminScaffold wrapper. Service constructors take db and contracts and create local Models. Keep necessary configuration and cyclic-dependency setters. Startup directly registers existing MCP Tools/WriteTools and starts existing background functions after all setters; no new lifecycle framework or per-module registration wrappers. All implementation and test callers must be updated before any build/test/vet.

Agent Teams send_message/spawn_teammate currently fail with persisted Agent Teams team/member payload is invalid. Exchange signatures through shared reports. Shell apply_patch is missing; use official file operations if no patch tool exists.
