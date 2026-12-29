---
name: architecture-simplification
description: 只读评估 go_wp 的冗余接口、重复 DTO、转发层与依赖环，筛选有证据的精简候选。
---

# 架构冗余审计

用 `python3 scripts/audit-architecture.py --md` 查导入环和混合导入。模块数含孤点，引用 contract 的模块对也可能直接引用 dto 或 enums。再核对[装配关系](../../../docs/guide/modules.md#查询模块依赖)和运行时调用。

- `go run ./cmd/wp deps customer` 列出直接依赖，`go run ./cmd/wp deps order --used-by` 反查直接使用方。`Link` 回接不计入构造环，仍需核对回调时机、动态分派与间接调用。反查为空也不能直接判定服务无用。
- 从[主路由](../../../internal/routers/modules.go)回查[静态接线](../../../internal/routers/wiring_gen.go)、`provideXxx`、`readyXxx` 和晚接。排查额外构造、无用途的实例字段和可由唯一服务直接满足的适配。移除前确认语义、初始化顺序和实例复用不变。
- 短方法先查是否承担协议、事务或接口职责。并列别名与多层转发分开计。
- 同形 DTO 比对字段语义、来源、可见范围和编码。合并后检查是否扩大了可写或可读字段。
- 零引用再查注册、生成源、构建嵌入、故障测试与存量数据。外部消费者不明时保留疑点。

按实际能省去的调用、转换或维护点排序。每项给出证据和可验证的行为边界。

[AGENTS.md](../../../AGENTS.md) · 分层判据、测试 · [业务一致性](../business-consistency/SKILL.md)
