package event

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/clock"
	"go_wp/pkg/database"
	"go_wp/pkg/queue"
	"go_wp/public/test/support"
)

type orderPlaced struct {
	OrderID string `json:"order_id"`
	Amount  int    `json:"amount"`
}

// TestSyncListenerErrorRollsBackBusinessWrite 档 1 失败必须中断业务并回滚既有写入。
func TestSyncListenerErrorRollsBackBusinessWrite(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	bus := New()
	bus.OnSync(func(_ context.Context, e orderPlaced) error {
		if e.Amount < 0 {
			return errors.New("金额不能为负")
		}
		return nil
	})

	before := countJobs(t, db)
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		if err := tx.Exec(`INSERT INTO sys_jobs (kind, payload) VALUES ('order', '{}')`).Error; err != nil {
			return struct{}{}, err
		}
		return struct{}{}, bus.Dispatch(context.Background(), orderPlaced{OrderID: "o1", Amount: -1})
	})
	if err == nil {
		t.Fatal("同步监听器报错应让业务调用失败")
	}
	if !containsListenerStage(err) {
		t.Fatalf("错误应带监听器事实, got=%v", err)
	}
	if got := countJobs(t, db); got != before {
		t.Fatalf("事务应已回滚, sys_jobs 行数 %d -> %d", before, got)
	}
}

// TestRollbackDropsAsyncAndDurableRegistrations 原事务回滚时档 2 不执行、档 3 不落表。
func TestRollbackDropsAsyncAndDurableRegistrations(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	taskType := "event:test:rollback:" + t.Name()

	restore := queue.UseProvider(queue.NewPostgresProvider(db))
	defer restore()

	bus := New()
	var asyncRan bool
	var mu sync.Mutex
	bus.OnAfterCommitAsync(func(_ context.Context, _ orderPlaced) error {
		mu.Lock()
		asyncRan = true
		mu.Unlock()
		return nil
	})
	bus.OnDurable(taskType, func(_ context.Context, _ orderPlaced) error { return nil })

	before := countJobs(t, db)
	wantErr := errors.New("业务主动回滚")
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		if err := bus.DispatchTx(context.Background(), tx, orderPlaced{OrderID: "o2", Amount: 1}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("应返回业务错误, got=%v", err)
	}

	if err := bus.Runner().Wait(context.Background()); err != nil {
		t.Fatalf("等待异步排空: %v", err)
	}
	mu.Lock()
	ran := asyncRan
	mu.Unlock()
	if ran {
		t.Fatal("原事务回滚后提交后监听器不应执行")
	}
	if got := countJobs(t, db); got != before {
		t.Fatalf("回滚后持久事件不应落表, sys_jobs 行数 %d -> %d", before, got)
	}
}

// TestAfterCommitListenerFailureKeepsBusinessSuccess 档 2 失败/panic 只进独立错误通道。
func TestAfterCommitListenerFailureKeepsBusinessSuccess(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)

	var mu sync.Mutex
	var collected []ListenerError
	bus := New(WithListenerErrorHandler(func(le ListenerError) {
		mu.Lock()
		collected = append(collected, le)
		mu.Unlock()
	}))
	bus.OnAfterCommitAsync(func(_ context.Context, _ orderPlaced) error {
		return errors.New("通知服务不可用")
	})
	bus.OnAfterCommitAsync(func(_ context.Context, _ orderPlaced) error {
		panic("监听器崩溃")
	})

	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, bus.DispatchTx(context.Background(), tx, orderPlaced{OrderID: "o3", Amount: 2})
	})
	if err != nil {
		t.Fatalf("提交后监听器失败不改写业务结果, got=%v", err)
	}

	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(collected) == 2
	})
	mu.Lock()
	defer mu.Unlock()
	for _, le := range collected {
		if le.Stage != StageAfterCommit {
			t.Fatalf("阶段应为 after_commit_async, got=%s", le.Stage)
		}
		if le.EventType == "" || le.Handler == "" || le.Err == nil {
			t.Fatalf("错误记录应可定位: %+v", le)
		}
	}
}

// TestDurableEventSurvivesRestart 提交后未消费即「重启」，新 worker 仍能可靠消费。
func TestDurableEventSurvivesRestart(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	taskType := "event:test:durable:" + t.Name()

	producer := queue.NewPostgresProvider(db)
	restoreProducer := queue.UseProvider(producer)
	defer restoreProducer()

	consumed := make(chan orderPlaced, 1)
	bus := New()
	bus.OnDurable(taskType, func(_ context.Context, e orderPlaced) error {
		consumed <- e
		return nil
	})

	ctx := context.Background()
	if _, err := database.WithTx(ctx, db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, bus.DispatchTx(ctx, tx, orderPlaced{OrderID: "o4", Amount: 3})
	}); err != nil {
		t.Fatalf("派发持久事件: %v", err)
	}

	if got := countJobsByKind(t, db, taskType); got != 1 {
		t.Fatalf("提交后 sys_jobs 应有 1 条持久事件, got=%d", got)
	}

	// 模拟进程重启：换一个 worker 实例（不启动调度循环），从库里重新领取。
	restarted := queue.NewPostgresProvider(db)
	restoreRestarted := queue.UseProvider(restarted)
	defer restoreRestarted()

	if _, err := restarted.RunOnce(ctx); err != nil {
		t.Fatalf("重启后排空: %v", err)
	}

	select {
	case got := <-consumed:
		if got.OrderID != "o4" || got.Amount != 3 {
			t.Fatalf("消费到的持久事件与原事件不一致: %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("重启后未能消费持久事件")
	}
	if got := countJobsByKind(t, db, taskType); got != 1 {
		t.Fatalf("事件应保留在 sys_jobs 中作为完成流水, got=%d", got)
	}
	var state string
	if err := db.Raw(`SELECT state FROM sys_jobs WHERE kind = ? LIMIT 1`, taskType).Scan(&state).Error; err != nil {
		t.Fatalf("读状态: %v", err)
	}
	if state != "completed" {
		t.Fatalf("消费完成后状态应为 completed, got=%s", state)
	}
}

// TestDurableOutsideTxRejected 无事务时持久档立刻报错，而不是静默丢事件。
func TestDurableOutsideTxRejected(t *testing.T) {
	bus := New()
	bus.OnDurable("event:test:notx:"+t.Name(), func(_ context.Context, _ orderPlaced) error { return nil })

	err := bus.Dispatch(context.Background(), orderPlaced{OrderID: "o5", Amount: 1})
	if !errors.Is(err, ErrDurableOutsideTx) {
		t.Fatalf("应返回 ErrDurableOutsideTx, got=%v", err)
	}
}

// TestConcurrentRegisterAndDispatch 并发注册与派发必须无竞态、不丢事件。
func TestConcurrentRegisterAndDispatch(t *testing.T) {
	bus := New()
	var wg sync.WaitGroup
	var hits sync.Map
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bus.OnSync(func(_ context.Context, _ orderPlaced) error {
				hits.Store(i, true)
				return nil
			})
		}(i)
	}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := bus.Dispatch(context.Background(), orderPlaced{OrderID: "c", Amount: 1}); err != nil {
				t.Errorf("并发派发失败: %v", err)
			}
		}()
	}
	wg.Wait()
	if syncCount, _, _ := bus.Subscribers(eventType[orderPlaced]().String()); syncCount != 50 {
		t.Fatalf("并发注册应保留 50 个监听器, got=%d", syncCount)
	}
}

// TestFakeBusRecordsEvents 测试桩记录派发顺序，不改变订阅者行为。
func TestFakeBusRecordsEvents(t *testing.T) {
	fake := NewFake()
	var called bool
	fake.OnSync(func(_ context.Context, _ orderPlaced) error {
		called = true
		return nil
	})
	if err := fake.Dispatch(context.Background(), orderPlaced{OrderID: "f1"}); err != nil {
		t.Fatalf("派发: %v", err)
	}
	if !called {
		t.Fatal("测试桩不应吞掉订阅者")
	}
	if fake.Count() != 1 {
		t.Fatalf("应记录 1 条事件, got=%d", fake.Count())
	}
	last, ok := fake.Last()
	if !ok || last.(orderPlaced).OrderID != "f1" {
		t.Fatalf("最后事件不符: %v", last)
	}
	fake.Reset()
	if fake.Count() != 0 {
		t.Fatalf("Reset 后应为 0, got=%d", fake.Count())
	}
}

// TestDurableTaskTypeDerivesFromType 默认任务名由事件类型派生，避免调用方随意起名。
func TestDurableTaskTypeDerivesFromType(t *testing.T) {
	if got, want := DurableTaskType[orderPlaced](), "event:event.orderPlaced"; got != want {
		t.Fatalf("默认持久任务名应为 %s, got=%s", want, got)
	}
}

// TestFixedClockUnusedGuard 保持 clock 依赖被真实使用（时间相关断言统一用 pkg/clock）。
func TestFixedClockUnusedGuard(t *testing.T) {
	ctx := clock.WithFixed(context.Background(), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if clock.Now(ctx).IsZero() {
		t.Fatal("固定时钟应可读")
	}
}

func countJobs(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(`SELECT count(*) FROM sys_jobs`).Scan(&n).Error; err != nil {
		t.Fatalf("计数 sys_jobs: %v", err)
	}
	return n
}

func countJobsByKind(t *testing.T, db *gorm.DB, kind string) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(`SELECT count(*) FROM sys_jobs WHERE kind = ?`, kind).Scan(&n).Error; err != nil {
		t.Fatalf("按 kind 计数 sys_jobs: %v", err)
	}
	return n
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

func containsListenerStage(err error) bool {
	var le ListenerError
	return errors.As(err, &le) && le.Stage == StageSync
}
