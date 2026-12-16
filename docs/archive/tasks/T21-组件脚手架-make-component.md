# T21 · 组件脚手架：go run ./cmd make component <name>

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批2
- **前置依赖**：T19、T20
- **并行性**：否

## 背景与证据

新增一个组件要手写 7 个文件：`<c>.go`、`jet.go`、`<c>.jet`、`<c>.css`、`enhance.ts`、`assets/enhance.js`（生成）、`<c>_test.go`。
实测 73 个组件目录里 28 个是 7 个文件，每个都要照抄相同的骨架（`Register`、`Palette`、`Validate`、`DeclareFeatures`、`BuildView`、`CompileCSS`、`go:embed`……）。

## 做什么

1. 提供 `go run ./cmd make component <name> [--atom]`（或 `scripts/new-component.sh`），从一个**经过测试的模板目录**（建议 `pkg/builder/components/_template/`，用下划线前缀避免被注册）渲染出 7 个文件，替换名字与类型。
2. 生成的组件默认包含：一条通过的最小测试、令牌兜底合规的 CSS 骨架（用 `var(--sky-c-*, #兜底)`、`@hover`/`@active` 成对、`-webkit-` 前缀成对）、`t("key","兜底")` 取词示例。
3. 生成后自动提示还需做的事：登记词条（T02 的流程）。
4. 文档：`docs/` 下新增 `adding-a-component.md`（10 行以内）。

## 涉及文件

- `cmd/` 下新增子命令或 `scripts/new-component.sh`、`pkg/builder/components/_template/`、`docs/` 目录下的 `adding-a-component.md`

## 验收（全部满足才算完成）

- 用它生成 `demo` 组件：`go build ./... && go test ./pkg/builder/... ./public/test/architecture/...` 通过，且 `check-all.sh` 的 CSS/令牌/前缀门禁通过。
- 生成后**没有手改任何共享文件**（依赖 T19、T20）。验证后删除 `demo`。

---
通用要求见 [README.md](README.md)。
