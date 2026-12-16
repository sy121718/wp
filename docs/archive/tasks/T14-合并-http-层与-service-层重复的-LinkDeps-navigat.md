# T14 · 合并 http 层与 service 层重复的 LinkDeps（navigation、product）

- **优先级**：P1　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

`NavigationLinkDeps`、`ProductLinkDeps` 在 `inbound/http` 与 `service` 两层**各定义一份**，http 版本大多只是转发给 service 版本（`product_router.go:421` 的 7 个字段 vs `product_service.go:52` 的 14 个字段）。
改一个依赖要同时改两个结构体和中间的搬运代码。

## 做什么

1. http 层删除自己的定义，用类型别名指向 service 的那一份：`type ProductLinkDeps = productservice.ProductLinkDeps`。
2. http 独有的字段（需要在 http 层额外包装的，例如把 `d.Templates` 包成适配器再交给 service 的）挪到 `ProductSetupDeps`，或让 service 自己包装。
3. navigation 同理。
4. 重跑审计脚本确认。

## 涉及文件

- `internal/module/product/inbound/http/product_router.go`、`internal/module/product/service/product_service.go`
- `internal/module/navigation/inbound/http/navigation_router.go`、`internal/module/navigation/service/navigation_service.go`
- `internal/routers/routes.go`（调用处）

## 验收（全部满足才算完成）

- 审计脚本 `duplicate_link_types` 为 `[]`。
- `go build ./... && go test ./internal/module/{product,navigation}/... ./internal/routers/...` 通过。

## 注意

- 这一条是 T15–T17 的前置清理，建议先做。

---
通用要求见 [README.md](README.md)。
