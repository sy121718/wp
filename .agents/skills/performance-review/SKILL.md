---
name: performance-review
description: 评估 go_wp 数据访问、构建发布或请求性能，以同条件测量定位开销并复核优化收益。
---

# 性能诊断

## 测量边界跟随实际路径

先界定用户感到慢的是后台操作、构建、静态访问还是实时业务。沿真实调用拆出等待与计算，固定输入规模、过滤条件、并发与缓存状态保留基线。可在对应目录用 `rg -n '^func Benchmark' -g '*_test.go'` 找可复用样本，先读样本实际测到哪一段。

- 数据量增长时，对照查询与跨模块调用次数、投影宽度、扫描行数和锁等待。优先查是否可复用批量契约或轻量读口。索引建议结合真实计划与写入代价。
- 构建关注依赖变化带来的重建范围，区分冷启动与复用。静态访问区分回源和缓存命中，实时端点单独测量。
- 在可控环境同条件复测，列出样本波动和优化代价。同步复核数据口径、排序、构建字节或缓存隔离。没有基线时给出待验证假设，不宣称已有收益。线上压测需另有授权。

根据问题选择 [路由匹配](../../../pkg/web/route_lookup_test.go) 的 BenchmarkViewRouteLookup、[后台整页](../../../internal/templates/admin_page_benchmark_test.go) 的 BenchmarkAdminWarehouseList 或 [发布资源](../../../pkg/builder/runtime_assets_test.go) 的 BenchmarkPublishRuntime。用相同输入和 `-benchmem` 对照，分开报告命中、未命中与页面实际请求。

用[浏览器采样脚本](../../../scripts/browser-perf/run.py)传入前后两个提交，保持同机、同浏览器、同样本量。按[指标口径](../../../docs/frontend-typescript.md)分开读冷暖缓存、编辑到预览、重复挂载和编译耗时，保留原始样本。

[AGENTS.md](../../../AGENTS.md) · 分层判据、数据库、架构不变量
