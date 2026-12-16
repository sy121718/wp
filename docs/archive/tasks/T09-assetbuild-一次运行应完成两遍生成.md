# T09 · assetbuild 一次运行应完成两遍生成

- **优先级**：P2　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

实验结论：在**干净检出**上删掉全部 277 个生成物后，`go run ./cmd/assetbuild` 第一次运行**不会生成 `.gz`**（它枚举磁盘上的静态文件来决定压缩谁，
而此时转译出的 `.js` 还没写盘），要**连跑两次**才能得到与仓库字节一致的全套产物。第二次后 `-check` 通过、`go build ./...` 通过。
这是个隐蔽的小缺陷：新人/CI 只跑一次会得到缺 `.gz` 的产物，`-check` 报"缺少产物"。

## 做什么

1. 读 `cmd/assetbuild/main.go` 的 `buildAll` 与 `buildPrecompressed`（约 167–229 行、345–378 行）。
2. 让 `buildPrecompressed` 同时使用 `fresh`（本次内存中新生成的产物）里的**所有**候选文件，而不是只枚举磁盘文件；
   或在 `main` 里把"写盘→再生成 gz"做成同一次运行内的第二轮。
3. 补一个测试：临时目录里放入最小的 `.ts` 源，运行一次后断言 `.js` 与 `.js.gz` 都生成，且再跑一次字节不变（确定性）。

## 涉及文件

- `cmd/assetbuild/main.go`、`cmd/assetbuild/*_test.go`（新增）

## 验收（全部满足才算完成）

- 在 `git worktree add /tmp/x HEAD` 的干净检出里：删除 `scripts/audit-tools/` 之外的所有带生成标记的产物（清单见 `docs/audit` 或用 `grep -rl "由 go run ./cmd/assetbuild" .`），**只运行一次** `go run ./cmd/assetbuild`，`go run ./cmd/assetbuild -check` 即通过。
- `go test ./cmd/assetbuild/...` 通过。

## 注意

- 产物必须保持确定性（AGENTS.md 不变量 5）：同一输入同一字节。

---
通用要求见 [README.md](README.md)。
