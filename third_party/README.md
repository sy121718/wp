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

Coraza 的文件词表使用非确定有限自动机（NFA）。本仓在 `ahocorasick.go` 的非 DFA 分支构造结束时调用 `freeze`，将状态、转移和匹配结果连续存储，释放构造期对象。`frozen.go` 使用 32 位索引，状态表、哨兵或偏移超出可表示范围时沿用原表示。`nfa.go` 按实际存储读取，两种表示使用相同的状态编号、失败转移和输出顺序。DFA 构造与匹配路径保持上游实现。

升级时先将当前目录与上述版本的 Go 模块缓存逐文件比对，保存对 `ahocorasick.go`、`nfa.go` 的改动及新增的 `frozen.go`、`frozen_test.go`。用目标版本的源码、测试、模块声明与许可更新副本，对照新的构造流程、稀疏表排序和状态编号重新应用补丁，再同步根模块依赖与精确版本替换项。运行以下命令检查原有用例、所有字节的状态转移、匹配结果顺序及 WAF 集成。

```bash
go test -count=1 -race github.com/petar-dambovaliev/aho-corasick
go test -count=1 ./pkg/waf
```
