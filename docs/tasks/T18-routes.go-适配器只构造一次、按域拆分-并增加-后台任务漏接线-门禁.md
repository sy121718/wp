# T18 · routes.go：适配器只构造一次、按域拆分，并增加「后台任务漏接线」门禁

- **优先级**：P1　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批1
- **前置依赖**：T15–T17 完成后更顺（可先做适配器去重）
- **并行性**：适配器去重可先做

## 背景与证据

`internal/routers/routes.go`：636 行、60 个 import。
- 适配器重复构造：`assignables.New(adminMod.Service)` **5 次**、`purchasestock.New(inventories, inventories, inventories)` 2 次、`orderstock.NewWarehouseSource(inventories)` 2 次。
- 服务被反复手传：`projects` 28 次、`pageSvc` 19 次、`products` 16 次、`inventories` 14 次（随 T12/T13 变窄后更清楚）。
- 后台任务靠 12 行 `a.tasks = append(a.tasks, xMod.Tasks()...)` 手工登记，**漏加一行该模块的任务就不会启动，且不报错**（B12）。

## 做什么

1. （S）适配器只构造一次：在 `installModules` 里用局部变量复用，例如 `assignable := assignables.New(adminMod.Service)`。
2. （M）把 `installModules` 按域拆成 `installCore / installContent / installCommerce / installAI`（或你认为更合理的 3–5 个域），每个返回一个具名的服务集合结构体（**显式、不引入容器、不用反射**），各自放在 `internal/routers/install_<域>.go`。
3. （S）新增一条架构测试 `public/test/architecture/background_tasks_wired_test.go`：扫描所有 `internal/module/*/inbound/http/*_router.go` 里导出的 `Tasks()` 方法，断言它们在 `internal/routers` 里被调用；缺一个就报「模块 X 有 Tasks() 但未接线」。
4. （S）同理加一条：每个模块的 `Setup`/`Link` 方法都有调用点。

## 涉及文件

- `internal/routers/routes.go`、`internal/routers/install_*.go`（新增）
- `public/test/architecture/background_tasks_wired_test.go`（新增）

## 验收（全部满足才算完成）

- `wc -l internal/routers/routes.go` ≤ 300；`grep -c 'assignables.New' internal/routers/*.go` 为 1。
- 临时删掉某个模块的 `a.tasks = append(...)`，新增的门禁测试必须变红（验证后恢复）。
- `go build ./... && go test ./internal/routers/... ./public/test/architecture/...` 通过。

## 注意

- 路由注册顺序、中间件链、`Setup` 调用顺序不得改变；拆分只是搬代码。

---
通用要求见 [README.md](README.md)。
