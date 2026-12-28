# 测试分层与门禁排错

运行范围遵守[测试通则](../../AGENTS.md#测试)，选用例见[测试与门禁技能](../../.agents/skills/testing-and-arch-gates/SKILL.md)和[测试目录](../../public/test/CLAUDE.md)。

## 分层

| 层 | 位置 | 依赖 | 用途 |
|---|---|---|---|
| 模块单测 | `internal/module/<mod>/...` | 无 PG | 纯逻辑、装配、DTO 校验 |
| 页面渲染单测 | `internal/templates/...`、`public/test/viewtest/...` | 无 PG | Jet 真实执行、短标签、失败出口 |
| Feature 链路 | `public/test/<mod>/feature/` | 真实 PG（模板库） | 真实 handler → service → DB |
| 架构门禁 | `public/test/architecture/` | 纯静态 | 分层/形状/契约扫描 |

```bash
# 日常：只跑本次改动相关的包 / 用例
go test ./internal/module/<mod>/...
go test ./public/test/<mod>/feature -run 'TestA|TestB'
go test ./public/test/architecture -run 'TestContractStructsAliasDTO'

# 收尾：每个 feature 包整包一次（不要改一处跑一次整包）
go test ./public/test/<mod>/feature
```

- **不要**随手 `go test ./...`；全量只在用户明确要求时执行。
- 真实 PG 夹具会复制已载入 `public/schema` 的模板库：`support.NewMigratedPGTestDB(t)`。
- 禁止手抄 `CREATE TABLE`；`AutoMigrate` 不是简化版建表（列型会分叉）。
- 核对 PG、Redis 依赖和用例实际执行情况。跳过需记录原因，不能据此声称已通过。

## 断言规则

- 断言**等式**而不是各自的值（两侧之和 == 总量；不同粒度展开后相等）。
- 错误响应：断言状态码 + 对外文案；断言**不含**内部原文（SQLSTATE / 表名 / 列名）。
- 页面：断言真实 HTML 片段（含闭合标签），不只断言 200。
- 计数断言写清口径（哪批行、哪个时间窗）。
- 测试验证需求：不为迁就旧断言弯曲业务实现；不保留错误架构。

## 高频门禁与报错定位

| 门禁 | 命令 | 典型失败 → 修法 |
|---|---|---|
| DTO 文件命名 | `go test ./public/test/architecture -run TestDTO` | 文件名不是 `<mod>_req.go`/`<mod>_resp.go` → 改名，不拆包 |
| Controller 职责 | `-run 'Test(ControllerFileNames\|ControllerNoInfraImport\|ControllerNoPaginationMath\|ControllerHandlersStayOrchestrationOnly)'` | 按 [分层判据](../../AGENTS.md#分层判据) 检查数据库访问与分页计算的归属 |
| 写表单属性 | `bash scripts/check-write-attributes.sh` | 旧 `data-write-*` / 多个 hx 方法 / 缺 target+swap → 按 [docs/ui-components.md](../ui-components.md) 标准写 |
| 原生交互 | `bash scripts/check-htmx-api.sh` | 检查是否重新引入旧请求属性、事件、运行时调用或文件 |
| 模板文案 key | `bash scripts/check-i18n-keys-seeded.sh` | key 超 15 字符 / 缺 zh-CN 或 en-US / 动态拼接 → 改短语义 key 并补 seed |
| 裸 SQL | `go test ./public/test/architecture -run TestNoNewRawSQL` | 新增 `db.Raw/Exec` → 用 GORM 链式；只减不增 |
| 事务边界 | `-run TestServiceWritePathsHaveTransactionBoundary` | 两次以上写入不在同一事务 → service 内 `database.WithTx`/`…Tx` |
| model 列型 | `-run TestModelMustNotDeclareInferableColumnType` | model tag 写了 `type:` → 类型只存在于 schema |
| 模板逻辑 | `-run 'TestTemplatesDoNotComputeMoney\|TestTemplatesDoNotAccumulate'` | 模板里求和/金额计算 → 归 service |
| 模板指针 | `-run TestNoDanglingDocsPointers` | 引用了不存在的 `docs/*.md` → 建文件或删指针 |
| 契约方向 | `go test ./public/test/architecture -run TestContractPackagesDoNotReachForbiddenBuilderPackages` | contract 反向 import builder/core → 用窄接口 |
| 契约复制 | `-run TestContractStructsAliasDTO` | contract 结构体与 dto 同形 → `type X = <mod>dto.Y` |
| 空态表头 | `bash scripts/check-empty-state-table-head.sh` | 空态吃掉 `<thead>` → 空态整行进 `tbody`（`colspan`） |
| 权限缺口 | `bash scripts/check-permission-gaps.sh` | 路由有、策略缺（403）或权限目录指向已删端点 → 补/删 SQL 行 |
| 组件注册 | `bash scripts/check-components-generated.sh` | 新组件目录未刷新 `builtins.go` → `go run ./cmd/gen-components` |
| 写端点字段 | `bash scripts/check-write-fields.sh <模块>` | 模板 `name` 与 DTO 字段不一致 → 先 `go run ./cmd/write-contracts`，再修字段名 |

启发式门禁绿灯不等于没问题：**结论前回读语义**，台账/预算类判据双向登记（新增与清理未同步都失败）。

## 常用验收组合

```bash
# 后端模块
go build ./...
go test ./internal/module/<mod>/... ./public/test/<mod>/feature -run <Case>
go test ./public/test/architecture -run TestServiceDBBoundaryGate
go test ./public/test/architecture -run TestInternalErrorLeakGate

# 后台页面（模板适配单元测试、真实渲染与模板源码门禁）
go test ./internal/templates/... ./public/test/viewtest/... ./public/test/architecture/templates
bash scripts/check-write-attributes.sh
bash scripts/check-htmx-api.sh
bash scripts/check-i18n-keys-seeded.sh

# 全量门禁（用户明确要求时）
bash scripts/check-all.sh            # 含 go vet 与 workbench 测试
bash scripts/check-all.sh --with-db  # 含需要数据库的判据
```

## 排错顺序

1. 先看失败信息指向的**判据与文件**，不先改测试。
2. 判断是「新形状未迁移」还是「判据已过期」：前者修实现，后者按证据更新判据并说明理由。
3. 只跑失败用例定位；修复后再跑该包一次。
4. 收口时反查过期注释、重复实现与形状漂移，让改动区域比动手前更少。

## 测试夹具与并发

- 真实 PG：`support.NewMigratedPGTestDB(t)` 复制已载入 schema 的模板库；每用例独立库，不共享可变状态。
- 内存级子系统替身（对标 `laravel/go` `*test`，无需外部 Redis / Asynq / SMTP）：
  - 缓存：`cache.UseMemory(t)`（测试结束自动还原，支持 `SetJSON`/`GetJSON`/`RememberJSON`/`TTL`/`MGetBytes`）；
  - 队列：`memQ := queue.UseMemory(t)`（记录入队载荷，支持 `memQ.Count(taskType)` 与 `memQ.Drain(ctx)` 同步消费已注册 Handler）；
  - 邮件：`sender := mailer.NewMemorySender()`（捕获发出邮件，`sender.Sent()` / `sender.Last()` 断言）；
  - 时钟：`fake := clock.NewFake(start); ctx := fake.With(ctx); fake.Advance(2 * time.Hour)`（测优惠券/会员/会话过期免 `time.Sleep`）。
- 真实 Redis 协议需求：由 `miniredis.RunT(t)` 或 support 分配隔离 DB；不可用 `t.Skip`。
- 并发：默认 `go test` 并发执行包；涉及共享文件/全局变量的用例必须隔离或串行。
- 夹具只放公共形状（项目、权限、模板库），业务数据在用例内建；不要跨用例复用可变行。
- 表格驱动用例写清 `name`，失败时能直接定位「谁在什么条件下应当怎样」。

```go
func TestReasonCreateRejectsBadCode(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	if db == nil { return }
	// 建最小业务事实 → 调 handler → 断言状态码 + 对外文案
}
```

## 门禁台账（预算只减不增）

- 模板手写空态 / 徽标等台账类判据：**改好一处就同步下调数字**，理由写进提交信息。
- 预算双向核对：新增手写实现会红，清理后不更新预算也红。
- 豁免清单条目必须写理由，且反向核对「豁免仍能命中文件」；条目不再命中即失败。
- 门禁绿灯不等于没问题：启发式判据结论前回读语义。

## 提测前检查单

1. 本次改动的定向单测/feature 用例通过。
2. `go build ./...` 干净；生成物（assetbuild/gen-components/write-contracts）无意外漂移。
3. 相关门禁脚本通过；没有新增豁免或放宽判据。
4. 收口：过期注释、重复实现、形状漂移已清理。

## 最小 feature 测试模板

```go
package feature

func TestReasonCreateAndReload(t *testing.T) {
	f := newFixture(t)               // 夹具内用 support.NewMigratedPGTestDB(t)
	if f == nil { return }
	rec := httptestPostForm(f.engine, "/admin/inventory/reason/create", url.Values{
		"projectId": {f.projectID}, "code": {"vip_out"}, "name": {"VIP 出库"}, "sort": {"0"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("创建应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `role="status"`) {
		t.Fatal("成功响应必须是共享提示片段")
	}
	// 断言落库事实（按业务等式，而不是各自的值）
	assertReasonCount(t, f.db, f.projectID, 1)
}
```

- 夹具 `newFixture` 在包内共享构造方式，但每个用例独立库/事务；不要跨用例复用可变行。
- 失败用例断言 4xx + 对外文案，并断言响应**不含**表名/SQLSTATE。
