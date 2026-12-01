# T24 · 打断 service 层 3 条「每个最优解都必须断」的依赖

- **优先级**：P1　**工作量**：L（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批3
- **前置依赖**：T13、T23
- **并行性**：三条可并行

## 背景与证据

对 13 个模块的 service 层环做精确的最小断环求解（不依赖排序假设）：最少要断 **14 条**；其中 **3 条在每个最优解里都必须断**：

1. **`publication → page`**：`publication` 只用了 `page` 的**一个**窄方法 `PagePathKindLookup.KindsOfPaths`，且通过 setter 接入（`publication/service/publication_service.go:34` 的 `SetPagePathKinds`，由 `routes.go` 的 `publications.SetPagePathKinds(pageSvc)` 调用）。**最容易断。**
2. **`page → navigation`**、3. **`presentation → navigation`**：`page` 持有完整的 `navigation.NavigationService`（`page/service/page_service.go:57`，构造参数）；反方向 `navigation → page/presentation` 已经只用窄端口（`PageMenuStalePort.MarkMenuStaleTx`、`PresentationStalePort.MarkInstanceMenuStaleTx/MarkInstanceNavigationStaleTx` 等）。

完整分析：[data/feedback-arc-service.txt](data/feedback-arc-service.txt)。其余 22 条是"部分最优解里会断"的可选边，方向由业务决定，见 T25。

## 做什么

1. `publication → page`：让 `page` 在调用 `publication` 时把路径类型作为参数传入（或 `page` 向 `publication` 注册一个函数值）；`publication` 不再 import `page/contract`；删掉 `SetPagePathKinds` setter。
2. `page/presentation → navigation`：先**读代码**确认 page 对 `NavigationService` 实际用了什么（类型级统计里没有直接调用，说明它是被当作参数传给编译管线的——查 `pipeline`/`assembleCompile` 的用法）。
   然后把依赖收窄为一个只含"编译期解析菜单"所需方法的读口；`navigation` 去实现它。
3. 每条边一个提交，附上改前改后的审计数字。

## 涉及文件

- `internal/module/publication/service/*`、`internal/module/page/service/page_service.go`、`internal/module/presentation/service/*`、`internal/module/navigation/*`、`internal/routers/routes.go`

## 验收（全部满足才算完成）

- `python3 scripts/audit-architecture.py` 中 `feedback_arc_analysis_service.must_cut_in_every_optimal_solution` 为 `[]`，`optimum_cut` 比 14 小。
- `go test ./internal/module/{publication,page,presentation,navigation}/... ./public/test/{publication,page,presentation,navigation}/...` 通过；**发布产物字节不变**（`TestJetViewByteEquivalent` 通过）。

## 注意

- `page`/`presentation` 的发布路径是核心主链（AGENTS.md 不变量 2），回归测试必须全绿。

---
通用要求见 [README.md](README.md)。
