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

- 系统数据（权限 / 菜单 / 字典 / 默认配置）写在各表 `data` 段；业务数据与 `sys_i18n` 数据不进 schema。
- 模块词条默认源只维护在 `public/lang/{zh-CN,en-US}/<module>.json`；key 是扁平短标识（≤15 字符），种子必须 zh-CN + en-US 成对（改动后执行 `go run ./cmd/lang-seed --accept --write`）。
- 改结构直接改表文件；**不新增逐版本迁移链**。空库一次事务建完并写 `sys_baseline` 水位，摘要不符拒绝重放。
- 时间列：新表 `create_time`/`update_time`；业务时刻 `*_at`；统一 `timestamptz` + `time.Time`；软删除 `deleted_at`。
- 门禁：`raw_sql_boundary_test.go`（裸 SQL 只减不增）、`model_gorm_tag_test.go`（model 不声明列型）、`public/test/architecture/service_db_boundary_gate_test.go`。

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
- `server.mode=release` 下未开启 `require_rls_role` 会直接拒绝启动（连接身份是超级用户 / BYPASSRLS 同样由探针拒绝）；迁移与运维的管理连接必须显式设置 `database.allow_rls_bypass_in_release=true`（配 `require_rls_role=false`），启动期写 WARN 记录风险。非 release 保持原样。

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
go test ./public/test/architecture -run TestServiceDBBoundaryGate
bash scripts/check-i18n-keys-seeded.sh
```

## 事务上下文传播与泛型查询（T47）

事务句柄不再靠参数逐个下传到底：`pkg/database` 把它挂进 `context.Context`，下游用统一取库入口。

```go
// service 决定事务边界（签名以 Tx 结尾，对齐 public/test/architecture/tx_boundary_scan_test.go）
_, err := database.WithTx(ctx, s.db, func(tx *gorm.DB) (struct{}, error) {
    // 1) fn 拿到的 tx.Statement.Context 已绑定本事务
    //    → 后续 database.DB(ctx, m.db) / database.Query[T](ctx, m.db) 自动加入本事务
    // 2) 同时已处于「提交后回调」作用域，可以投递提交后才执行的工作
    if err := m.AppendTx(tx.Statement.Context, row); err != nil {
        return struct{}{}, err
    }
    return struct{}{}, nil
})
```

| 入口 | 语义 |
|---|---|
| `database.WithTxCtx(ctx, tx, projectID)` | 把活跃事务与（可选）RLS 工程 id 挂进 ctx |
| `database.ActiveTx(ctx)` | 取回 `(tx, projectID, ok)`；不在事务中时 `ok == false` |
| `database.InTx(ctx)` | 当前 ctx 是否处于活跃数据库事务中 |
| `database.DB(ctx, fallback)` | ctx 有事务 → 返回绑好 ctx 的 tx；否则 `fallback.WithContext(ctx)` |
| `database.Query[T](ctx, fallback)` | `gorm.G[T](DB(ctx, fallback))`，即官方 v1.31.2 泛型查询 + 连接选择 |

```go
// model 里只写一份强类型查询，事务内外同一份代码
post, err := database.Query[Post](ctx, m.db).Where("id = ?", id).First(ctx)
rows, err := database.Query[Post](ctx, m.db).Where("status = ?", "published").Find(ctx)
```

`Query[T]` **只做连接选择 + `gorm.G[T]` 透出**，不是仓储基类：

- 严禁在此之上造 `BaseRepository[T]` / `BaseCRUDService[T]`；列型、业务规则、事务边界仍归各模块 model/service。
- 事务由 `WithTx` / `rls.InProjectScopeTx[R]` 决定，`Query[T]` 不会自己开事务。
- `Query[T]` 的链式方法里 `Limit` / `Offset` 只接一个 `int`（v1.31.2 原生签名）。
- `fallback` 请传真实连接。传 `nil` 且 ctx 里没有活跃事务时，拿到的是构造在空 `gorm.DB` 上的查询对象：构造不 panic，但终端方法会在空句柄上解引用 nil。`nil` 只用于「调用方确定此刻必有活跃事务」。

### 提交后异步（`pkg/task`）

```go
// 事务内投递，最外层 COMMIT 之后才启动；回滚则彻底丢弃
runner.Go(tx.Statement.Context, func(ctx context.Context) error { ... })
```

`pkg/task` 的 `AfterCommit` / `EnterTxScope` 由 `database.WithTx` 与 `rls.InProjectScopeTx` 各自在「唯一入口」接入一次：嵌套事务只在最外层提交后触发一次，内层回滚不会提前丢弃外层登记的回调。是否需要持久化与重试决定用谁：

| 需求 | 用 |
|---|---|
| 请求收尾、可丢（通知、审计、触发重建） | `task.Runner`（`Go` 提交后启动，`Wait` 停机排空） |
| 必须成功、可重试、跨进程 | `pkg/queue` |

### 三条硬纪律

1. **事务内禁止并发查库**：PostgreSQL 单条 `*sql.Tx` 不支持多 goroutine 并发发 SQL。`database.InTx(ctx) == true` 时不要用 `task.Run` / `task.Both` / `task.Map` 并发查询，并发聚合一律放在事务外。
2. **禁止 `Updates(struct)` 零值陷阱**：结构体更新会跳过零值字段；需要把字段写成零值时用 `map[string]any` 或 `Select` 明确列名。
3. **禁止新增 `AutoMigrate` 与隐式 Model Hook**：表结构唯一来源是 `public/schema`；`BeforeCreate` / `BeforeUpdate` 等 9 个隐式回调方法的存量已登记为只减不增台账。门禁：`public/test/architecture/gorm_guard_test.go`（`TestNoAutoMigrateInInternal` / `TestNoNewGORMModelHooks`）。

### 验收

```bash
go test -race -count=1 ./pkg/database/... ./pkg/rls/... ./pkg/task/... ./cmd/...
go test -count=1 ./public/test/architecture -run 'TestNoAutoMigrateInInternal|TestNoNewGORMModelHooks'
```
