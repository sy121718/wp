# 新增内置组件指南

1. 生成组件骨架并自动刷新注册：
   ```bash
   go run ./cmd/make-component -display "显示名" -hint "简短描述" [-interactive] [-ext] <name>
   ```
2. 默认在 `pkg/builder/components/<name>/` 生成 `core.Atom[P]` 契约骨架（`-ext` 时生成到 `internal/builder/extensions/<name>/`）。根据需要编辑 `.go` / `jet.go` / `.jet` / `.css`（及 `-interactive` 时的 `enhance.ts`，交互函数按 `DeferViewport` 幂等约定导出）。
   - 如果修改了 `enhance.ts` 或 `DefaultProps`，运行：`go run ./cmd/assetbuild && go run ./cmd/workbench-contracts`
   - 如果在 `.jet` 里使用了 `t("key", "中文兜底")`，在 `public/lang/{zh-CN,en-US}/<module>.json` 补中英文两条记录并运行 `go run ./cmd/lang-seed --accept --write`（不再手改 sys_i18n.sql）。
3. 验证（无需手改 `builtins.go` 或任何测试计数）：
   ```bash
   go test ./pkg/builder/...
   bash scripts/check-components-generated.sh
   ```
