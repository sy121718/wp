# T22 · 前端与图标构建产物（277 个文件）移出 git

- **优先级**：P1　**工作量**：M–L　**批次**：批2
- **前置依赖**：[T09](T09-assetbuild-一次运行应完成两遍生成.md)（`assetbuild` 一次运行完成两遍生成）
- **并行性**：建议在 T19–T21 之后或独立分支执行，避免合并期间冲突
- **决策状态**：✅ 已确认（负责人接受「干净克隆先运行一次 `go run ./cmd/assetbuild` 再 `go build`」）

## 背景与证据

干净检出实测：带生成标记的入库产物 **177 个 + 预压缩 `.gz` 100 个 = 277 个，共 3.8MB**。
没有它们时 `go build ./...` 会因 `go:embed` 找不到 `assets/enhance.js` 等文件报错；但 `cmd/assetbuild` 只依赖 5 个底层包（`jsonx`、`logger`、`pathkit`、`publish`、`staticasset`），不依赖被嵌入的产物，因此「先跑 `assetbuild` 再 `go build`」没有循环依赖，且生成的 277 个文件与当前仓库 100% 字节一致。

**需要注意的细节**：生成文件与手写文件混在 **10 个目录**里（共 150 个生成文件，如 `pkg/view/ui/assets/js/ui` 含 68 个生成 + 6 个手写测试，`internal/templates/static/js/ui` 含 14 个生成 + 38 个手写），不能直接忽略整个目录。

## 做什么

1. 确保 T09 已合入（单次 `go run ./cmd/assetbuild` 即产出完整 `.js`/`.css`/`.gz`）。
2. 让 `cmd/assetbuild` 在写出产物的同时，自动更新 `.gitignore` 末尾的受管区块：
   ```gitignore
   # BEGIN assetbuild (由 go run ./cmd/assetbuild 自动维护，请勿手改)
   /...全部产物相对路径（按字典序排列）...
   # END assetbuild
   ```
   并在 `go run ./cmd/assetbuild -check` 里校验该受管区块与当前产物列表完全一致。这样今后新增组件只需跑一次 `assetbuild`，不需要手工维护 `.gitignore`。
3. 执行 `git rm --cached` 将这 277 个生成物从 git 索引移除（本地磁盘保留）。
4. 同步所有构建与开发入口，在 `go build` / `go test` 前先执行 `go run ./cmd/assetbuild`：
   - `.github/workflows/go-test.yml`（`unit` 与 `integration` 两个 job 的 Build / 测试步骤之前）
   - `.air.toml`（`cmd` 构建命令串上 `go run ./cmd/assetbuild && go build ...`）
   - `scripts/dev.sh`、`scripts/deploy.sh`（如有构建步骤）
   - `README.md` 与 `AGENTS.md`「常用命令」补一行首次克隆初始化说明：`go run ./cmd/assetbuild`

## 涉及文件

- `cmd/assetbuild/main.go`、`.gitignore`
- `.github/workflows/go-test.yml`、`.air.toml`、`scripts/dev.sh`、`README.md`、`AGENTS.md`

## 验收（全部满足才算完成）

- 在全新的 `git worktree add /tmp/clean-check HEAD` 里（未生成状态）：
  运行一次 `go run ./cmd/assetbuild` 后，`go run ./cmd/assetbuild -check`、`go build ./...`、`go test ./pkg/builder/...` 全部通过。
- `git ls-files` 中不再包含任何带 `由 go run ./cmd/assetbuild` 标记的文件及 `.gz` 预压缩静态资产。
- `bash scripts/check-all.sh` 全绿通过。

---
通用要求见 [README.md](README.md)。
