---
name: builder-components
description: 新增或修改 go_wp 可视化组件时使用：cmd/make-component、core.AtomSpec[P]、Props/Jet/CSS、assetbuild、动态绑定与组件门禁。
---

# 可视化组件

## 何时触发

- 新增组件、修改组件 Props/Jet/CSS/交互脚本。
- 需要节点动态字段（`Node.Bindings`）或组件调色板元数据。
- 组件生成物/资产/门禁报红。

## 先读

- [AGENTS.md](../../../AGENTS.md)「架构不变量 1/2/4/5」「前端层与入口」。
- [docs/guide/builder-and-publishing.md](../../../docs/guide/builder-and-publishing.md)。
- `pkg/builder/core/atom.go`、`pkg/builder/core/component.go`、`cmd/make-component/main.go`。

## 操作清单

1. 生成骨架：
   ```bash
   go run ./cmd/make-component [-display "显示名"] [-hint "提示"] [-interactive] [-ext] <name>
   ```
   组件名小写字母开头、仅小写字母/数字、2–31 字符。
2. 组件规范 `core.Atom[P]` + `AtomSpec[P]`：
   ```go
   var Widget = core.Atom[Props]{
       Spec: core.AtomSpec[Props]{
           TypeName: "core.button", DisplayName: "按钮", Hint: "基础按钮",
           PaletteCategory: "基础组件", DefaultProps: map[string]any{"text": "按钮"},
           ContentKeys: []string{"text"}, Translatable: []string{"text"},
       },
   }
   func init() {
       core.Register(Widget, nodeViewOf)
       core.RegisterTemplate("button", buttonTemplate) // //go:embed button.jet
   }
   ```
3. `jet.go` 暴露 `CompileCSS` / `BuildView`；模板只做结构与样式，不做业务计算。
4. 刷新注册与资产：
   ```bash
   go run ./cmd/gen-components
   go generate ./pkg/builder/... ./internal/builder/...
   go run ./cmd/assetbuild
   ```
5. 动态字段用 `Node.Bindings`（`map[string]PropBinding`）；只存白名单字段/集合/媒体绑定，不是 Query DSL。
6. 新增文案写 Jet 模板 `t("key", "中文兜底")`，并登记 `public/lang/{zh-CN,en-US}/<module>.json` 后运行 `go run ./cmd/lang-seed --accept --write`；key 扁平短标识（≤15 ASCII）。
7. 交互脚本走 `enhance.ts` + `assets/enhance.js`，默认按 `DeferViewport` 幂等函数导出；交互原语库与画布特效组件（如 `ditherbg`）及访客实时互动组件（如 `entitycomments`，支持商品/文章评论开关、实时评分汇总 `ratingSummary`、已购认证、语言筛选与匿名脱敏）均遵循同一打包管线，控件不得直接调 `htmx.*`。运行 `go run ./cmd/assetbuild` 后同步保留其自动维护的 `.gitignore` 区块。
8. 画布预览沙箱约定：可视化编辑器画布预览 `iframe` 启用 `sandbox`（不透明源），桥接脚本、选中/标尺/标线与几何手势/批处理通过 `postMessage` 消息通道同步，禁止跨框直接操作父页或子文档内部，受 `TestIframeSandboxGate` 门禁守护。

## 边界红线

- 构建期组件不做控制面 DB 写、不处理访客请求。
- 确定性构建：不写构建时刻/随机数/不稳定遍历顺序。
- 媒体单一入口：组件字段经 `ctx.self.openMediaPicker(...)`，不自行拼上传。
- 几何/宽度用 `min()/clamp()`，不留横向越界；hover 规则包 `@media (hover: hover)`。

## 验收

```bash
go test ./pkg/builder/components/<name>/... ./pkg/builder/...
go test ./public/test/architecture -run TestIframeSandbox
bash scripts/check-components-generated.sh
bash scripts/check-component-colors.sh
bash scripts/check-frontend-naming.sh
bash scripts/check-static-scans.sh
go run ./cmd/assetbuild && go run ./cmd/assetbuild -check
```
