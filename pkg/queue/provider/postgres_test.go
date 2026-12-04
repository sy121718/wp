package queueprovider

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/clock"
	"go_wp/pkg/database"

	"gorm.io/gorm"
)

func newPGProvider(t *testing.T, opts ...PostgresOption) (*PostgresProvider, *gorm.DB) {
	t.Helper()
	db := queueTestDB(t)
	return NewPostgresProvider(db, opts...), db
}

func countJobs(t *testing.T, db *gorm.DB, state string) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(`SELECT count(*) FROM public.sys_jobs WHERE state = ?`, state).Scan(&n).Error; err != nil {
		t.Fatalf("统计 %s 任务失败：%v", state, err)
	}
	return n
}

func lastJobID(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var id int64
	if err := db.Raw(`SELECT id FROM public.sys_jobs ORDER BY id DESC LIMIT 1`).Scan(&id).Error; err != nil {
		t.Fatalf("读取任务 ID 失败：%v", err)
	}
	if id == 0 {
		t.Fatal("队列里没有任务")
	}
	return id
}

func mustExec(t *testing.T, db *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := db.Exec(sql, args...).Error; err != nil {
		t.Fatalf("执行 SQL 失败：%v", err)
	}
}

// TestEnqueueTxRequiresActiveTx 断言无事务时绝不退化成非事务写入。
func TestEnqueueTxRequiresActiveTx(t *testing.T) {
	p, db := newPGProvider(t)

	err := p.EnqueueTx(context.Background(), nil, "demo", map[string]string{"k": "v"})
	if !errors.Is(err, ErrTxRequired) {
		t.Fatalf("无活跃事务应返回 ErrTxRequired，实际 %v", err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 0 {
		t.Fatalf("失败入队不得留下任务，实际 %d 条", got)
	}
}

// TestEnqueueTxRollbackAndCommit 验证任务与业务写同事务：回滚不落库、提交立即可见。
func TestEnqueueTxRollbackAndCommit(t *testing.T) {
	p, db := newPGProvider(t)
	ctx := context.Background()

	boom := errors.New("业务失败")
	_, err := database.WithTx(ctx, db, func(tx *gorm.DB) (struct{}, error) {
		if enqueueErr := p.EnqueueTx(tx.Statement.Context, nil, "demo", map[string]string{"k": "rollback"}); enqueueErr != nil {
			return struct{}{}, enqueueErr
		}
		return struct{}{}, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("期望业务错误，实际 %v", err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 0 {
		t.Fatalf("事务回滚后不应有任务，实际 %d 条", got)
	}

	_, err = database.WithTx(ctx, db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, p.EnqueueTx(tx.Statement.Context, nil, "demo", map[string]string{"k": "commit"})
	})
	if err != nil {
		t.Fatalf("提交入队失败：%v", err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 1 {
		t.Fatalf("事务提交后应立即有 1 条任务，实际 %d 条", got)
	}
}

// TestMemoryProviderRejectsTxEnqueue 断言非 PG provider 明确拒绝，而不是假装成功。
func TestMemoryProviderRejectsTxEnqueue(t *testing.T) {
	var provider Provider = NewMemoryProvider()
	if _, ok := provider.(TxEnqueuer); ok {
		t.Fatal("memory provider 不应实现 TxEnqueuer")
	}
}

// TestClaimMarksRunningWithLease 验证领取是一条语句完成的状态迁移 + 代次递增。
func TestClaimMarksRunningWithLease(t *testing.T) {
	p, db := newPGProvider(t, WithPostgresWorkerID("w1"), WithPostgresLease(time.Minute, 10*time.Second))
	p.Register("demo", func(context.Context, []byte) error { return nil })

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())
	if err := p.EnqueueTx(ctx, p.db, "demo", map[string]string{"k": "v"}); err != nil {
		t.Fatalf("入队失败：%v", err)
	}

	job, err := p.claim(ctx, "w1")
	if err != nil {
		t.Fatalf("领取失败：%v", err)
	}
	if job == nil {
		t.Fatal("应领取到任务")
	}
	if job.Attempt != 1 {
		t.Fatalf("领取后 attempt 应为 1，实际 %d", job.Attempt)
	}
	if job.LeaseEpoch != 1 {
		t.Fatalf("首次领取 lease_epoch 应为 1，实际 %d", job.LeaseEpoch)
	}

	var (
		state  string
		owner  string
		epoch  int64
		until  time.Time
		runCnt int64
	)
	if err := db.Raw(`SELECT state, lease_owner, lease_epoch, lease_until FROM public.sys_jobs WHERE id = ?`, job.ID).
		Row().Scan(&state, &owner, &epoch, &until); err != nil {
		t.Fatalf("读取任务行失败：%v", err)
	}
	if state != JobStateRunning || owner != "w1" || epoch != 1 {
		t.Fatalf("状态迁移不符：state=%s owner=%s epoch=%d", state, owner, epoch)
	}
	if !until.Equal(base.Add(time.Minute)) {
		t.Fatalf("lease_until 应为 fake now + TTL，实际 %v", until)
	}
	if err := db.Raw(`SELECT count(*) FROM public.sys_jobs WHERE state = 'available'`).Scan(&runCnt).Error; err != nil {
		t.Fatalf("统计可领取任务失败：%v", err)
	}
	if runCnt != 0 {
		t.Fatalf("领取后不应还有 available 任务，实际 %d", runCnt)
	}
}

// TestLeaseExpiryReclaimBumpsEpoch 模拟 worker 崩溃：租约到期后新 worker 回收并递增代次。
func TestLeaseExpiryReclaimBumpsEpoch(t *testing.T) {
	p, db := newPGProvider(t, WithPostgresWorkerID("w1"), WithPostgresLease(time.Minute, 10*time.Second))
	p.Register("demo", func(context.Context, []byte) error { return nil })

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())
	if err := p.EnqueueTx(ctx, p.db, "demo", nil); err != nil {
		t.Fatalf("入队失败：%v", err)
	}

	stale, err := p.claim(ctx, "w1")
	if err != nil || stale == nil {
		t.Fatalf("首次领取失败：job=%v err=%v", stale, err)
	}

	// 未到期：回收不得命中。
	if n, err := p.ReclaimExpired(ctx); err != nil || n != 0 {
		t.Fatalf("租约未到期不应回收：n=%d err=%v", n, err)
	}

	fake.Advance(2 * time.Minute)
	if n, err := p.ReclaimExpired(ctx); err != nil || n != 1 {
		t.Fatalf("租约到期应回收 1 条：n=%d err=%v", n, err)
	}
	if got := countJobs(t, db, JobStateRetryable); got != 1 {
		t.Fatalf("回收后应为 retryable，实际 %d", got)
	}

	// 回收把 run_at 设为回收时刻，因此新 worker 立刻可领。
	fresh, err := p.claim(ctx, "w2")
	if err != nil || fresh == nil {
		t.Fatalf("新 worker 领取失败：job=%v err=%v", fresh, err)
	}
	if fresh.LeaseEpoch != stale.LeaseEpoch+1 {
		t.Fatalf("新租约代次应递增：old=%d new=%d", stale.LeaseEpoch, fresh.LeaseEpoch)
	}
	var owner string
	var epoch int64
	if err := db.Raw(`SELECT lease_owner, lease_epoch FROM public.sys_jobs WHERE id = ?`, fresh.ID).Row().Scan(&owner, &epoch); err != nil {
		t.Fatalf("读取新租约失败：%v", err)
	}
	if owner != "w2" || epoch != fresh.LeaseEpoch {
		t.Fatalf("新租约不符：owner=%s epoch=%d", owner, epoch)
	}
}

// TestLateWorkerCannotOverwriteLease 断言旧 worker 持过期代次的写回被拒绝，不覆盖新状态。
func TestLateWorkerCannotOverwriteLease(t *testing.T) {
	p, db := newPGProvider(t, WithPostgresWorkerID("w1"), WithPostgresLease(time.Minute, 10*time.Second))
	p.Register("demo", func(context.Context, []byte) error { return nil })

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())
	if err := p.EnqueueTx(ctx, p.db, "demo", nil); err != nil {
		t.Fatalf("入队失败：%v", err)
	}
	stale, err := p.claim(ctx, "w1")
	if err != nil || stale == nil {
		t.Fatalf("首次领取失败：job=%v err=%v", stale, err)
	}

	fake.Advance(2 * time.Minute)
	if _, err := p.ReclaimExpired(ctx); err != nil {
		t.Fatalf("回收失败：%v", err)
	}
	fresh, err := p.claim(ctx, "w2")
	if err != nil || fresh == nil {
		t.Fatalf("新 worker 领取失败：job=%v err=%v", fresh, err)
	}

	if err := p.finish(ctx, stale, "w1", nil); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧 worker 完成写回应被拒绝（ErrLeaseLost），实际 %v", err)
	}
	if err := p.finish(ctx, stale, "w1", fmt.Errorf("迟到的失败")); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧 worker 重试写回应被拒绝（ErrLeaseLost），实际 %v", err)
	}

	var (
		state string
		owner string
		epoch int64
	)
	if err := db.Raw(`SELECT state, lease_owner, lease_epoch FROM public.sys_jobs WHERE id = ?`, fresh.ID).
		Row().Scan(&state, &owner, &epoch); err != nil {
		t.Fatalf("读取任务行失败：%v", err)
	}
	if state != JobStateRunning || owner != "w2" || epoch != fresh.LeaseEpoch {
		t.Fatalf("旧写回污染了新租约：state=%s owner=%s epoch=%d", state, owner, epoch)
	}
}

// TestHeartbeatKeepsLongJobAlive 验证执行时间超过单次租约时，心跳续租避免误回收。
func TestHeartbeatKeepsLongJobAlive(t *testing.T) {
	p, db := newPGProvider(t,
		WithPostgresWorkerID("w1"),
		WithPostgresLease(300*time.Millisecond, 80*time.Millisecond),
	)
	var reclaimed atomic.Int64
	p.Register("slow", func(context.Context, []byte) error {
		time.Sleep(700 * time.Millisecond)
		return nil
	})
	if err := p.EnqueueTx(context.Background(), p.db, "slow", nil); err != nil {
		t.Fatalf("入队失败：%v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := p.RunOnce(context.Background()); err != nil {
			t.Errorf("执行任务失败：%v", err)
		}
	}()

	for i := 0; i < 6; i++ {
		time.Sleep(100 * time.Millisecond)
		n, err := p.ReclaimExpired(context.Background())
		if err != nil {
			t.Fatalf("回收失败：%v", err)
		}
		reclaimed.Add(n)
	}
	<-done

	if got := reclaimed.Load(); got != 0 {
		t.Fatalf("续租期间任务不应被回收，实际回收 %d 次", got)
	}
	if got := countJobs(t, db, JobStateCompleted); got != 1 {
		t.Fatalf("长任务应以完成收尾，实际 completed=%d", got)
	}
}

// TestConcurrentClaimIsExclusive 验证多 worker 经 SKIP LOCKED 并发消费不重复。
func TestConcurrentClaimIsExclusive(t *testing.T) {
	p, db := newPGProvider(t, WithPostgresConcurrency(1), WithPostgresPollInterval(10*time.Millisecond))

	const total = 24
	var (
		mu   sync.Mutex
		seen = map[string]int{}
	)
	p.Register("fanout", func(_ context.Context, payload []byte) error {
		mu.Lock()
		seen[string(payload)]++
		mu.Unlock()
		return nil
	})
	ctx := context.Background()
	for i := 0; i < total; i++ {
		if err := p.EnqueueTx(ctx, p.db, "fanout", fmt.Sprintf(`{"n":%d}`, i)); err != nil {
			t.Fatalf("入队失败：%v", err)
		}
	}

	const workers = 5
	var (
		wg      sync.WaitGroup
		handled atomic.Int64
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				ok, err := p.RunOnce(ctx)
				if err != nil {
					t.Errorf("并发消费失败：%v", err)
					return
				}
				if !ok {
					return
				}
				handled.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := handled.Load(); got != total {
		t.Fatalf("应恰好执行 %d 次，实际 %d 次", total, got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != total {
		t.Fatalf("应覆盖 %d 个不同载荷，实际 %d", total, len(seen))
	}
	for payload, n := range seen {
		if n != 1 {
			t.Fatalf("载荷 %s 被执行 %d 次（重复消费）", payload, n)
		}
	}
	if got := countJobs(t, db, JobStateCompleted); got != total {
		t.Fatalf("全部任务应为 completed，实际 %d", got)
	}
}

// TestUniqueKeyDeduplicatesActiveJobs 验证同一业务键在活动态只保留一条。
func TestUniqueKeyDeduplicatesActiveJobs(t *testing.T) {
	p, db := newPGProvider(t)
	ctx := context.Background()
	payload := map[string]string{"order": "A-1"}

	for i := 0; i < 3; i++ {
		if err := p.EnqueueTx(ctx, p.db, "dedupe", payload, WithUnique(time.Minute)); err != nil {
			t.Fatalf("第 %d 次入队失败：%v", i+1, err)
		}
	}
	if got := countJobs(t, db, JobStateAvailable); got != 1 {
		t.Fatalf("unique_key 应去重为 1 条，实际 %d", got)
	}

	// 完成后同一键可再次入队（completed 不占位）。
	if err := db.Exec(`UPDATE public.sys_jobs SET state = 'completed'`).Error; err != nil {
		t.Fatalf("标记完成失败：%v", err)
	}
	if err := p.EnqueueTx(ctx, p.db, "dedupe", payload, WithUnique(time.Minute)); err != nil {
		t.Fatalf("完成后再次入队失败：%v", err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 1 {
		t.Fatalf("completed 不占位，应再入队 1 条，实际 %d", got)
	}
}

// TestRetryBackoffThenDiscard 验证失败 → 指数退避重试 → 超限转死信，并可人工放回。
func TestRetryBackoffThenDiscard(t *testing.T) {
	p, db := newPGProvider(t, WithPostgresWorkerID("w1"), WithPostgresBackoff(time.Second, time.Minute))
	var attempts atomic.Int64
	p.Register("flaky", func(context.Context, []byte) error {
		attempts.Add(1)
		return errors.New("下游不可用")
	})

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := fake.With(context.Background())
	if err := p.EnqueueTx(ctx, p.db, "flaky", nil, WithMaxRetry(1)); err != nil {
		t.Fatalf("入队失败：%v", err)
	}

	if ok, err := p.RunOnce(ctx); err != nil || !ok {
		t.Fatalf("首次执行失败：ok=%v err=%v", ok, err)
	}
	if got := countJobs(t, db, JobStateRetryable); got != 1 {
		t.Fatalf("首次失败应转 retryable，实际 %d", got)
	}
	var runAt time.Time
	if err := db.Raw(`SELECT run_at FROM public.sys_jobs LIMIT 1`).Scan(&runAt).Error; err != nil {
		t.Fatalf("读取 run_at 失败：%v", err)
	}
	if !runAt.After(base) {
		t.Fatalf("重试应排到未来：run_at=%v base=%v", runAt, base)
	}

	// 未到重试时刻领不到。
	if ok, err := p.RunOnce(ctx); err != nil || ok {
		t.Fatalf("退避期内不应领取：ok=%v err=%v", ok, err)
	}

	fake.Advance(3 * time.Second)
	if ok, err := p.RunOnce(ctx); err != nil || !ok {
		t.Fatalf("到点后应再次执行：ok=%v err=%v", ok, err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("应执行 2 次，实际 %d", attempts.Load())
	}
	if got := countJobs(t, db, JobStateDiscarded); got != 1 {
		t.Fatalf("超出 max_attempts 应转 discarded，实际 %d", got)
	}

	id := lastJobID(t, db)
	if err := p.RetryDiscarded(ctx, id); err != nil {
		t.Fatalf("重试死信失败：%v", err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 1 {
		t.Fatalf("重试死信后应为 available，实际 %d", got)
	}
	if err := p.RetryDiscarded(ctx, id+999999); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("不存在的任务应返回 ErrJobNotFound，实际 %v", err)
	}
}

// TestHandlerPanicIsContained 验证 handler panic 不拖死 worker，并按失败写回。
func TestHandlerPanicIsContained(t *testing.T) {
	p, db := newPGProvider(t)
	p.Register("boom", func(context.Context, []byte) error { panic("handler 爆炸") })
	if err := p.EnqueueTx(context.Background(), p.db, "boom", nil, WithMaxRetry(0)); err != nil {
		t.Fatalf("入队失败：%v", err)
	}
	if ok, err := p.RunOnce(context.Background()); err != nil || !ok {
		t.Fatalf("panic 应被转为错误而非中断：ok=%v err=%v", ok, err)
	}
	if got := countJobs(t, db, JobStateDiscarded); got != 1 {
		t.Fatalf("panic 后应按失败转死信，实际 discarded=%d", got)
	}
	var lastError string
	if err := db.Raw(`SELECT last_error FROM public.sys_jobs LIMIT 1`).Scan(&lastError).Error; err != nil {
		t.Fatalf("读取 last_error 失败：%v", err)
	}
	if lastError == "" {
		t.Fatal("死信应保留错误原因")
	}
}

// TestStatsAndQueueFilter 验证只读统计与队列过滤。
func TestStatsAndQueueFilter(t *testing.T) {
	p, _ := newPGProvider(t, WithPostgresQueues("critical"))
	p.Register("stats", func(context.Context, []byte) error { return nil })
	ctx := context.Background()

	if err := p.EnqueueTx(ctx, p.db, "stats", nil, WithQueue("critical")); err != nil {
		t.Fatalf("入队 critical 失败：%v", err)
	}
	if err := p.EnqueueTx(ctx, p.db, "stats", nil, WithQueue("low")); err != nil {
		t.Fatalf("入队 low 失败：%v", err)
	}

	stats, err := p.Stats(ctx)
	if err != nil {
		t.Fatalf("读取统计失败：%v", err)
	}
	if stats.Available != 2 || stats.Total() != 2 {
		t.Fatalf("统计不符：%+v", stats)
	}
	if ok, err := p.RunOnce(ctx); err != nil || !ok {
		t.Fatalf("应领取到 critical 任务：ok=%v err=%v", ok, err)
	}
	stats, err = p.Stats(ctx)
	if err != nil {
		t.Fatalf("读取统计失败：%v", err)
	}
	if stats.Completed != 1 || stats.Available != 1 {
		t.Fatalf("队列过滤后统计不符：%+v", stats)
	}
}

// TestShutdownStopsWorkersAndWaitsInFlight 验证停机停止领取并等在途任务完成。
func TestShutdownStopsWorkersAndWaitsInFlight(t *testing.T) {
	p, _ := newPGProvider(t,
		WithPostgresConcurrency(2),
		WithPostgresPollInterval(20*time.Millisecond),
		WithPostgresShutdownTimeout(5*time.Second),
	)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	p.Register("slowstop", func(context.Context, []byte) error {
		once.Do(func() { close(started) })
		<-release
		return nil
	})
	if err := p.EnqueueTx(context.Background(), p.db, "slowstop", nil); err != nil {
		t.Fatalf("入队失败：%v", err)
	}
	if err := p.Start(); err != nil {
		t.Fatalf("启动失败：%v", err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("任务未被 worker 领取")
	}

	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- p.Shutdown() }()

	select {
	case err := <-shutdownDone:
		t.Fatalf("在途任务未完成就返回了停机结果：%v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatalf("停机失败：%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("停机超时")
	}
}

// TestClaimIgnoresUnregisteredKinds 断言未注册 handler 的任务不会被领取。
func TestClaimIgnoresUnregisteredKinds(t *testing.T) {
	p, db := newPGProvider(t)
	p.Register("known", func(context.Context, []byte) error { return nil })
	ctx := context.Background()
	if err := p.EnqueueTx(ctx, p.db, "unknown", nil); err != nil {
		t.Fatalf("入队失败：%v", err)
	}
	if ok, err := p.RunOnce(ctx); err != nil || ok {
		t.Fatalf("不应领取未注册类型：ok=%v err=%v", ok, err)
	}
	if got := countJobs(t, db, JobStateAvailable); got != 1 {
		t.Fatalf("未注册类型的任务应留在队列，实际 available=%d", got)
	}
}
