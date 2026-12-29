---
name: async-and-reliability
description: 设计或验证 go_wp 任务入队、并发领取、重试耗尽、迟到回执与外部副作用恢复。
---

# 异步任务与恢复

模块的独立任务实现放在与 `http/` 同级的 `tasks/`。区分模块 `Tasks()` 提供的后台循环和 `RegisterTaskHandlers()` 登记的队列处理器，沿[主路由](../../../internal/routers/modules.go)、[生成的模块实例](../../../internal/routers/wiring_gen.go)与[生命周期](../../../internal/routers/background_tasks.go)检查每次装配只登记一次。任务与路由复用模块实例，核对停止时的取消与清理。

从[队列入口](../../../pkg/queue/queue.go)确认实际提供方。用 `SupportsTxEnqueue()` 核对事务支持。PostgreSQL 的 `EnqueueTx` 需要显式事务或上下文中的活动事务，验证业务回滚也撤销任务。Redis 与内存提供方不支持事务入队，不能吞掉 `ErrTxEnqueueUnsupported` 后改用普通入队。分开提交时，逐段检查业务落库、入队、外部执行和回写之间的中断。

- 区分领取租约、业务标识与尝试轮次。让旧执行器在接管后返回，核对条件更新影响行数与计数。
- 暂时读不到时检查错误能否触发重试。外部结果未知时先查持久记录，避免重复投递。
- 耗尽重试后再送达回执，沿真实调度或人工入口完成核对。重放同一结果、插入旧轮次结果，检查最终状态与副作用次数。

[AGENTS.md](../../../AGENTS.md) · 分层判据、测试 · [业务一致性](../business-consistency/SKILL.md)
