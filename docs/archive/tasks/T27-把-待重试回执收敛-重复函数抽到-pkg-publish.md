# T27 · 把「待重试回执收敛」重复函数抽到 pkg/publish

- **优先级**：P3　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批3
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

`page` 与 `presentation` 的 service 里有一组几乎完全相同（相似度 ≥0.91）的函数，约 100 行：
`startPendingReceiptConvergenceScheduler`（1.00）、`oldestPendingReceiptAge`、`PendingReceiptBacklog`、`logPendingReceiptConverge`、`PendingReceiptStatus`，以及 `ensureActionTargetUnused`（1.00）。
（其余 10 个相似度 ≥0.7 的函数共 276 行，包括 `pathIdentities`、`verifyDeactivatedPathOwner`、`ListActionTargetReferences`、`ListPageTemplateRefsTx`/`ListInstanceTemplateRefsTx`。）
**不要合并 page 与 presentation 两个模块**：分析显示它们的发布代码绝大部分是各自的业务逻辑。

## 做什么

1. 先跑 `python3 scripts/audit-tools/dup-publish.py` 复核清单。
2. 把相似度 ≥0.9 的回执收敛函数抽成 `pkg/publish` 里的小组件（接收各自的存储读口作为参数）；page、presentation 各自调用。
3. 保持行为与日志文案不变。

## 涉及文件

- `internal/module/page/service/page_publish.go`、`internal/module/presentation/service/presentation_publish.go`、`pkg/publish/*`

## 验收（全部满足才算完成）

- 重跑 `dup-publish.py`：相似度 ≥0.85 的函数数从 7 降到 ≤2。
- `go test ./pkg/publish/... ./internal/module/{page,presentation}/... ./public/test/{page,presentation,publication}/...` 通过。

---
通用要求见 [README.md](README.md)。
