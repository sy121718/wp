# T16 · 合并依赖结构体：product（试点二）

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：T14
- **并行性**：可与 T15、T17 并行

## 背景与证据

product 的 `Templates` 一个依赖在约 10 处出现（`ProductLinkDeps`、`ProductSetupDeps`、`DetailTemplateDeps`、`SetupProductRoutes`/`SetupProductPages` 的参数、`NewProductPageHandle`、`routes.go` 的 Link 与 Setup 各一次……）。
`Projects`、`Presentations` 也重复。service 的 `ProductLinkDeps` 有 14 个字段，常见写法是手写 `if d.X != nil { s.x = d.X }`。

## 做什么

1. 一个 `ProductDeps` 覆盖构造、晚接、挂载。保留真环：`product ↔ inventory` 的 `Link`。
2. `SetupProductRoutes`、`SetupProductPages` 等函数改为接收 `ProductDeps` 里的字段子集，不再各自带一堆位置参数。
3. `Link` 里的 nil 合并抽成小工具函数（例如 `link.Set(&s.x, d.X)`），不要每个字段写 3 行。
4. 评估 `product/outbound/*` 4 个适配包：**本次核实它们全部有真实逻辑（DTO 映射/404 兜底/缓存）**，不要删除。

## 涉及文件

- `internal/module/product/inbound/http/product_router.go`、`internal/module/product/service/product_service.go`、`product_detail_template_ops.go`
- `internal/routers/routes.go`；`internal/module/product/**/_test.go`、`public/test/product/**`

## 验收（全部满足才算完成）

- 审计脚本 `dup_field_across_structs` 里不再有 `module == "product"` 的项；`duplicate_link_types` 不含 `product:*`。
- `go build ./... && go test ./internal/module/product/... ./public/test/product/... ./internal/routers/...` 通过。

## 注意

- 同 T15：纯装配重构，行为不变。

---
通用要求见 [README.md](README.md)。
