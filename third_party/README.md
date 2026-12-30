# third_party（本地副本）

浏览器测试驱动的源码副本，供本仓直接修改（MIT 许可，`LICENSE` 随目录保留）：

- `chromedp/` ← `github.com/chromedp/chromedp v0.24.8`
- `cdproto/`  ← `github.com/chromedp/cdproto v0.162.3`

根模块 `go.mod` 用 `replace` 指向这里。两者保留各自的 `go.mod`，因此
`go test ./...` / `go vet ./...` 不会把上游测试和示例卷进本仓的单元测试。

**升级步骤**：整目录替换为目标版本 → `git diff --stat third_party` 查看本仓相对上游的改动
→ 逐处合并（优先保留本仓补丁，冲突处对照上游提交）→ `go build ./...` 与
`scripts/ui-gate.sh` 各跑一次。

## WAF 的 Aho-Corasick 匹配器

`aho-corasick/` 来自 `github.com/petar-dambovaliev/aho-corasick v0.0.0-20250424160509-463d218d4745`，保留上游 [MIT 许可](aho-corasick/LICENSE)、模块声明和全部 Go 测试。根模块的 `replace` 只匹配这一版。升级间接依赖后，用 `go list -m github.com/petar-dambovaliev/aho-corasick` 核实生效的版本和路径。

Coraza 的文件词表使用非确定有限自动机（NFA）。本仓在 `ahocorasick.go` 的非 DFA 分支构造结束时调用 `freeze`，将状态、转移和匹配结果连续存储，释放构造期对象。起始状态保留 256 项直查表，其他稠密状态按构造器的字节等价类存储。忽略 ASCII 大小写时，稀疏状态仅存每对字母的小写边，查询时通过字节映射折叠。`frozen.go` 使用 32 位索引，状态表、哨兵或偏移超出可表示范围时沿用原表示。`nfa.go` 按实际存储读取，两种表示使用相同的状态编号、失败转移和输出顺序。DFA 构造与匹配路径保持上游实现。

升级时先将当前目录与上述版本的 Go 模块缓存逐文件比对，保存对 `ahocorasick.go`、`nfa.go` 的改动及新增的 `frozen.go`、`frozen_test.go`。用目标版本的源码、测试、模块声明与许可更新副本，对照新的构造流程、字节等价类、大小写成对转移、稀疏表排序和状态编号重新应用补丁，再同步根模块依赖与精确版本替换项。运行以下命令检查原有用例、所有字节的状态转移、匹配结果顺序及 WAF 集成。

```bash
go test -count=1 -race github.com/petar-dambovaliev/aho-corasick
go test -count=1 ./pkg/waf
```

## WAF 的 Coraza 规则引擎

[coraza/](coraza/) 来自 `github.com/corazawaf/coraza/v3 v3.9.0`。保留 [Apache-2.0 许可](coraza/LICENSE)、原始 `go.mod` 和 `go.sum`、运行源码及构建标签、两套生成器及其模板。跳过 Mage 任务、`http/e2e`、`testing`、CI、独立工作区和未修改的上游测试。根模块的 `replace` 只匹配 v3.9.0，管理页显示锁定的上游版本。CRS 规则集与上面的 Aho-Corasick 匹配器继续独立管理。

- `internal/collections/field_buffer.go` 为本地新增。`map.go` 和 `named.go` 的内部查询可借用一次变量查询专用的 12 项缓冲，超出容量按原逻辑分配。公开查询始终返回独立快照。
- `internal/corazawaf/rule.go` 与 `transaction.go` 顺序复用上述查询缓冲，重入时独立分配。每个变量处理完即清空，事务关闭时再次清理。
- `match_buffer.go` 与 `rule_multiphase.go` 在同一事务内按需复用 96 条命中明细、72 条规则记录，超出后照常分配。未成链且没有重入命中时回退临时槽。日志回调和外部 `MatchRule` 保持独立结果。调用 `MatchedRules()` 取得结果后，事务关闭时放弃已公开的工作区，其他工作区清空后复用。`pkg/waf` 优先以 `MatchedRuleMetadata` 读取规则，原版 Coraza 仍用公开接口。
- `waf.go` 与 `transaction.go` 复用事务级目标排除表和前 48 个规则各自的首项。关闭时清空引用，超过 64 个规则的表直接丢弃。
- `internal/collections/map.go` 与 `named.go` 使用集合已有的值计数分配查询结果，别名单独计数。规范的小写 ASCII 键直接查询，其他键沿用原始折叠规则。覆盖、删除和重置时清除空出的引用，大键列表不跨事务保留。回归见 `map_values_test.go`。
- `transaction.go` 仅在有排除项且查到字段时过滤，计数仍在过滤后计算。`rule.go` 在没有转换函数时直接使用原值，不改变匹配、日志或动作顺序。
- `experimental/plugins/macro/macro.go` 直接引用静态文本，包含变量的短宏按顺序逐段求值一次，2 到 4 段直接拼接，5 到 8 段用 `strings.Join`，更长的宏沿用上游路径。
- `internal/operators/rx.go` 在上游 `@rx` 路径选择匹配器。`rx_nfa.go` 参考 Go 1.27.5 的 `src/regexp/exec.go`，保留 [Go 许可](coraza/internal/operators/LICENSE-Go)。对超过 498 字节或可能含三位及以上重复次数的表达式，按实际编译结果选择。超过 500 条指令且排除了标准库单次匹配候选时，使用 12 字节指令和共享字符表。501 到 999 条指令中以文本开头断言起始的程序留给标准库。解析、编译与 Unicode 匹配沿用 `regexp/syntax`，小规则或存储字段越界时使用 `regexp.Compile`。字节规则和非 ASCII 重试逻辑不变。
- 正则匹配工作区不持有输入或规则。访问标记和两条指令队列的容量合计不超过 32768 项，且两条捕获队列和结果缓冲的容量合计不超过 16384 项时才归还池。返回的捕获下标独立保存。
- `internal/seclang/directives.go` 仅把含行尾空格的兼容模式日志改为转义字符串，日志字节保持一致。`generator/directivesmap.go.tmpl` 统一一处缩进，生成文件与上游逐字节一致。`LICENSE` 仅将 CRLF 换行为 LF。

在项目根目录核对生效版本，运行本地测试和基准。

```bash
go list -m github.com/corazawaf/coraza/v3
go test -count=1 -race github.com/corazawaf/coraza/v3/internal/operators github.com/corazawaf/coraza/v3/internal/corazawaf github.com/corazawaf/coraza/v3/experimental/plugins/macro ./pkg/waf
go test -count=1 -tags coraza.rule.multiphase_evaluation github.com/corazawaf/coraza/v3/internal/corazawaf ./pkg/waf
go test -run '^$' -bench 'Benchmark(Expand|InspectLogin)$' -benchmem github.com/corazawaf/coraza/v3/experimental/plugins/macro ./pkg/waf
```

升级前按根模块 `go.sum` 确认原包，在模块缓存的原版与本地副本间逐文件比较，保存上述改动、许可和本地测试。使用目标版本的同类文件更新副本，检查新构建标签和资源，逐处核实上游是否已包含相同优化，再同步根模块要求、精确替换和 `pkg/waf` 版本断言。若依赖版本已改变而替换项未跟随，Go 会直接使用新上游版本。

升级 Go 时复核 `src/regexp` 的 `syntax` 指令、`onepass.go` 和 `backtrack.go` 的选择条件及 `exec.go` 的分支优先级。用 `internal/operators/rx_nfa_test.go` 对照标准库的匹配和全部捕获下标。

验证完整上游用例时，在可写的上游临时副本上覆盖本目录的对应文件，保留其他上游测试。宏包直接覆盖同名 `macro_test.go`。本地 `internal/corazawaf/field_buffer_test.go` 从上游的事务、重复请求头和规则测试提取用例，测试名独立。核对 `fields`、`fieldsInUse`、`matches`、`targets` 的重置逻辑及 `match_buffer_test.go` 的快照、回调、重入与异常用例后，将 v3.9.0 临时副本 `transaction_test.go` 的 `TestTransactionFieldCount` 中的 `wantFields` 从 36 更新到 40，其他版本按实际字段复核。在临时副本运行以下命令，最后回项目根目录复跑上述命令。

```bash
GOWORK=off go test -count=1 . ./internal/operators ./experimental/plugins/macro ./internal/collections ./internal/corazawaf ./internal/corazarules ./internal/seclang ./testing
```
