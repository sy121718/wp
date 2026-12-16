# T15 · 合并依赖结构体：order（试点一）

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：T14
- **并行性**：可与 T16、T17 并行（各自独占模块）

## 背景与证据

order 的依赖在**三处**重复：
- `OrderConfig`（13 字段）与 `OrderSetupDeps`（8 字段）重复声明 `Projects`、`Warehouses`；
- `orderservice.NewService(db, product, stock, stockRows, guest, webhooks, projects, warehouses, warehouseSource, stockProbe, currencies, membership)` 是 **12 个位置参数**，同一个库存对象因接口不同被传两次；
- `routes.go` 里 `orderstock.NewWarehouseSource(inventories)` 构造了 **2 次**（一次进 Config，一次进 Setup）。

清单：[data/duplicated-dep-fields.tsv](data/duplicated-dep-fields.tsv)。

## 做什么

1. `order` 只保留**一个** `OrderDeps`（命名字段）。`NewOrderModule(OrderDeps)`、`Setup(OrderDeps, ...)` 共用。需要拆给 service 与 handler 的部分由模块内部决定。
2. `orderservice.NewService` 改成接收 `ServiceDeps` 结构体（命名字段）。同一个库存对象满足 `StockOperator` 与 `StockRowLocator` 时只声明一个字段，由 service 内部转成两个窄接口。
3. `membership ↔ order` 的真环保留（`LinkMembership` 必填回接），不要拆。
4. `routes.go` 里 order 相关的适配器只构造一次，复用变量。
5. 更新所有调用点（含测试）。`orderservice.NewService` 调用点用 `grep -rn "orderservice.NewService(" --include=*.go .` 找全。

## 涉及文件

- `internal/module/order/inbound/http/order_router.go`、`internal/module/order/service/*.go`
- `internal/routers/routes.go`；`internal/module/order/**/_test.go`、`public/test/order/**`

## 验收（全部满足才算完成）

- 审计脚本 `dup_field_across_structs` 里不再有 `module == "order"` 的项。
- `grep -n "orderstock.NewWarehouseSource" internal/routers/routes.go | wc -l` 为 1。
- `go build ./... && go test ./internal/module/order/... ./public/test/order/... ./internal/routers/...` 通过。

## 注意

- 不改路由、权限、错误 key、业务校验和事务边界；纯装配重构。
- 这是 B5/B8 的**试点**：完成后在提交说明里贴出前后对比（结构体数、字段数、`routes.go` 中 order 相关行数）。

---
通用要求见 [README.md](README.md)。
