# 测试分层与门禁排错

范围与顺序见[全仓测试约定](../../AGENTS.md#测试)，选型和回归方法见[测试技能](../../.agents/skills/testing-and-arch-gates/SKILL.md)。先对照[测试目录](../../public/test/CLAUDE.md)找到消费者，再决定需要验证哪一层。

## 验证模块登记

先运行 `go run ./cmd/wp check`，它会只读核验生成文件、模块清单和装配相关门禁。若失败，先按[接线排错指南](modules.md#更新接线和排错)定位声明差异。修正源声明后运行 `go run ./cmd/wp wire`，核对生成差异，随后再验证模块。

[生成器用例](../../internal/tools/modulewire/wire_test.go)检查来源匹配、构造顺序和初始化调用。改动装配时，对照[生成代码](../../internal/routers/wiring_gen.go)确认每个已登记模块只构造一次。追查依赖时先看对应的 `wireXxx` 函数，再看是否存在特殊适配、初始化或晚接，参见[装配指南](modules.md#特殊依赖与初始化)。

[组合根用例](../../internal/routers/modules_test.go)验证挂载后的真实 HTTP 响应、清单与实例不一致、任务顺序与实例复用、路由冲突和挂载错误传播。另用架构门禁检查目录层级、Manifest 和后台任务。

```bash
go test ./internal/tools/modulewire ./internal/tools/moduleroutes -count=1
go test ./internal/routers -run '^Test(AdminModuleRegistration|ModuleSetupFailure|MiswiredModuleRejected|GeneratedTaskOrder|ModuleRouteCollisions)$' -count=1 -v
go test ./public/test/architecture -run '^Test(ModuleEntryDirectoriesAreFlat|ModuleManifestsAreValid|AllModuleBackgroundTasksAreWired)$' -count=1 -v
```

## 用库存原因验证不同出口

| 要确认的行为 | 真实用例 |
|---|---|
| 表单输入不混入查询串 | [TestFormDoesNotMergeQueryString](../../pkg/binding/parse_form_test.go) |
| 处理器与响应协议冲突在注册时拒绝 | [TestDirectProtocolConflicts](../../pkg/web/direct_handler_test.go) |
| 列表和抽屉返回实际 HTML | [TestInventoryReasonViews](../../internal/module/inventory/http/inventory_reason_page_test.go) |
| 表单失败返回 Action 错误 | [TestInventoryDrawerFailureReturnsActionError](../../internal/module/inventory/http/inventory_form_failure_test.go) |
| 批量修改状态保留排序、拒绝混合输入 | [TestInventoryReasonStatusBatchPreservesSortAndRejectsMixed](../../public/test/inventory/feature/inventory_change_test.go) |

```bash
go test ./pkg/binding -run '^TestFormDoesNotMergeQueryString$' -count=1 -v
go test ./pkg/web -run '^TestDirectProtocolConflicts$' -count=1 -v
go test ./internal/module/inventory/http -run 'TestInventoryReasonViews|TestInventoryDrawerFailureReturnsActionError' -count=1 -v
# 已配置隔离测试环境时，才验证真实 PG 写入
go test ./public/test/inventory/feature -run '^TestInventoryReasonStatusBatchPreservesSortAndRejectsMixed$' -count=1 -v
```

核对输出中实际执行的用例。没有命中、依赖不可用或跳过时分别说明。改动真实业务模块时，开发期用 `-run` 定位，收尾每个相关 feature 包整包一次。

## 断言与夹具

- [库存请求示例](http-and-writes.md#库存原因的读取与写入)区分 HTML、Action 和数据 JSON。HTML 断言实际结构，Action 检查 `X-UI-Action: 1`、状态码、code 与安全文案。错误要排除 SQLSTATE、表列名和内部原文。业务结果断言关联等式，独立回读回滚和并发后的状态。
- [NewMigratedPGTestDB](../../public/test/support/migrated_db.go) 克隆已加载结构的隔离模板库。每个用例单独构造业务数据，不手写建表或重放种子。隔离 Redis、临时文件与可变全局状态。依赖共享替身的测试避免并行互相污染。
- 纯逻辑可用 [cache.UseMemory](../../pkg/cache/memory.go)、[queue.UseMemory](../../pkg/queue/queue.go)、[mailer.NewMemorySender](../../pkg/mailer/mailer.go) 和 [clock.NewFake](../../pkg/clock/clock.go)。替身无法证明真实队列、事务与持久化语义。

## 高频门禁与定位

下表的 Go 用例从仓库根运行 `go test ./public/test/architecture -run '用例名' -count=1 -v`。脚本参数和依赖见[脚本清单](../../scripts/README.md)。

| 调整位置 | 先查的用例或脚本 |
|---|---|
| 控制器与服务 | `TestControllerHandlersStayOrchestrationOnly`、`TestControllerNoPaginationMath`、`TestServiceDBBoundaryGateNoBareHandleQuery` |
| 错误处理 | `TestInternalErrorLeakGate`，再用实际 HTTP 请求验证拒绝分支 |
| 查询与事务 | `TestNoNewRawSQL`、`TestServiceWritePathsHaveTransactionBoundary`，另见[数据库指南](database.md#定向验证) |
| 模板计算 | `TestTemplatesDoNotComputeMoney`、`TestTemplatesDoNotAccumulate` |
| 模块边界 | `TestContractPackagesDoNotReachBuilderCore`、`TestContractStructsAliasDTO` |
| 文档引用 | `TestNoDanglingDocsPointers`，另核对锚点和示例中提到的符号 |
| 原生写操作 | `bash scripts/check-write-attributes.sh` 检查表单声明，`bash scripts/check-write-fields.sh admin/inventory` 核对指定模板的字段 |
| 旧交互与词库 | `bash scripts/check-htmx-api.sh`、`bash scripts/check-i18n-keys-seeded.sh` |
| 真实渲染 | `bash scripts/check-viewtest.sh`，实际浏览器操作另查[浏览器技能](../../.agents/skills/browser-e2e/SKILL.md) |

先回读失败位置与真实调用，区分实现违规、过期断言和测试环境问题。按需求修正并复现失败用例，确认必要的反例仍会失败。台账必须双向核对，清理实现后同步移除对应条目。不要增加豁免或调高预算掩盖失败。
