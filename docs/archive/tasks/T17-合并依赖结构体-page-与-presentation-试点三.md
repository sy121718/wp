# T17 · 合并依赖结构体：page 与 presentation（试点三）

- **优先级**：P1　**工作量**：L（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：T14
- **并行性**：可与 T15、T16 并行（page 与 presentation 一起做，它们互为真环）

## 背景与证据

- `PageModuleConfig`（13 字段）与 `PageLinkDeps`（8 字段）有 5 个字段重复；`NewPageModule` 里有一段纯搬运（`Blueprints`、`BuildQueue`、`Products`、`StructureTemplate`、`CheckoutCountries` 逐个拷贝）；`Service.Link` 里 8 段手写 `if d.X != nil { s.x = d.X }`。
- `PresentationModuleConfig`（15 字段）与 `PresentationLinkDeps`（8 字段）有 8 个字段重复，`presentation_router.go` 里 8 处 `X: c.X` 搬运。
- page ↔ presentation 的真环通过闭包 `LinkPage()` 回传，`Link` 里把一个 `Presentation` 展开成 4 个内部字段。

## 做什么

1. page、presentation 各保留一个 `Deps`；去掉 Config→LinkDeps 的逐字段拷贝（直接把同一个 Deps 交给 service）。
2. `Link` 的 nil 合并抽成统一小工具（与 T16 共用，先做的人负责放到 `pkg/` 下一个小包，另一个复用）。
3. 保留真环，但把 `LinkPage()` 闭包 + `PageLinkPeer`（27 个方法的大接口，`presentation/contract/page_link.go`）评估能否拆成 2–3 个窄接口（按 page 实际用到的调用）。**不要在本任务里改变环本身**，那是 T24 的范围。
4. 更新调用点与测试。

## 涉及文件

- `internal/module/page/inbound/http/page_router.go`、`internal/module/page/service/page_service.go`
- `internal/module/presentation/inbound/http/presentation_router.go`、`internal/module/presentation/service/presentation_service.go`
- `internal/routers/routes.go` 及对应测试

## 验收（全部满足才算完成）

- 审计脚本里 `page`、`presentation` 的 `dup_field_across_structs` 与 `copy_mappings` 清零。
- `go build ./... && go test ./internal/module/{page,presentation}/... ./public/test/{page,presentation}/... ./internal/routers/...` 通过。
- **发布产物字节不变**：`go test ./pkg/builder/ -run TestJetViewByteEquivalent` 通过。

## 注意

- page_publish.go 3367 行、presentation_publish.go 2125 行是业务逻辑，**不要在本任务里拆**。

---
通用要求见 [README.md](README.md)。
