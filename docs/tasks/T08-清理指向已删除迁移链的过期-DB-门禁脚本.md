# T08 · 清理指向已删除迁移链的过期 DB 门禁脚本

- **优先级**：P2　**工作量**：S（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批0
- **前置依赖**：无
- **并行性**：可并行

## 背景与证据

两个只读巡检脚本的文案和判据还指向**已不存在的「迁移 262」**：
`scripts/check-inventory-sku-format.sh`、`scripts/check-stock-sku-prefix-collisions.sh`（另 `scripts/README.md` 也提到）。
`public/migrations` 已在提交 `531fcfeb0`（11-15）删除，结构改由 `public/schema` 唯一管理。
这两个脚本现在全部通过（命中 0 行），但它们保护的是一个**已经不存在的迁移**——要么该升级成对现行入库入口的守卫，要么该删。

## 做什么

1. 读两个脚本，确认它们检查的数据条件（`inventory_stocks.sku_code` 带仓码前缀 / 为空）现在是由哪里保证的（入库入口 `inventory` 模块的校验）。
2. 若入口校验已覆盖：删除这两个脚本，并从 `scripts/check-all.sh` 的 `DB_SCRIPTS` 里移除，同步 `scripts/README.md`。
3. 若需要保留巡检价值：把文案里的"迁移 262"改成现行说明（"历史脏数据巡检"），保留脚本。
4. 无论哪种，**不要**自动删数据。

## 涉及文件

- `scripts/check-inventory-sku-format.sh`、`scripts/check-stock-sku-prefix-collisions.sh`、`scripts/check-all.sh`、`scripts/README.md`

## 验收（全部满足才算完成）

- `bash scripts/check-all.sh --db-only` 通过。
- `grep -rn "迁移 262" scripts` 无输出。

---
通用要求见 [README.md](README.md)。
