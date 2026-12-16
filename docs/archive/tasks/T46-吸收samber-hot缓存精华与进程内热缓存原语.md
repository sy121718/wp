# T46：吸收 samber/hot 缓存精华与进程内热缓存原语

- **优先级**：P1
- **状态**：待执行
- **设计来源**：对标 `github.com/samber/hot`（Hot Object Tracker）核心设计并逐项修正其工程缺陷，结合 `go_wp` 自身 `pkg/cache`、`pkg/clock`、`pkg/i18n` 与 `internal/module/admin/service` 的真实热点场景落地。
- **核心原则**：**不直接引入 `samber/hot` 第三方依赖**（避开其 `prometheus/client_golang` 传递依赖、`WithSharding` 漏锁 data race、`Loader` 缺少 `context.Context`、`SizeBytes` 慢反射等问题），**零新增外部依赖**将其真正有价值的 6 项能力原生吸收进 `go_wp`。

---

## 一、铁律与红线（执行全程不得违反）

1. **零新增第三方依赖**：`go.mod` 不得新增任何依赖；只允许使用 Go 标准库（含 `hash/maphash`、`sync/atomic`、`math/rand/v2`、`slices`）及仓库现有依赖（`pkg/clock`、`pkg/jsonx`、`golang.org/x/sync/singleflight`、`github.com/redis/go-redis/v9`）。
2. **依赖方向单向**：`pkg/cache`、`pkg/i18n` 严禁 `import internal/**`。
3. **共享态与进程内缓存边界清晰**：
   - 登录 Session、限流计数、分布式锁等**跨实例共享状态**一律留在 Redis 共享缓存（`pkg/cache` 顶层函数），**禁止**放进进程内 `LocalCache`；
   - `LocalCache` 仅用于容忍短 TTL/可重建的进程内热点读加速；
   - 小体量全量常驻词库/配置快照优先用 `atomic.Pointer` 不可变快照无锁读，不强塞进 LRU/SIEVE。
4. **可测时钟**：所有新增的 TTL / Stale / 过期判定统一走 `pkg/clock.Now()`（`go_wp/pkg/clock`），单元测试必须使用 `clock.WithFixed` 或 `clock.NewFake` 推进时间，**禁止**在测试里用长 `time.Sleep` 赌时序。
5. **代码简洁可读**：单文件保持职责清晰，不搞过度抽象，不造 8 种/9 种冗余淘汰算法；不修改与本任务无关的工作区既有未暂存改动，**严禁 `git add -A`**。

---

## 二、具体实施清单（共 4 项）

### 任务 1：在 `pkg/cache/` 新增生产级进程内分片热缓存 `LocalCache[K, V]`

新增文件：
- `pkg/cache/sieve.go`（纯 SIEVE 淘汰核心，非并发安全、由外层分片锁保护）
- `pkg/cache/local.go`（分片并发安全壳、独立负缓存、SWR、Jitter、CopyOnRead/Write、`Remember` / `GetMany`、`Stats`、可选 Janitor 与 `Close`）
- `pkg/cache/local_test.go`（完整单测、`-race` 高并发分片压测、基准测试）

#### 1.1 SIEVE 淘汰核心（`pkg/cache/sieve.go`）
实现 NSDI'24 SIEVE 算法（O(1) 插入/命中/淘汰，抗一次性扫描远超 LRU，代码约 100–130 行）：
- 内部结构：`sieveStore[K comparable, V any]`，维护哈希表 `items map[K]*sieveNode[K, V]`、双向链表头尾 `head`/`tail`、扫描指针 `hand`、容量上限 `capacity`。
- 节点字段：`key K`、`val V`、`visited bool`、`prev, next *sieveNode[K, V]`。
- 基本操作：
  - `get(key K) (V, bool)`：命中置 `visited = true`（O(1)，**不移动链表节点**，比 LRU 更轻量）；
  - `peek(key K) (V, bool)`：只读不改 `visited`；
  - `set(key K, val V) (evicted bool, evictKey K, evictVal V)`：已存在则覆盖值并置 `visited = true`；不存在且 `len >= capacity` 时先按 SIEVE 规则推进 `hand`（遇到 `visited == true` 清零并前移，遇到 `visited == false` 淘汰该节点），再将新节点插入 `head`（初始 `visited = false`）；
  - `delete(key K) bool`：若待删节点正好是 `hand`，先将 `hand` 前移至 `node.prev`，再从链表与 map 移除；
  - `deleteExpired(nowNano int64, isExpired func(V, int64) bool) int`：供后台 Janitor 清理已过期节点；
  - `len() int`、`clear()`。

#### 1.2 `LocalCache[K comparable, V any]` 对外 API 与行为契约（`pkg/cache/local.go`）

```go
type RevalidateErrorPolicy int

const (
	DropOnError RevalidateErrorPolicy = iota // 后台刷新失败时丢弃已过 stale 窗口的旧值（默认）
	KeepOnError                              // 后台刷新失败时按短周期续命旧值，防止上游抖动打空缓存
)

type LocalOptions[K comparable, V any] struct {
	Capacity              int                   // 主缓存总容量（必填，>0；自动按分片数均分，每片至少 1）
	Shards                int                   // 分片数（<=1 为单分片；>1 自动向上取 2 的幂，如 16/32；每片独立 sync.Mutex）
	TTL                   time.Duration         // 默认新鲜期（<=0 表示永不过期）
	Stale                 time.Duration         // SWR 宽限期（>0 时，TTL 到期后在 Stale 内立返旧值并后台异步刷新）
	Jitter                time.Duration         // TTL 随机抖动上限 [0, Jitter)，防集中失效（雪崩）
	MissingCapacity       int                   // 独立负缓存池容量（>0 启用；不挤占主缓存热点容量）
	MissingTTL            time.Duration         // 负缓存 TTL（<=0 时回退为 min(TTL, 30s)，若 TTL<=0 则默认 30s）
	RevalidateErrorPolicy RevalidateErrorPolicy // 后台刷新失败策略（默认 DropOnError）
	RevalidateTimeout     time.Duration         // 后台/单飞回源超时上限（<=0 默认 30s）
	CleanupInterval       time.Duration         // 可选后台 Janitor 清理周期（<=0 不启后台协程）
	CopyOnRead            func(V) V             // 读出时深拷贝钩子（防调用方原地修改 slice/map 污染缓存）
	CopyOnWrite           func(V) V             // 写入时深拷贝钩子（防调用方写入后继续修改外部引用）
	OnEviction            func(key K, val V)    // 可选淘汰回调（在释放分片锁后调用，严禁在持锁期间回调业务代码！）
}

type LocalStats struct {
	Hits               int64
	Misses             int64
	StaleHits          int64
	NegativeHits       int64
	Evictions          int64
	Revalidations      int64
	RevalidationErrors int64
	Len                int
	MissingLen         int
}
```

必须实现的构造与核心方法：
- `NewLocalCache[K comparable, V any](opts LocalOptions[K, V]) *LocalCache[K, V]`
  - 分片哈希：**内置 Go 标准库 `hash/maphash`（`maphash.MakeSeed()` + `maphash.Comparable(seed, key)`）**，无需调用方手写 Hasher；
  - 容量分配：每个分片容量 `perShard = max(1, (opts.Capacity + shards - 1) / shards)`，**禁止**像 `samber/hot` 那样把总容量原样赋给每个分片导致内存放大 N 倍；
  - 每个分片独立持有一把 `sync.Mutex`，**绝不漏锁**；
  - 若 `MissingCapacity > 0`，同样按分片均分并在同分片锁下维护独立的 `sieveStore[K, missingEntry]`（同分片共用锁即可实现“写正值原子清除负缓存、查正缓存未命中原子查负缓存”，无二次加锁与竞态！）。
- `Get(key K) (val V, ok bool)`：
  - 命中新鲜值：`Hits++`，应用 `CopyOnRead` 返回 `(v, true)`；
  - 命中 Stale 值（无 loader）：`StaleHits++`，返回 `(v, true)`；
  - 彻底过期：删除并 `Misses++`，返回 `(zero, false)`；
  - 命中未过期负缓存：`NegativeHits++`，返回 `(zero, false)`。
- `Set(key K, val V)` / `SetWithTTL(key K, val V, ttl time.Duration)`：
  - 应用 `CopyOnWrite`；时间戳统一存 `int64` 纳秒（`clock.Now().UnixNano()`）+ 随机 Jitter；
  - 写入主缓存的同时，若开启负缓存则顺手删除该 key 的负缓存条目。
- `SetMissing(key K)` / `SetMissingWithTTL(key K, ttl time.Duration)`：
  - 仅在开启负缓存时写入负缓存池（未开启时静默 no-op，**不 panic**），并删除主缓存中该 key 的旧正值。
- `Delete(keys ...K)` / `Clear()` / `Len() int` / `Stats() LocalStats` / `Close()`：
  - `Close()` 幂等（`sync.Once`），若启用了 Janitor 必须同步等待后台协程退出（零 goroutine 泄漏）。
- `Remember(ctx context.Context, key K, loader func(context.Context) (V, error)) (V, error)`：
  1. 查主缓存：
     - **新鲜命中**：直接返回（`Hits++`）；
     - **Stale 命中**（`freshUntil <= now < staleUntil`）：`StaleHits++`，**立即返回旧值**，并启动异步后台刷新（必须按 key 去重，防止 stale 期内并发请求重复开 goroutine 刷新；上下文用 `context.WithoutCancel(ctx)` + `RevalidateTimeout`；若刷新成功则写回新值；若刷新返回 `ErrNotFound` 则写负缓存并删主缓存；若刷新报其他错误且策略为 `KeepOnError`，则将旧值 `freshUntil` 续命 `min(ttl, stale)`（至少 1s）并递增 `RevalidationErrors`；`DropOnError` 则递增 `RevalidationErrors` 并删除旧值）；
  2. 查负缓存：
     - 命中未过期负缓存：`NegativeHits++`，直接返回 `(zero, ErrNotFound)`（不回源）；
  3. 同步回源：
     - 检查 `ctx.Err()`；
     - 通过按 key 的 `singleflight.DoChan` 合并并发回源（使用 `context.WithoutCancel(ctx)` + `RevalidateTimeout`，避免首个请求取消连坐其他等待方）；
     - `loader` 返回 `ErrNotFound` 时自动调用 `SetMissing(key)` 并将 `ErrNotFound` 返回给调用方；
     - `loader` 返回成功值时写入缓存，并对**每个**等待方分别应用 `CopyOnRead` 返回独立副本。
- `GetMany(ctx context.Context, keys []K, batchLoader func(context.Context, []K) (map[K]V, error)) (map[K]V, error)`：
  - 先批量查主缓存与负缓存：新鲜命中直接收集；stale 命中立即收集旧值并异步按 key 去重触发单批刷新；负缓存命中直接跳过不进 `missing`；
  - 仅对真正未命中的去重差集 `missing` 调用一次 `batchLoader(loadCtx, missing)`；
  - 将 `batchLoader` 返回的键值对写入主缓存，未返回在结果 map 中的 `missing` 键自动写入负缓存（若开启负缓存）。

> **防死锁硬约束**：任何 `OnEviction`、`CopyOnRead`、`CopyOnWrite`、`loader`、`batchLoader` 回调均**严禁在持有分片 `sync.Mutex` 期间调用**！

---

### 任务 2：增强 Redis 共享缓存 `pkg/cache/cache.go` 与 `pkg/cache/memory.go`

改动文件：
- `pkg/cache/memory.go`
- `pkg/cache/cache.go`
- `pkg/cache/cache_test.go`

#### 2.1 `pkg/cache/memory.go` 接入 `pkg/clock`
- 将 `memory.go` 中的 `time.Now()` 全部替换为 `clock.Now()`（`go_wp/pkg/clock`），让单元测试可通过 `clock.WithFixed` 零延迟、确定性推进过期时间，无需 `time.Sleep`。

#### 2.2 新增共享负缓存哨兵与原语（`pkg/cache/cache.go`）
1. 导出哨兵错误：
   ```go
   // ErrNotFound 表示回源确认目标不存在；配合负缓存原语使用时会被短时缓存以防穿透。
   var ErrNotFound = errors.New("cache: not found")
   ```
2. 内部固定魔数哨兵字节：`var missingSentinel = []byte("\x00gowp:miss")`（绝不会与任何合法 JSON 冲突，因为合法 JSON 不以 `\x00` 开头）。
3. 新增函数 `RememberJSONWithMissing[T any]`：
   ```go
   func RememberJSONWithMissing[T any](
   	ctx context.Context,
   	key string,
   	ttl time.Duration,
   	missingTTL time.Duration,
   	jitter time.Duration,
   	loader func(context.Context) (T, error),
   ) (T, bool, error)
   ```
   - 先读原始字节：
     - 等于 `missingSentinel`：直接返回 `(zero, false, nil)`（不打 DB）；
     - 正常 JSON：反序列化返回 `(val, true, nil)`；
     - `redis.Nil`：走 `loadGroup.DoChan` + `context.WithoutCancel(ctx)` + `rememberLoadTimeout` 回源；
   - `loader` 返回 `errors.Is(err, ErrNotFound)`：以 `addTTLJitter(missingTTL, jitter)` 写入 `missingSentinel`，向所有等待方返回 `(zero, false, nil)`；
   - `loader` 返回其他错误：不写缓存，返回 `(zero, false, err)`；
   - `loader` 成功：序列化写入 `addTTLJitter(ttl, jitter)`，每个等待方各自反序列化独立副本返回 `(out, true, nil)`。

#### 2.3 新增 Redis 版 SWR 原语 `RememberStaleJSON[T any]`（`pkg/cache/cache.go`）
```go
func RememberStaleJSON[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	stale time.Duration,
	jitter time.Duration,
	keepOnError bool,
	loader func(context.Context) (T, error),
) (T, error)
```
- 内部轻量信封：
  ```go
  type staleEnvelope struct {
  	FreshUntil int64           `json:"f"`
  	Data       json.RawMessage `json:"d"`
  }
  ```
- Redis 物理过期时间设为 `addTTLJitter(ttl+stale, jitter)`，`FreshUntil = clock.Now().Add(addTTLJitter(ttl, jitter)).UnixNano()`。
- 读取逻辑：
  - 命中且 `clock.Now().UnixNano() < env.FreshUntil`：直接反序列化 `env.Data` 返回；
  - 命中但已过 `FreshUntil`（处于 `stale` 宽限期）：**立即反序列化旧 `env.Data` 返回**，并在后台通过带去重的异步单飞（例如独立 `staleRefreshGroup` + `context.WithoutCancel` + `rememberLoadTimeout`）静默刷新 Redis；
    - 刷新成功：写回新信封；
    - 刷新失败且 `keepOnError == true`：保持 Redis 中的旧值不删（并可选续命 `FreshUntil` 一小段，防止每次请求都触发后台刷新风暴）；
    - 刷新失败且 `keepOnError == false`：删除 Redis 中的过期键。
  - 未命中（`redis.Nil`）：同步走 `loadGroup.DoChan` 回源并写入新信封。

---

### 任务 3：两处真实进程内热点的无锁 / 防击穿改造

#### 3.1 `pkg/i18n/cache.go` 改为 `atomic.Pointer` 无锁不可变快照
- 现状问题：
  1. 每次模板 `t(...)` 都要竞争 `sync.RWMutex`；
  2. 每次 `Get(key, lang)` 都调用 `cloneLangMap(m)` 分配一个新的 `map[string]string` 塞进 `I18nResult.AllLangs`，经全仓核查 `AllLangs` 无任何外部消费方，造成高频渲染 GC 压力。
- 改造要求：
  1. 核查全仓 `I18nResult.AllLangs` 消费点（若全仓确无任何读点，直接移除 `AllLangs` 字段与 `cloneLangMap`；若测试里有断言，先核对测试意图后再决定是否清理过期断言，遵循 `AGENTS.md` 开发阶段不做无用兼容）；
  2. 定义不可变快照结构：
     ```go
     type i18nSnapshot struct {
     	data      map[string]map[string]string
     	httpCodes map[string]int
     	version   int64
     }
     ```
  3. `MemoryCache` 将 `mu sync.RWMutex` + 字段替换为 `snap atomic.Pointer[i18nSnapshot]`（写路径 `Update` 仍可用轻量 `writeMu sync.Mutex` 保证 `version` 严格递增并原子 `snap.Store(next)`）；
  4. `Get(key, lang)` 与 `GetVersion()` 彻底无锁（仅 `snap.Load()`），零 map 拷贝、零锁竞争；
  5. 新增 `pkg/i18n/cache_test.go`（或补充现有测试）：验证并发 `Get` + `Update` 在 `-race` 下零竞态、版本号单调递增，并附 `BenchmarkMemoryCacheGet` 验证无锁零分配性能。

#### 3.2 `internal/module/admin/service/menu.go` 菜单缓存切入 `cache.LocalCache`
- 现状问题（[menu.go:823-848](file:///home/sky/project/go/wp/internal/module/admin/service/menu.go#L823-L848)）：
  - 包级全局变量 `menuCacheMu` / `menuCache` / `menuCacheAt`（违反避免进程级全局可变状态原则，且测试间容易串味）；
  - TTL 到期瞬间所有并发请求同时打穿 DB（无 singleflight）；
  - DB 短暂抖动直接报错（无 SWR 容错）。
- 改造要求：
  1. 移除包级全局变量 `menuCacheMu` / `menuCache` / `menuCacheAt` 与全局函数 `invalidateMenuCache()`；
  2. 在 `admin` `Service` 结构体上挂载字段 `menuCache *cache.LocalCache[string, []adminmodel.MenuEntity]`，在 `NewService(...)` 中初始化：
     - `Capacity: 4`, `Shards: 1`
     - `TTL: menuCacheTTL`（保持原 TTL），`Stale: menuCacheTTL`（允许宽限期先返旧菜单 + 后台刷新），`RevalidateErrorPolicy: cache.KeepOnError`
     - `CopyOnRead: func(in []adminmodel.MenuEntity) []adminmodel.MenuEntity { return slices.Clone(in) }`
     - `CopyOnWrite: func(in []adminmodel.MenuEntity) []adminmodel.MenuEntity { return slices.Clone(in) }`
  3. `listEnabledMenusCached(ctx)` 改为直接调用 `s.menuCache.Remember(ctx, "enabled", func(loadCtx context.Context) ([]adminmodel.MenuEntity, error) { return s.mm.ListEnabled(loadCtx) })`；
  4. 原先调用 `invalidateMenuCache()` 的写路径统一改为 `s.invalidateMenuCache()`（内部调用 `s.menuCache.Delete("enabled")`；若 `s.menuCache == nil` 做 nil 防御以兼容裸 struct 构造的单元测试）；
  5. 在 `internal/module/admin/service/` 补充单元测试：验证高并发下过期只触发 1 次 DB 回源（singleflight）、stale 期先返旧值并后台刷新、写操作后失效生效。

---

### 任务 4：文档同步与全量验收

1. **文档同步**：
   - 在 [docs/guide/modules.md](file:///home/sky/project/go/wp/docs/guide/modules.md)（或 [docs/guide/README.md](file:///home/sky/project/go/wp/docs/guide/README.md) 现有 `pkg` 原语清单处）补充 `pkg/cache` 新原语说明：
     - `cache.LocalCache[K, V]`（SIEVE + 分片锁 + 独立负缓存 + SWR + CopyOnRead/Write + `GetMany`）
     - `cache.RememberJSONWithMissing` / `cache.RememberStaleJSON`
     - 三档缓存选型速查表（跨实例共享态 → Redis `pkg/cache`；单机高频可变热点 → `cache.LocalCache`；全量常驻只读快照 → `atomic.Pointer`）。
   - 在 [docs/archive/tasks/README.md](file:///home/sky/project/go/wp/docs/archive/tasks/README.md) 登记 T46 并标注完成状态。

2. **必跑验收命令（全部退出码为 0）**：
   ```bash
   go test -race -count=1 -v ./pkg/cache/... ./pkg/i18n/... ./internal/module/admin/service/...
   go test -bench=. -benchmem ./pkg/cache ./pkg/i18n
   go build ./...
   go vet ./...
   go test -count=1 ./public/test/architecture/...
   ```
   检查点：
   - `go.mod` / `go.sum` **零改动**；
   - `pkg/cache` 16 分片 × 64 goroutine `-race` 并发压测 0 竞态；
   - `LocalCache` 开启 Janitor 后调用 `Close()` 无 goroutine 泄漏；
   - `BenchmarkMemoryCacheGet`（`pkg/i18n`）单次读取无 map 克隆分配；
   - `git diff --cached --name-only` 仅包含本任务文件，**不触碰工作区既有无关未提交文件**。

3. **提交规范**：
   - 单独一次提交：`feat(cache,i18n,admin): 吸收 samber/hot 缓存原语并落地无锁词库快照与防击穿菜单缓存（T46）`

---

## 三、纯执行提示词模板（直接复制派发给第三方执行方）

```text
严格按任务书 docs/archive/tasks/T46-吸收samber-hot缓存精华与进程内热缓存原语.md 执行本轮任务：完成全部 4 项任务并独立提交。

执行纪律：
1. 禁止自行重新规划、新增第三方依赖（go.mod / go.sum 必须零改动）或发散重构，逐条对照任务书「铁律与红线」与「具体实施清单」落地。
2. 所有缓存时间判断统一使用 go_wp/pkg/clock.Now()，测试通过 clock.WithFixed / clock.NewFake 确定性推进时间，禁止用长 time.Sleep 赌时序。
3. 严禁在持有分片 sync.Mutex 期间调用任何外部回调（OnEviction / CopyOnRead / CopyOnWrite / loader / batchLoader）；LocalCache 分片必须每片独立加锁、容量按片均分。
4. 严禁使用 git add -A（完整保留工作区既有的无关未提交文件）；跑完任务书全部验收命令（含 -race 并发测试、benchmark、go build、go vet、architecture 测试）且全绿后，只暂存本任务修改/新增的文件提交一次：
   feat(cache,i18n,admin): 吸收 samber/hot 缓存原语并落地无锁词库快照与防击穿菜单缓存（T46）
5. 完成后只汇报：新增/修改文件清单、全部验收命令与 benchmark 实跑输出、提交 SHA。
```
