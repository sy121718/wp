package workflow

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/queue"
	"go_wp/public/test/support"
)

type approvePayload struct {
	Approver string `json:"approver"`
}

// newEngine 构造接上真实库与 PG 队列的引擎，并返回可控时钟。
func newEngine(t *testing.T) (*Engine, *gorm.DB, *time.Time) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	restore := queue.UseProvider(queue.NewPostgresProvider(db))
	t.Cleanup(restore)

	now := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	engine := New(Config{
		DB:     db,
		NodeID: "test-node",
		Clock:  func() time.Time { return now },
	})
	return engine, db, &now
}

func countRows(t *testing.T, db *gorm.DB, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(query, args...).Scan(&n).Error; err != nil {
		t.Fatalf("计数失败 %s: %v", query, err)
	}
	return n
}

// TestStepCachesCompletedOutput 已完成的步骤在重放时直接返回缓存，不重复执行。
func TestStepCachesCompletedOutput(t *testing.T) {
	engine, db, _ := newEngine(t)
	var chargeCalls atomic.Int64

	engine.Register("order", func(ctx context.Context, run *Run) error {
		if _, err := run.Step(ctx, "charge", func(context.Context, StepMeta) (string, error) {
			chargeCalls.Add(1)
			return "paid", nil
		}); err != nil {
			return err
		}
		_, err := run.AwaitEvent[approvePayload](ctx, "approved", time.Hour)
		return err
	})

	ctx := context.Background()
	id, err := engine.Start(ctx, "order", map[string]string{"order": "o-1"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("首次 Resume: %v", err)
	}
	if got := chargeCalls.Load(); got != 1 {
		t.Fatalf("首次应执行 1 次 charge, got=%d", got)
	}

	if accepted, err := engine.Signal(ctx, id, "approved", "evt-1", approvePayload{Approver: "ada"}); err != nil || !accepted {
		t.Fatalf("Signal 应被接受: accepted=%v err=%v", accepted, err)
	}
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("恢复 Resume: %v", err)
	}
	if got := chargeCalls.Load(); got != 1 {
		t.Fatalf("重放不应重复执行 charge, got=%d", got)
	}

	status, _, _, err := engine.Status(ctx, id)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status != StatusCompleted {
		t.Fatalf("应完成, got=%s", status)
	}
	if got := countRows(t, db, `SELECT count(*) FROM sys_workflow_steps WHERE workflow_id = ? AND step_key = 'charge' AND status = 'completed'`, id); got != 1 {
		t.Fatalf("charge 步骤应记为 completed, got=%d", got)
	}
}

// TestCrashWindowReplaysSameIdempotencyKey 副作用已成功、记录未落库时崩溃，重放收到同一幂等键。
func TestCrashWindowReplaysSameIdempotencyKey(t *testing.T) {
	engine, db, now := newEngine(t)
	var (
		keys       []string
		sideEffect atomic.Int64
		first      = true
	)
	engine.crashHook = func(key string) {
		if key == "charge" && first {
			first = false
			panic("模拟进程崩溃：副作用成功、完成记录尚未落库")
		}
	}
	engine.Register("pay", func(ctx context.Context, run *Run) error {
		_, err := run.Step(ctx, "charge", func(_ context.Context, meta StepMeta) (string, error) {
			keys = append(keys, meta.IdempotencyKey)
			// 业务侧按幂等键判重：同一键只真正扣款一次。
			if sideEffect.Load() == 0 {
				sideEffect.Add(1)
			}
			return "charged", nil
		})
		return err
	})

	ctx := context.Background()
	id, err := engine.Start(ctx, "pay", nil)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := engine.Resume(ctx, id); err == nil {
		t.Fatal("首次执行应因模拟崩溃失败")
	}
	if len(keys) != 1 || keys[0] != id+":charge" {
		t.Fatalf("首次幂等键应为 %s:charge, got=%v", id, keys)
	}
	if got := countRows(t, db, `SELECT count(*) FROM sys_workflow_steps WHERE workflow_id = ?`, id); got != 0 {
		t.Fatalf("崩溃窗口内不应有完成记录, got=%d", got)
	}

	// 模拟重启：租约已过期，可被重新领取。
	*now = now.Add(2 * time.Minute)
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("重放 Resume: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("重放应再次调用步骤, got=%d 次", len(keys))
	}
	if keys[0] != keys[1] {
		t.Fatalf("重放必须拿到同一幂等键: %s != %s", keys[0], keys[1])
	}
	if got := sideEffect.Load(); got != 1 {
		t.Fatalf("业务凭幂等键应只产生一次副作用, got=%d", got)
	}
	status, _, _, _ := engine.Status(ctx, id)
	if status != StatusCompleted {
		t.Fatalf("重放后应完成, got=%s", status)
	}
}

// TestSignalBeforeAwaitIsConsumedImmediately 信号先到，工作流进入等待点时直接命中。
func TestSignalBeforeAwaitIsConsumedImmediately(t *testing.T) {
	engine, db, _ := newEngine(t)
	var got approvePayload
	engine.Register("approval", func(ctx context.Context, run *Run) error {
		payload, err := run.AwaitEvent[approvePayload](ctx, "approved", time.Hour)
		if err != nil {
			return err
		}
		got = payload
		return nil
	})

	ctx := context.Background()
	id, err := engine.Start(ctx, "approval", nil)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	// 工作流尚未执行，信号先落库。
	if accepted, err := engine.Signal(ctx, id, "approved", "evt-early", approvePayload{Approver: "grace"}); err != nil || !accepted {
		t.Fatalf("先到信号应被接受: %v %v", accepted, err)
	}
	status, _, _, _ := engine.Status(ctx, id)
	if status != StatusRunning {
		t.Fatalf("先到信号后工作流应待执行, got=%s", status)
	}

	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if got.Approver != "grace" {
		t.Fatalf("应直接消费先到信号, got=%+v", got)
	}
	status, _, _, _ = engine.Status(ctx, id)
	if status != StatusCompleted {
		t.Fatalf("应完成, got=%s", status)
	}
	if n := countRows(t, db, `SELECT count(*) FROM sys_workflow_signals WHERE workflow_id = ? AND consumed_at IS NOT NULL`, id); n != 1 {
		t.Fatalf("信号应被标记已消费, got=%d", n)
	}
}

// TestDuplicateSignalIgnored 相同 dedupe_key 只生效一次。
func TestDuplicateSignalIgnored(t *testing.T) {
	engine, db, _ := newEngine(t)
	engine.Register("noop", func(context.Context, *Run) error { return nil })

	ctx := context.Background()
	id, err := engine.Start(ctx, "noop", nil)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	first, err := engine.Signal(ctx, id, "approved", "same-key", approvePayload{Approver: "a"})
	if err != nil || !first {
		t.Fatalf("首次信号应接受: %v %v", first, err)
	}
	second, err := engine.Signal(ctx, id, "approved", "same-key", approvePayload{Approver: "b"})
	if err != nil {
		t.Fatalf("重复信号不应报错: %v", err)
	}
	if second {
		t.Fatal("重复信号不应再次生效")
	}
	if n := countRows(t, db, `SELECT count(*) FROM sys_workflow_signals WHERE workflow_id = ?`, id); n != 1 {
		t.Fatalf("同 dedupe_key 应只落一行, got=%d", n)
	}
}

// TestSignalWinsOverTimeoutRace 信号与超时竞争时只有一方胜出。
func TestSignalWinsOverTimeoutRace(t *testing.T) {
	engine, db, now := newEngine(t)
	engine.Register("wait", func(ctx context.Context, run *Run) error {
		_, err := run.AwaitEvent[approvePayload](ctx, "approved", time.Minute)
		return err
	})

	ctx := context.Background()
	id, _ := engine.Start(ctx, "wait", nil)
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	// 信号先到：把状态从 waiting 改为 running 并唤醒。
	if accepted, err := engine.Signal(ctx, id, "approved", "race", approvePayload{Approver: "x"}); err != nil || !accepted {
		t.Fatalf("信号应胜出: %v %v", accepted, err)
	}
	// 超时检查随后到达：不应把胜出的工作流判成超时。
	*now = now.Add(2 * time.Minute)
	if err := engine.HandleWake(ctx, id); err != nil {
		t.Fatalf("HandleWake: %v", err)
	}
	status, _, _, _ := engine.Status(ctx, id)
	if status == StatusTimedOut {
		t.Fatal("信号已胜出，超时不应再改变状态")
	}

	// 反向：超时先裁决，后到的信号不再唤醒。
	id2, _ := engine.Start(ctx, "wait", nil)
	if err := engine.Resume(ctx, id2); err != nil {
		t.Fatalf("Resume2: %v", err)
	}
	*now = now.Add(2 * time.Minute)
	if err := engine.HandleWake(ctx, id2); err != nil {
		t.Fatalf("HandleWake2: %v", err)
	}
	if status, _, _, _ := engine.Status(ctx, id2); status != StatusTimedOut {
		t.Fatalf("超时应裁决为 timed_out, got=%s", status)
	}
	accepted, err := engine.Signal(ctx, id2, "approved", "late", approvePayload{Approver: "y"})
	if err != nil {
		t.Fatalf("迟到信号不应报错: %v", err)
	}
	if accepted {
		t.Fatal("超时后到达的信号不应唤醒工作流")
	}
	if n := countRows(t, db, `SELECT count(*) FROM sys_workflow_signals WHERE workflow_id = ?`, id2); n != 1 {
		t.Fatalf("信号仍应留档, got=%d", n)
	}
}

// TestMultiWorkerClaimOnlyOne 并发领取同一工作流只有一方成功。
func TestMultiWorkerClaimOnlyOne(t *testing.T) {
	engine, _, _ := newEngine(t)
	var (
		calls   atomic.Int64
		release = make(chan struct{})
	)
	engine.Register("slow", func(ctx context.Context, run *Run) error {
		calls.Add(1)
		<-release
		return nil
	})

	ctx := context.Background()
	id, _ := engine.Start(ctx, "slow", nil)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = engine.Resume(ctx, id)
		}(i)
	}

	// 等第一个 worker 进入执行，再放行第二个的领取尝试。
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("并发领取应只执行一次, got=%d", got)
	}
	for i, err := range errs {
		if err != nil && !errors.Is(err, ErrLeaseLost) {
			t.Fatalf("worker %d 返回意外错误: %v", i, err)
		}
	}
}

// TestStaleEpochWritebackRejected 旧租约的写回被拒。
func TestStaleEpochWritebackRejected(t *testing.T) {
	engine, db, _ := newEngine(t)
	engine.Register("x", func(context.Context, *Run) error { return nil })

	ctx := context.Background()
	id, _ := engine.Start(ctx, "x", nil)
	claim, ok, err := engine.claim(ctx, id, StatusWaiting)
	if err != nil || !ok {
		t.Fatalf("领取: ok=%v err=%v", ok, err)
	}
	// 另一个 worker 接管：epoch + 1。
	if err := db.Exec(`UPDATE sys_workflows SET lease_epoch = lease_epoch + 1 WHERE id = ?`, id).Error; err != nil {
		t.Fatalf("模拟接管: %v", err)
	}

	stale := &Run{engine: engine, id: id, epoch: claim.Epoch}
	if err := stale.saveStepCompleted(ctx, "s1", []byte(`"v"`)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧 epoch 写回应被拒, got=%v", err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM sys_workflow_steps WHERE workflow_id = ?`, id); n != 0 {
		t.Fatalf("被拒的写回不应落库, got=%d", n)
	}
}

// TestFailedStepMarksWorkflowFailed 步骤失败 → 工作流 failed 且记录尝试与错误。
func TestFailedStepMarksWorkflowFailed(t *testing.T) {
	engine, db, _ := newEngine(t)
	engine.Register("boom", func(ctx context.Context, run *Run) error {
		_, err := run.Step(ctx, "call", func(context.Context, StepMeta) (string, error) {
			return "", errors.New("下游不可用")
		})
		return err
	})

	ctx := context.Background()
	id, _ := engine.Start(ctx, "boom", nil)
	if err := engine.Resume(ctx, id); err == nil {
		t.Fatal("步骤失败应让执行返回错误")
	}
	status, _, _, _ := engine.Status(ctx, id)
	if status != StatusFailed {
		t.Fatalf("应标记 failed, got=%s", status)
	}
	var attempts int
	var lastErr string
	if err := db.Raw(`SELECT attempts, last_error FROM sys_workflow_steps WHERE workflow_id = ? AND step_key = 'call'`, id).Row().Scan(&attempts, &lastErr); err != nil {
		t.Fatalf("读步骤记录: %v", err)
	}
	if attempts != 1 || lastErr == "" {
		t.Fatalf("步骤应记录 1 次尝试与错误, attempts=%d err=%q", attempts, lastErr)
	}
}

// TestSleepKeepsWakeAtAcrossRestart 重启重放不重新顺延 wake_at。
func TestSleepKeepsWakeAtAcrossRestart(t *testing.T) {
	engine, _, now := newEngine(t)
	engine.Register("nap", func(ctx context.Context, run *Run) error {
		return run.Sleep(ctx, "nap", 10*time.Minute)
	})

	ctx := context.Background()
	id, _ := engine.Start(ctx, "nap", nil)
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("首次 Resume: %v", err)
	}
	_, _, firstWake, _ := engine.Status(ctx, id)
	if firstWake == nil {
		t.Fatal("睡眠应记录 wait_until")
	}

	// 模拟重启：时钟前进 1 分钟（未到期），重新领取后不得改写 wake_at。
	*now = now.Add(time.Minute)
	if err := engine.Resume(ctx, id); err != nil && !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("重启后 Resume: %v", err)
	}
	_, _, secondWake, _ := engine.Status(ctx, id)
	if secondWake == nil || !secondWake.Equal(*firstWake) {
		t.Fatalf("重启后 wake_at 不应顺延: %v -> %v", firstWake, secondWake)
	}

	// 到期后 Tick 唤醒并完成。
	*now = now.Add(11 * time.Minute)
	if _, err := engine.Tick(ctx, 10); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	status, _, _, _ := engine.Status(ctx, id)
	if status != StatusCompleted {
		t.Fatalf("睡眠到期后应完成, got=%s", status)
	}
}

// TestUnknownWorkflowRejected 未注册定义直接拒绝。
func TestUnknownWorkflowRejected(t *testing.T) {
	engine, _, _ := newEngine(t)
	if _, err := engine.Start(context.Background(), "nope", nil); !errors.Is(err, ErrUnknownFlow) {
		t.Fatalf("应返回 ErrUnknownFlow, got=%v", err)
	}
}

// TestAwaitWithoutSignalTimesOutByTick 无信号且到期时 Tick 判超时。
func TestAwaitWithoutSignalTimesOutByTick(t *testing.T) {
	engine, _, now := newEngine(t)
	engine.Register("wait", func(ctx context.Context, run *Run) error {
		_, err := run.AwaitEvent[approvePayload](ctx, "approved", time.Minute)
		return err
	})

	ctx := context.Background()
	id, _ := engine.Start(ctx, "wait", nil)
	if err := engine.Resume(ctx, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	status, waitEvent, _, _ := engine.Status(ctx, id)
	if status != StatusWaiting || waitEvent != "approved" {
		t.Fatalf("应挂起等待 approved, got=%s/%s", status, waitEvent)
	}

	*now = now.Add(2 * time.Minute)
	if n, err := engine.Tick(ctx, 10); err != nil || n == 0 {
		t.Fatalf("Tick 应处理到期等待: n=%d err=%v", n, err)
	}
	if status, _, _, _ := engine.Status(ctx, id); status != StatusTimedOut {
		t.Fatalf("应判超时, got=%s", status)
	}
}
