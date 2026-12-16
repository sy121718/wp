# T28 · 拆分 3MB 的 sys_i18n.sql

- **优先级**：P2　**工作量**：M（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批4
- **前置依赖**：T02
- **并行性**：否

> **状态（2026-12-04）**：已被任务书 `i18n_l10n_architecture_plan.md` 的 1/2 层改造取代 —— 词条源迁到 `public/lang/{zh-CN,en-US}/<module>.json`（`go:embed`），`sys_i18n` 的 SQL `data` 段与分片整体删除，装载改由 `pkg/i18n.SyncDefaults` 承担。本任务不再单独执行。

## 背景与证据

`public/schema/tables/sys_i18n.sql` 有 **3.0MB**，任何界面 key 的新增都改它，并行分支必然冲突，diff 也不可读。

## 做什么

1. 在**不改变装载结果**的前提下，把词条数据段拆成多个文件（例如按 `remark` 里的来源目录分组：`sys_i18n.admin.sql`、`sys_i18n.components.sql`、`sys_i18n.workbench.sql`……）。
2. `schema.Apply` 的段序与文件装载顺序必须**确定**（`public/schema/order.txt`）。
3. 先写一个对比脚本：拆分前后空库建库后 `SELECT item_key, lang, item_value, category FROM sys_i18n ORDER BY 1,2` 的指纹必须一致。
4. 更新 `cmd/schema-split`（生成器）使其按新规则输出，避免下次再合并回去。

## 涉及文件

- `public/schema/tables/sys_i18n*.sql`、`public/schema/order.txt`、`cmd/schema-split/*`

## 验收（全部满足才算完成）

- `go test ./public/schema/...` 与 `bash scripts/tests/test_schema_package.sh` 通过。
- 拆分前后 `sys_i18n` 内容指纹一致；`bash scripts/check-i18n-keys-seeded.sh` 通过。

## 注意

- `sys_baseline` 摘要会变化，按仓库既有流程处理（`scripts/schema-adopt.sh` 默认只核验）。

---
通用要求见 [README.md](README.md)。
