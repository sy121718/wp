# 数据库：Schema、RLS、泛型事务与分页

判据见 [AGENTS.md](../../AGENTS.md)「数据库」「写操作」「架构不变量」。本文只给写法与验收。

## 结构唯一来源：`public/schema`

- 一表一文件：`public/schema/tables/<表>.sql`；全局对象 `base.sql`；启动期补齐 `defaults.sql`；装载顺序 `order.txt`。
- 文件内按固定段序书写，`schema.Apply` 统一执行：

```sql
-- @phase pre
-- @phase ddl
CREATE TABLE IF NOT EXISTS reason_codes (
  id uuid PRIMARY KEY,
  project_id uuid NOT NULL,
  code text NOT NULL,
  name text NOT NULL,
  create_time timestamptz NOT NULL DEFAULT now(),
  update_time timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
-- @phase constr
-- @phase idx
CREATE UNIQUE INDEX IF NOT EXISTS reason_codes_project_code_uq
  ON reason_codes (project_id, code) WHERE deleted_at IS NULL;
-- @phase fk
-- @phase comment
-- @phase data
```

- 系统数据（词条 / 权限 / 菜单 / 字典 / 默认配置）写在各表 `data` 段；业务数据不进 schema。
- 模块词条分片放 `public/schema/tables/sys_i18n/<mod>.sql`；key 是扁平短标识（≤15 字符），种子必须 zh-CN + en-US 成对。
- 改结构直接改表文件；**不新增逐版本迁移链**。空库一次事务建完并写 `sys_baseline` 水位，摘要不符拒绝重放。
- 时间列：新表 `create_time`/`update_time`；业务时刻 `*_at`；统一 `timestamptz` + `time.Time`；软删除 `deleted_at`。
- 门禁：`raw_sql_boundary_test.go`（裸 SQL 只减不增）、`model_gorm_tag_test.go`（model 不声明列型）、`scripts/check-service-db-boundary.sh`。

## Model 只做本表访问

```go
type Reason struct {
	ID        string    `gorm:"column:id;primaryKey"`
	ProjectID string    `gorm:"column:project_id;not null"`
	Code      string    `gorm:"column:code;not null"`
	Name      string    `gorm:"column:name;not null"`
	CreatedAt time.Time `gorm:"column:create_time;not null"`
}

func (Reason) TableName() string { return "reason_codes" }
```

- 只写列名与约束语义，**不写类型**（`type:varchar(64)` 之类交给 schema）。
- 跨模块不读别人的表；聚合内原子组合可以在本 model 内 join，跨聚合事务归 service。
- 分页筛选 / count / limit 与 offset 在 model/service 完成（见下）。

## RLS：工程作用域

```go
func (m *Model) List(ctx context.Context, projectID string, limit, offset int) (rows []*Reason, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Reason{}).Limit(limit).Offset(offset).Find(&rows).Error
	})
	return rows, err
}
```

- `rls.InProjectScope` 在事务内设置工程作用域；带 FORCE 策略的表在缺作用域时表现为「不存在」。
- 只有 id 的入口必须先**逐工程探测归属**再进事务，不得退化成「不限工程」。
- `rls.ScopeTx(tx, projectID)` 给已在事务内的写入补作用域（`…Tx` 方法）。
- RLS 顺序：先 `InProjectScope` → 再把连接角色换成非超级 → 最后 `require_rls_role=true`。

## 泛型事务

```go
// 返回值的工程内事务（Go 1.27 泛型；Paging/Result 自动满足分页接口）
res, err := rls.InProjectScopeTx(ctx, db, projectID, func(tx *gorm.DB) (*pagination.Result[*Reason], error) {
	items, err := listTx(tx)
	if err != nil { return nil, err }
	return &pagination.Result[*Reason]{Items: items, Total: total, Page: page, Limit: size}, nil
})

// 不带 RLS 的通用事务
out, err := database.WithTx(ctx, db, func(tx *gorm.DB) (SomeResult, error) { … })
```

- 写操作涉及两处以上持久化时必须在同一事务；事务边界由 service 决定，句柄从 model 下传。
- 签名约定：传 tx 的方法以 `Tx` 结尾（`AppendTx` / `UpdateTx`）。
- 读-改-写必须行锁或原子 SQL；批量要么全成要么全败，拒绝时把可定位数据放 `data.items`。
- 门禁：`public/test/architecture/tx_boundary_scan_test.go`（启发式，绿灯不等于没问题）。

## 分页

后端（service/model）只用数据库分页工具：

```go
page, limit := pagination.ParsePageParams(query.Page, query.Limit)
total := m.Count(ctx, filter)
page = pagination.ClampPage(page, limit, total)        // 越界夹页
rows := m.List(ctx, filter, limit, pagination.PageOffset(page, limit))
// 或内存切片：pagination.Slice(all, page, size)
```

统一容器（自动满足 `pkg/view.PageList`）：

```go
type ReasonPageResp struct {
	Rows []*ReasonResp
	pagination.Result[*ReasonResp] // 提供 Paging() pagination.Page
}
```

- 页面渲染时 `pageview.RenderPage` 会经 `AttachPagination` 注入 `Pagination`，模板用 `{{pagerBar(.Pagination, .["req_path"])}}`。
- 前端职责（`pagination.Window`/`Derive`/`PageBase`/`QueryURL` 与金额显示）不在 service 做；金额求和、库存合计归 service。

## 验收

```bash
go test ./internal/module/<mod>/... 
go test ./public/test/<mod>/feature -run <Case>   # 真实 PG，按用例下探
go test ./public/test/architecture -run 'TestModelGormTags|TestRawSQL|TestTxBoundary'
bash scripts/check-service-db-boundary.sh
bash scripts/check-i18n-keys-seeded.sh
```
