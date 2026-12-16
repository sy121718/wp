# T07 · gofmt 格式化 86 个未格式化的 Go 文件

- **优先级**：P2　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：T01 之后（避免与提交混在一起）
- **并行性**：否

## 背景与证据

`gofmt -l internal pkg cmd public` 列出 **86 个**未格式化文件（清单：[data/gofmt-unformatted.txt](data/gofmt-unformatted.txt)），
集中在各模块的 `enums/permission_codes.go`、`*_enums.go`、一些 `_test.go`。纯格式问题，无行为影响，但每次有人在这些文件里改动都会夹带格式变动。

## 做什么

1. 确认工作区干净（T01 已提交）。
2. `gofmt -w $(gofmt -l internal pkg cmd public)`。
3. **单独一个提交**，提交信息 `style: gofmt`，不要混入任何其它改动。
4. 在 CI 的静态检查里加一步 `test -z "$(gofmt -l internal pkg cmd public)"`（`.github/workflows/go-test.yml` 的 Static checks 之后），防止回退。

## 涉及文件

- 清单里的 86 个文件；`.github/workflows/go-test.yml`

## 验收（全部满足才算完成）

- `gofmt -l internal pkg cmd public` 无输出。
- `go build ./... && go test ./pkg/... ./internal/...` 通过（仅格式变化，应无差异）。
- `git diff --stat` 只涉及空白/对齐。

---
通用要求见 [README.md](README.md)。
