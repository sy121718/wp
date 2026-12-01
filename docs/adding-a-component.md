# 新增内置组件指南

1. 生成组件骨架并自动刷新注册：
   ```bash
   go run ./cmd/make-component -display "显示名" -hint "简短描述" [-interactive] <name>
   ```
2. 根据需要编辑 `pkg/builder/components/<name>/` 下的 `.go` / `jet.go` / `.jet` / `.css`（及 `-interactive` 时的 `enhance.ts`）。
   - 如果修改了 `enhance.ts` 或 `DefaultProps`，运行：`go run ./cmd/assetbuild && go run ./cmd/workbench-contracts`
   - 如果在 `.jet` 里使用了 `t("key", "中文兜底")`，在 `public/schema/tables/sys_i18n.sql` 补中英文两条记录。
3. 验证（无需手改 `builtins.go` 或任何测试计数）：
   ```bash
   go test ./pkg/builder/...
   bash scripts/check-components-generated.sh
   ```
