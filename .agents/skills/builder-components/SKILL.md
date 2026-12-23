---
name: builder-components
description: 新增或修改 go_wp 可视化组件：cmd/make-component、core.AtomSpec[P]、Jet/CSS、enhance.ts 资产构建与组件门禁。
---

# 可视化组件

## 先读

- [AGENTS.md](../../../AGENTS.md)「架构不变量 1/2/4/5」。
- [docs/guide/builder-and-publishing.md](../../../docs/guide/builder-and-publishing.md)。
- `pkg/builder/core/atom.go`、`cmd/make-component/main.go`。

## 核心规则

1. **脚手架与规范**：用 `go run ./cmd/make-component [-display "..."] [-hint "..."] [-interactive] [-ext] <name>` 生成骨架（小写字母开头、仅小写字母/数字、2–31 字符），定义 `core.Atom[P]` + `core.AtomSpec[P]` 并在 `init()` 注册组件与 `//go:embed` 模板；`jet.go` 只负责 `CompileCSS` / `BuildView`。
2. **动态绑定与文案**：
   - 动态字段经 `Node.Bindings` 存白名单字段/集合/媒体绑定（不是 Query DSL）；
   - 模板用 `t("key", "中文兜底")`（≤15 字符扁平 ASCII），同步登记 `public/lang/{zh-CN,en-US}/<module>.json` 并跑 `go run ./cmd/lang-seed --accept --write`。
3. **交互脚本与沙箱**：
   - 交互逻辑写 `enhance.ts`（默认 `DeferViewport` 幂等导出），由 `cmd/assetbuild` 打包并自动维护 `.gitignore`；组件脚本不得直调 `htmx.*`。
   - 编辑器画布预览 `iframe` 启用 `sandbox`（不透明源），父子通信仅走 `postMessage`（`TestIframeSandboxGate`）。
4. **边界红线**：
   - 构建期确定性输出（不写当前时间、随机数或不稳定 map 遍历），不做控制面 DB 写、不处理访客请求；
   - 媒体统一走 `ctx.self.openMediaPicker(...)`；宽度用 `min()/clamp()` 防越界，hover 包 `@media (hover: hover)`。

## 刷新与验收

```bash
go run ./cmd/gen-components
go generate ./pkg/builder/... ./internal/builder/...
go run ./cmd/assetbuild && go run ./cmd/assetbuild -check
go test ./pkg/builder/... ./public/test/architecture -run TestIframeSandbox
bash scripts/check-components-generated.sh && bash scripts/check-component-colors.sh
bash scripts/check-frontend-naming.sh && bash scripts/check-static-scans.sh
```
