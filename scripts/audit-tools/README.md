# 架构审计工具（只读）

| 工具 | 作用 | 用法 |
|---|---|---|
| `../audit-architecture.py` | 模块依赖图、环、互相依赖对、最小断环分析、依赖结构体重复、setter、适配器、大文件等 | `python3 scripts/audit-architecture.py > docs/archive/audit/arch-audit-20261201.json` |
| `ifaceusage/` | **基于 go/types** 的精确统计：消费方模块对提供方 `contract` 接口的方法调用（不是文本匹配） | `cd tools/audit-ifaceusage && go build -o /tmp/ifaceusage . && /tmp/ifaceusage <仓库根> > out.json` |
| `dup-publish.py` | page 与 presentation 两个 service 包的函数级相似度（标识符归一后按 6-gram 的 Jaccard） | `python3 scripts/audit-tools/dup-publish.py` |

`ifaceusage` 是独立 Go 模块（需要 `golang.org/x/tools`），不会把依赖带进主模块；首次构建需要能访问 Go 模块代理或本地缓存。
