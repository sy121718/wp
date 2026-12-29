---
name: architecture-simplification
description: 只读评估 go_wp 的冗余接口、重复 DTO、转发层与依赖环，筛选有证据的精简候选。
---

# 架构冗余审计

用 `python3 scripts/audit-architecture.py --md` 找模块依赖环，回到组合根补齐回调与晚接端口。分开看包引用和运行时调用。

- 从[主路由](../../../internal/routers/modules.go)的 `ModuleManifests()` 回查[静态接线](../../../internal/routers/wiring_gen.go)、显式构造和晚接。模块公开的 `Service` 可作为其他模块的依赖。先查生成器能否按类型确定唯一提供方，避免额外的共享字段或手写转发。用 `go run ./cmd/module-wire -check` 只读校验，见[模块接入指南](../../../docs/guide/modules.md)。
- 短方法先查是否承担协议、事务或接口职责。并列别名与多层转发分开计。
- 同形 DTO 比对字段语义、来源、可见范围和编码。合并后检查是否扩大了可写或可读字段。
- 零引用再查注册、生成源、构建嵌入、故障测试与存量数据。外部消费者不明时保留疑点。

按实际能省去的调用、转换或维护点排序。每项给出证据和可验证的行为边界。

[AGENTS.md](../../../AGENTS.md) · 分层判据、测试 · [业务一致性](../business-consistency/SKILL.md)
