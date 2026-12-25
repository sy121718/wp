# go_wp 后台业务模板全量迁移台账（最终交付版）

## 一、基线、交付 HEAD 与并行现场保护

- **开工 HEAD**：`9b4362a19264c01429a0938139f1881bb58b79c4`（分支 `main`，未推送、未操作业务库）
- **交付业务 HEAD**：`156c7e7f9`（后续仅追加本目录文档提交，业务与文档严格分离）
- **工具版本**：Go `go1.27.5 linux/amd64` · Node `v24.19.0` · Python `3.12.13`
- **终盘点对账**：
  - `后台逐文件.tsv`：`start=356, end=356, added=0, removed=0, changed=127`（与 127 份 `已迁移` 精确 1:1 对齐）
  - `外围边界.tsv`：`start=40, end=40, added=0, removed=0, changed=0`（零后台控件/写入协议泄漏）
- **总代码变更**（`9b4362a19..156c7e7f9`）：`127 files changed, 1083 insertions(+), 1478 deletions(-)`（**净减 395 行**）
- **并行工作区保护核验**：开工前已存在的 237 处未提交修改全部保留未覆盖、未还原、未夹带提交。`git diff --stat 9b4362a19..156c7e7f9 -- <受保护模板/matrixdigits/pkg/view/public/lang>` 为**空**。

受保护并行文件清单（全程只读未写）：
- `internal/templates/admin/content/drawers/article_seo_drawer.html`（Batch 02）
- `internal/templates/admin/content/components/article_import.html`（Batch 02，新增）
- `internal/templates/admin/product/components/product_seo_panel.html`（Batch 03）
- `internal/templates/admin/project/theme_settings.html`（Batch 07）
- `internal/templates/admin/layout.html`、`partials/ai_fab.html`、`partials/seo_*.html`（Batch 10）
- `pkg/builder/components/matrixdigits/enhance.ts` 及并行迁移测试目录

## 二、逐批提交与统计闭合（356 份后台 + 40 份外围）

| 批次 | 模块 | 提交号 | 实改（已迁移） | 已合规 | 专用保留 | 受阻 | 合计 |
|---|---|---|---:|---:|---:|---:|---:|
| 01 | `overview` `analytics` `traffic` | `f42eb4917` | 11 | 14 | 2 | 0 | 27 |
| 02 | `content` `contenttemplate` `comment` | `d5b572abb` | 11 | 8 | 3 | 0 | 22 |
| 03 | `product` | `4a8af6b1e` | 12 | 32 | 6 | 0 | 50 |
| 04 | `inventory` `purchase` | `61cf4bde6` | 23 | 17 | 3 | 0 | 43 |
| 05 | `order` `cart` `payment` `membership` | `43f3478ec` | 14 | 30 | 8 | 0 | 52 |
| 06 | `system` `user` `my` `masterdata` | `43634b0f9` | 23 | 15 | 5 | 0 | 43 |
| 07 | `project` `page` `block` `navigation` `l10n` | `0695c74c5` | 20 | 18 | 1 | 0 | 39 |
| 08 | `ai` `imbot` `knowledge` `livechat` `mail` | `156c7e7f9` | 13 | 37 | 8 | 0 | 58 |
| 09 | `media` | —（零改动） | 0 | 1 | 1 | 1 | 3 |
| 10 | `partials` `_root` | —（零改动） | 0 | 7 | 12 | 0 | 19 |
| **主清单合计** | — | **8 个业务提交** | **127** | **179** | **49** | **1** | **356** |
| 外围边界 | `site` `workbench` `components` `fragments` `testdata` | —（零改动） | — | — | — | — | **40** |

**模板指标变化（`盘点.py` 前后对比）**：
- `x-table` 命中：`99` → **`117`**（+18）
- `x-field` 命中：`106` → **`113`**（+7）
- `x-empty` 命中：`119` → **`122`**（+3）
- `x-action` 命中：`8` → **`9`**（+1）
- `强关联` 命中：`142` → **`139`**（-3）
- **新增 JS 请求与资产影响**：**0**（未修改任何 TS/CSS 源与生成资产，`assetbuild -check` 与 `check-assets-fresh.sh` 通过）。

## 三、六个代表入口样板结果

| 代表入口 | 结论 | 概要 |
|---|---|---|
| `admin/overview/purchase_overview.html` | 已合规 | 保留 `poov-to` 原生日期 + `sr-only` label，避免影响 `x-date-range` |
| `admin/order/discounts.html` | 已合规 | 完整复用 `x-table`、`x-time-range`、`x-badge`、`x-switch`、`x-action`、金额有效性 |
| `admin/product/product_tags.html` | 已迁移（`4a8af6b1e`） | 合并连续三层 `<div class="stack">` 为单层 |
| `admin/inventory/inventory_warehouses.html` | 已合规 | 外层批量 form 下保留表格外行操作隐藏 form |
| `admin/order/order_new.html` | 已合规 | 保留 `data-order-lines` 并行数组与元字符串金额契约 |
| `admin/system/menus.html` | 已迁移（`43634b0f9`） | 旧 `badge(...)` 与裸 `<span class="badge">` 统一迁为 `<span x-badge tone="...">`（保留 `int` 分支比较） |

## 四、迁移中发现并修复的真实缺陷（7 处）

1. **`traffic/components/top.html`**（B01）：原数据格 `data-label` 写死“查询”，改为按 `.Kind` 一次求 `dimLabel` 共用于 `<th>` 和 `<td data-label>`。
2. **`overview/warehouse_overview.html`**（B01）：补齐工程选择 `select` 的 `x-filter-field sr-only` 可访问标签与 `id="whov-project"`。
3. **`order/components/order_profit.html:10`**（B05）：修复 `money(profitprofitAmount, cur)` 拼写错误为 `money(profit.ProfitAmount, cur)`。
4. **`order/order_pending.html:62-63`**（B05）：修复 `badge(label, tone)` 参数颠倒，改为 `<span x-if="..." x-badge tone="warn">`。
5. **`payment/drawers/transaction_detail.html:23`**（B05）：补齐 `tx.Status` 的 `requires_action` 分支。
6. **`mail/mail.html`**（B08）：移除 `#tpl-account-test-{{a.ID}}` 内重复的 `data-write-status`。
7. **`mail/mail_contacts.html`**（B08）：补齐隐藏删除表单 `contact-del-{{c.ID}}` 缺失的 `{{csrfField()}}`。

另修复多处 `<tr>` 直挂 hidden input（移入首列 `<td>`）、`tone="warning"` → `tone="warn"`、`translation_editor.html` 文本域 `:aria-label`、以及 `theme.html` `#tpl-theme-create` 缺失 `for/id` 关联。

## 五、关键门禁约束与专用保留/受阻原因

- **Jet 指令实测约束**：`<span x-badge>` 必填 `tone`（词表 `ok|warn|danger|mute|info|success`）；`<template x-switch>` 的 `x-case` 按字符串比较，`int` 型枚举字段保留 `{{if}}` 分支。
- **徽标短标签门禁**：`public/test/architecture/templates/props_contract_test.go` 的 `TestComponentPropsCallSitesAreExplicit` 硬性要求全仓 `badgeCalls >= 190`（当前 191 处，通过），因此已合规 `{{badge(...)}}` 保留。
- **Batch 09 `media_upload.html`（唯一受阻项，严禁强迁）**：存在 7 项硬缺口需改 Go 后端或 `pkg/view/ui` 才能无损接线（`category_id` 缺失、`defaultTransport` 丢弃 `body.data`、未下发整数 `maxBytes`、并发语义差异、重试语义过宽、`setTransport` 全局单例且无分类选择器插槽、`media_single_source_gate_test.go` 白名单约束）。
- **动态行与专用交互保留**：订单/采购/调拨三套动态行独立保留；`data-tree-table`、`grant_menu_tree.html`、`data-attach-pick`、`data-ai-fab-file`、工作台协议、`livechat`/`mail` 画布编辑器与 `media.html` 双视图均完整保留。
- **外围边界 40 份**：零后台控件、写入协议或 HTMX 泄漏（详情见 `外围边界.tsv` 与证据包 `outer-boundary-summary.md`）。

## 六、终验门禁结果（详见证据包 `logs/final-*.log`）

- `go run ./cmd/assetbuild -check`：**EXIT=0**
- `bash scripts/check-assets-fresh.sh`：**EXIT=0**
- `go run ./cmd/jet-html-data -check`：**EXIT=0**
- `bash scripts/check-jetcheck.sh`：**EXIT=0**
- `bash scripts/check-template-presentation.sh`：**EXIT=0**
- `bash scripts/check-write-attributes.sh`：**EXIT=0**
- `bash scripts/check-write-fields.sh`：**EXIT=0**
- `bash scripts/check-write-combinations.sh`：**EXIT=0**
- `bash scripts/check-i18n-keys-seeded.sh`：**EXIT=0**
- `bash scripts/check-ts-typecheck.sh`：**EXIT=0**
- `bash scripts/check-js-controls.sh`：**EXIT=0**（19 + 55 = 74 个测试文件）
- `go test -count=1 ./pkg/view/... ./cmd/ui-showcase ./cmd/jetcheck ./cmd/jet-html-data ./internal/templates`：**EXIT=0**
- `bash scripts/check-viewtest.sh`：**EXIT=0**（`public/test/viewtest` 0.462s、`public/test/viewtest/templates` 11.408s）
- `go test -count=1 ./public/test/architecture/templates`：**EXIT=0**（1.687s）
- `git diff --check 9b4362a19..156c7e7f9`：**EXIT=0**

## 七、未验风险与历史基线违规（严格如实单列）

1. **隔离库直请求 / 撤权 / 落库（`D06`）**：按任务边界禁止操作现有业务库，未执行 `check-write-endpoints.sh`、`ui-gate.sh` 与隔离库实写读回。
2. **多视口真实浏览器截图与 build-tag 用例（`F03`/`F04`）**：`320/768/1440` + 200% 缩放截图及暗色/减少动画视觉验收未全量执行；`TestFollowupWarehouseOverviewBrowser`、`TestRound2IndexingLazyLoadAndViewportsBrowser` 处于 build tag 后未执行。
3. **非本轮改动导致的既有架构/功能测试失败（未越权修改）**：
   - `TestBadgeMarkupStaysInPartial`：受保护并行文件 `internal/templates/admin/content/components/article_import.html:7` 1 处手写 `<span class="badge badge-mute">`。
   - `TestMediaSingleSourceGate`：`internal/tools/writecontracts/browser.go:58` 与 `pkg/view/ui/templates/ui/upload_queue.jet:20`（注：`media_single_source_gate_test.go` 处于工作区并行修改中）。
   - `public/test/mail/feature` 预存 2 处失败：`TestMailContactsPageRendersEmpty`（硬编码 `"<thead><tr>"`）与 `TestMailCampaignsPageRenders`（未改动的 `mail_campaigns.html`）。
4. **验收矩阵分布（`验收记录.tsv`，38 行）**：通过 `18` / 部分通过 `18` / 未验（无隔离库） `1` / 受阻 `1`。

## 八、回滚顺序指引（仅说明，未执行回滚）

各批次彼此独立且未改动公共资产或 Go 接口，如需按需回滚，按提交逆序逐个 `git revert --no-edit <sha>`（先文档后业务，不影响工作区其他并行修改）：
1. 文档提交（本文件所在 commit）
2. `156c7e7f9`（Batch 08）
3. `0695c74c5`（Batch 07）
4. `43634b0f9`（Batch 06）
5. `61cf4bde6`（Batch 04）
6. `4a8af6b1e`（Batch 03）
7. `43f3478ec`（Batch 05）
8. `d5b572abb`（Batch 02）
9. `f42eb4917`（Batch 01）

## 九、证据包与表索引

- [后台逐文件.tsv](后台逐文件.tsv)（356 行 × 20 列，100% 闭合）
- [外围边界.tsv](外围边界.tsv)（40 行 × 8 列，100% 闭合）
- [批次.tsv](批次.tsv)（10 批汇总）
- [验收记录.tsv](验收记录.tsv)（A01–F07，38 行）
- 证据归档包（含 `samples-report.md`、`reports/batch-01..10.*`、`reports/outer-boundary.*`、`logs/`、`snapshot-start/`、`snapshot-end/`）：见最终交付回复路径。
