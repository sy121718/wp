# T34 · 其余模块：分页计数与夹页收敛回 Service，并加门禁

## 背景

AGENTS.md：后端做数据库分页筛选 / count / limit / offset，交总数、当前页、每页条数等事实；`pagination.ClampPage` / `Slice` 归 service/model。控制器只做「解析请求 → 调 Service → 选模板」。

已完成的样板（照抄即可）：

- `c76970b42` content：`ContentService.ListPage`（count + `ClampPage` + list，返回 `Items/Total/Page/Limit`）
- `c76970b42` mail：`ListContacts` / `ListCampaigns` / `CampaignReport` 在 Service 内越界重取，响应带 `Page/PageSize`
- `c76970b42` membership：`ListAssignmentsPage` 在**同一事务**内 count + 夹页 + 取数

## 证据（2026-12-01 扫描，控制器仍在做分页编排）

### A. 控制器自己算 offset

| 文件 | 行 |
|---|---|
| internal/module/i18n/inbound/http/i18n_handle.go | 72 `(page - 1) * i18nEntryPageSize` |
| internal/module/order/inbound/http/order_handle.go | 470 |
| internal/module/order/inbound/http/return_handle.go | 103 |
| internal/module/order/inbound/http/coupon_handle.go | 147 |
| internal/module/order/inbound/http/order_shipment_handle.go | 241 |
| internal/module/user/inbound/http/customer_page_handle.go | 399、936 |

### B. 控制器手写总页数 / 夹页

| 文件 | 行 |
|---|---|
| internal/module/inventory/inbound/http/inventory_page_handle.go | 291 `pages := int((total + int64(limit) - 1) / int64(limit))` |
| internal/module/purchase/inbound/http/purchase_shared_handle.go | 172 同上 |

### C. 控制器先 Count* 再 List*（两次调用拼一页）

| 文件 | Count 调用行 |
|---|---|
| internal/module/masterdata/inbound/http/masterdata_handle.go | 213 `CountChanges`、234 `CountEntities` |
| internal/module/purchase/inbound/http/sources_handle.go | 197 `CountSources` |
| internal/module/purchase/inbound/http/purchases_handle.go | 406 `CountPurchaseOrders` |
| internal/module/inventory/inbound/http/inventory_warehouse_sku_handle.go | 72 `CountWarehouseSKUsByFilter` |
| internal/module/inventory/inbound/http/inventory_page_handle.go | 252 `CountMovements` |
| internal/module/inventory/inbound/http/inventory_transfer_handle.go | 81 `CountTransfers` |

> 不属于本任务：`block/blocks_handle.go:308 CountBlockReference`（引用计数，不是分页）、`order_handle.go:598 CountryLabel`（误命中）、`content/article_translations_handle.go` 里第二次 `Count`（区分「真无文章 / 搜不到」，已核对保留）。

## 步骤（按模块一个提交）

每个模块：

1. 在 Service（及其 contract 端口）加 `List…Page(ctx, req) (*…PageResp, error)`：
   - 规范化 `page/size`（沿用模块现有默认值与上限）；
   - `total := Count…`；`page = pagination.ClampPage(page, size, total)`（**注意参数顺序 `(page, size, total)`**）；
   - `total == 0` 直接返回空列表、`Page: 1`；否则按 `pagination.PageOffset(page, size)` 取本页；
   - 同屏两个数字回答同一批行时（总数 + 本页），如模块已有 `TransactionScoped` / `…Tx`，放进同一事务（参考 membership）。
2. 响应对象带 `Items / Total / Page / Size(或 Limit)`；已有 JSON 响应如需加字段，只加不改名。
3. 控制器改为一次调用，直接用返回的 `Page/Size/Total` 组 `pagination.Page`；删掉控制器里的 offset、页数、夹页、二次查询。
4. 更新该模块控制器测试的 service stub（补新方法、删旧 Count/List 依赖）。
5. 若该控制器在 `public/test/architecture/controller_orchestration_test.go` 有登记，按门禁提示**下调** `max`。

建议顺序：order（4 处同形，先做）→ user → inventory → purchase → masterdata → i18n。

## 最后加门禁

在 `public/test/architecture/` 新增纯扫描测试：`internal/module/*/inbound/http/**/*.go`（不含 `_test.go`）里禁止出现：

- `pagination.ClampPage(`、`pagination.PageOffset(`、`pagination.Slice(`
- 正则 `\(page\s*-\s*1\)\s*\*`
- 正则 `\(total\s*\+\s*int64\(` （手写总页数）

失败信息指向修法：「改到 Service 的 List…Page，参考 content.ListPage / membership.ListAssignmentsPage」。不留白名单。

## 验收

```bash
rg -n "ClampPage|PageOffset\(|\(page\s*-\s*1\)\s*\*|\(total\s*\+\s*int64\(" internal/module/*/inbound/http -g '!*_test.go'   # 0 命中
go test ./internal/module/{order,user,inventory,purchase,masterdata,i18n}/... 
go test ./public/test/architecture/ ./public/test/{order,user,inventory,purchase,masterdata}/... 
```

## 注意

- 不改路由、权限、错误 key、模板字段名；页面上看到的分页链接字节应不变（越界页码收敛到末页的行为与现状一致）。
- 读取失败的提示语境可能从「读取总数失败」并成「读取列表失败」（content 已这样处理），改测试断言时在提交说明里写明。
