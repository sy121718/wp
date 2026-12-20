# third_party（本地副本）

浏览器测试驱动的源码副本，供本仓直接修改（MIT 许可，`LICENSE` 随目录保留）：

- `chromedp/` ← `github.com/chromedp/chromedp v0.24.8`
- `cdproto/`  ← `github.com/chromedp/cdproto v0.162.3`

根模块 `go.mod` 用 `replace` 指向这里。两者保留各自的 `go.mod`，因此
`go test ./...` / `go vet ./...` 不会把上游测试和示例卷进本仓的单元测试。

**升级步骤**：整目录替换为目标版本 → `git diff --stat third_party` 查看本仓相对上游的改动
→ 逐处合并（优先保留本仓补丁，冲突处对照上游提交）→ `go build ./...` 与
`scripts/ui-gate.sh` 各跑一次。
