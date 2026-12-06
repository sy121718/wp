package schedule_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/clock"
	. "go_wp/pkg/schedule"
	"go_wp/public/test/support"
)

func mustScheduler(t *testing.T, cfg Config, tasks ...Task) *Scheduler {
	t.Helper()
	s, err := New(cfg, tasks...)
	if err != nil {
		t.Fatalf("构造调度器失败：%v", err)
	}
	return s
}

func TestNewRejectsInvalidDeclarations(t *testing.T) {
	base := Task{Name: "ok", Expr: "* * * * *", Handler: func(context.Context) error { return nil }}

	cases := []struct {
		name  string
		tasks []Task
	}{
		{name: "空任务名", tasks: []Task{{Expr: "* * * * *", Handler: base.Handler}}},
		{name: "空表达式", tasks: []Task{{Name: "x", Handler: base.Handler}}},
		{name: "表达式段数错误", tasks: []Task{{Name: "x", Expr: "* *", Handler: base.Handler}}},
		{name: "缺少处理器", tasks: []Task{{Name: "x", Expr: "* * * * *"}}},
		{name: "任务重名", tasks: []Task{base, base}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(Config{}, tc.tasks...); err == nil {
				t.Fatal("应当拒绝非法声明")
			}
		})
	}
}

// TestFakeClockDrivesMultipleRounds 验证假时钟推进可精确驱动多轮 Cron，全程无 sleep。
func TestFakeClockDrivesMultipleRounds(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	var calls atomic.Int64
	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "five", Expr: "*/5 * * * *", Handler: func(context.Context) error {
			calls.Add(1)
			return nil
		}},
	)

	if n, err := s.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("首轮只应排程：n=%d err=%v", n, err)
	}
	if want := base.Add(5 * time.Minute); !s.NextRuns()["five"].Equal(want) {
		t.Fatalf("下一次触发应为 %v，实际 %v", want, s.NextRuns()["five"])
	}

	for round := int64(1); round <= 3; round++ {
		fake.Advance(5 * time.Minute)
		n, err := s.Tick(ctx)
		if err != nil {
			t.Fatalf("第 %d 轮 Tick 失败：%v", round, err)
		}
		if n != 1 {
			t.Fatalf("第 %d 轮应执行 1 次，实际 %d", round, n)
		}
		if got := calls.Load(); got != round {
			t.Fatalf("第 %d 轮累计执行应为 %d，实际 %d", round, round, got)
		}
	}
}

// TestTimezoneBoundary 验证任务按指定时区触发，不依赖宿主机本地时区。
func TestTimezoneBoundary(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("加载时区失败：%v", err)
	}
	base := time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC) // 上海 08:30
	fake := clock.NewFake(base)
	ctx := context.Background()

	var calls atomic.Int64
	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "nine", Expr: "0 9 * * *", Location: loc, Handler: func(context.Context) error {
			calls.Add(1)
			return nil
		}},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}

	fake.Advance(29 * time.Minute) // UTC 00:59 / 上海 08:59
	if n, err := s.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("上海 08:59 不应触发：n=%d err=%v", n, err)
	}
	fake.Advance(time.Minute) // UTC 01:00 / 上海 09:00
	if n, err := s.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("上海 09:00 应触发：n=%d err=%v", n, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("应执行 1 次，实际 %d", calls.Load())
	}
}

// TestSkipMisfireDoesNotStorm 验证停机跨过多个周期后默认只排程、不补跑风暴。
func TestSkipMisfireDoesNotStorm(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	var calls atomic.Int64
	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "minutely", Expr: "* * * * *", Handler: func(context.Context) error {
			calls.Add(1)
			return nil
		}},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}

	fake.Advance(10 * time.Minute)
	if n, err := s.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("SkipMisfire 不应执行：n=%d err=%v", n, err)
	}
	if calls.Load() != 0 {
		t.Fatalf("错过的历史点不得补跑，实际执行 %d 次", calls.Load())
	}

	fake.Advance(time.Minute)
	if n, err := s.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("回到正常节奏后应执行：n=%d err=%v", n, err)
	}
}

// TestRunOnceIfMissed 验证可选策略只补跑一次，不逐个历史点雪崩。
func TestRunOnceIfMissed(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	var calls atomic.Int64
	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{
			Name: "catchup", Expr: "* * * * *", Misfire: RunOnceIfMissed,
			Handler: func(context.Context) error {
				calls.Add(1)
				return nil
			},
		},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}
	fake.Advance(10 * time.Minute)
	if n, err := s.Tick(ctx); err != nil || n != 1 {
		t.Fatalf("应补跑一次：n=%d err=%v", n, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("只补跑一次，实际 %d 次", calls.Load())
	}
}

// TestPanicIsRecoveredAndRecorded 验证 handler panic 不拖死调度器，并在运行记录里留下失败。
func TestPanicIsRecoveredAndRecorded(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "boom", Expr: "* * * * *", Handler: func(context.Context) error { panic("调度任务爆炸") }},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}
	fake.Advance(time.Minute)
	n, err := s.Tick(ctx)
	if err == nil {
		t.Fatal("panic 应作为错误返回")
	}
	if n != 1 {
		t.Fatalf("应记录执行 1 次，实际 %d", n)
	}

	runs, err := s.Runs(ctx, "boom", 10)
	if err != nil {
		t.Fatalf("读取运行记录失败：%v", err)
	}
	if len(runs) != 1 || runs[0].Status != RunStatusFailed {
		t.Fatalf("运行记录应为 failed：%+v", runs)
	}
	if runs[0].Error == "" {
		t.Fatal("失败记录应保留错误原因")
	}
	if runs[0].FinishedAt == nil {
		t.Fatal("失败记录应回填结束时刻")
	}
}

// TestOverlapIsBlockedAcrossInstances 验证同名任务在多实例间被锁拦住，不会重复执行。
func TestOverlapIsBlockedAcrossInstances(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	started := make(chan struct{})
	release := make(chan struct{})
	var once atomic.Bool
	var otherCalls atomic.Int64

	a := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "shared", Expr: "* * * * *", Handler: func(context.Context) error {
			if once.CompareAndSwap(false, true) {
				close(started)
			}
			<-release
			return nil
		}},
	)
	b := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "shared", Expr: "* * * * *", Handler: func(context.Context) error {
			otherCalls.Add(1)
			return nil
		}},
	)
	if _, err := a.Tick(ctx); err != nil {
		t.Fatalf("初始化 A 失败：%v", err)
	}
	if _, err := b.Tick(ctx); err != nil {
		t.Fatalf("初始化 B 失败：%v", err)
	}

	fake.Advance(time.Minute)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := a.Tick(ctx); err != nil {
			t.Errorf("A 执行失败：%v", err)
		}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("A 未进入 handler")
	}

	if n, err := b.Tick(ctx); err != nil || n != 0 {
		t.Fatalf("B 应被锁拦截：n=%d err=%v", n, err)
	}
	if got := otherCalls.Load(); got != 0 {
		t.Fatalf("B 的 handler 不应执行，实际 %d 次", got)
	}
	skipped, err := b.RunCount(ctx, "shared")
	if err != nil {
		t.Fatalf("统计运行记录失败：%v", err)
	}
	if skipped < 2 { // A 的 running 记录 + B 的 skipped 记录
		t.Fatalf("应留下 skipped 记录，实际 %d 条", skipped)
	}

	close(release)
	<-done
}

// TestStopWaitsForInFlight 验证 Stop 停止新触发并等待在途任务完成。
func TestStopWaitsForInFlight(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	started := make(chan struct{})
	release := make(chan struct{})
	s := mustScheduler(t, Config{DB: db, PollInterval: 20 * time.Millisecond},
		Task{Name: "stopme", Expr: "* * * * * *", Handler: func(context.Context) error {
			close(started)
			<-release
			return nil
		}},
	)
	if err := s.Start(ctx); err != nil {
		t.Fatalf("启动失败：%v", err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("任务未在 3 秒内触发")
	}

	stopCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- s.Stop(stopCtx) }()

	select {
	case err := <-stopped:
		t.Fatalf("在途任务未完成就返回了停机结果：%v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("停机失败：%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("停机超时")
	}
}

// TestPruneRunsKeepsRecent 验证运行记录按保留天数清理。
func TestPruneRunsKeepsRecent(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "prune", Expr: "0 0 * * *", Handler: func(context.Context) error { return nil }},
	)
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO public.sys_schedule_runs (task_name, scheduled_at, started_at, status, create_time) VALUES (?, ?, ?, ?, ?)`,
		"prune", base.AddDate(0, 0, -40), base.AddDate(0, 0, -40), RunStatusSuccess, base.AddDate(0, 0, -40),
	).Error; err != nil {
		t.Fatalf("写入旧运行记录失败: %v", err)
	}
	if err := db.WithContext(ctx).Exec(
		`INSERT INTO public.sys_schedule_runs (task_name, scheduled_at, started_at, status, create_time) VALUES (?, ?, ?, ?, ?)`,
		"prune", base, base, RunStatusRunning, base,
	).Error; err != nil {
		t.Fatalf("写入新运行记录失败: %v", err)
	}

	n, err := s.PruneRuns(ctx, 30)
	if err != nil {
		t.Fatalf("清理失败：%v", err)
	}
	if n != 1 {
		t.Fatalf("应清理 1 条，实际 %d", n)
	}
	count, err := s.RunCount(ctx, "prune")
	if err != nil {
		t.Fatalf("统计失败：%v", err)
	}
	if count != 1 {
		t.Fatalf("应保留 1 条，实际 %d", count)
	}
}

// TestRunRecordFields 验证运行记录落库字段（计划时刻、起止、耗时、状态）。
func TestRunRecordFields(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "record", Expr: "* * * * *", Handler: func(context.Context) error { return nil }},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}
	fake.Advance(time.Minute)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("执行失败：%v", err)
	}

	runs, err := s.Runs(ctx, "record", 10)
	if err != nil {
		t.Fatalf("读取失败：%v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("应有 1 条记录，实际 %d", len(runs))
	}
	run := runs[0]
	if run.Status != RunStatusSuccess {
		t.Fatalf("状态应为 success，实际 %s", run.Status)
	}
	if !run.ScheduledAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("scheduled_at 应为触发时刻，实际 %v", run.ScheduledAt)
	}
	if !run.StartedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("started_at 应为执行时刻，实际 %v", run.StartedAt)
	}
	if run.FinishedAt == nil || run.DurationMS != 0 {
		t.Fatalf("应回填结束时刻与耗时：%+v", run)
	}
}

// TestFailureIsRecordedButDoesNotStopScheduler 验证失败只记录，后续轮次照常触发。
func TestFailureIsRecordedButDoesNotStopScheduler(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := clock.NewFake(base)
	ctx := context.Background()

	var calls atomic.Int64
	s := mustScheduler(t, Config{DB: db, Clock: fake},
		Task{Name: "fail", Expr: "* * * * *", Handler: func(context.Context) error {
			calls.Add(1)
			return errors.New("下游拒绝")
		}},
	)
	if _, err := s.Tick(ctx); err != nil {
		t.Fatalf("初始化失败：%v", err)
	}
	fake.Advance(time.Minute)
	if _, err := s.Tick(ctx); err == nil {
		t.Fatal("执行失败应向调用方返回错误")
	}
	fake.Advance(time.Minute)
	if n, err := s.Tick(ctx); err == nil || n != 1 {
		t.Fatalf("下一轮仍应执行并返回本轮错误：n=%d err=%v", n, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("应执行 2 轮，实际 %d", calls.Load())
	}

	runs, err := s.Runs(ctx, "fail", 10)
	if err != nil {
		t.Fatalf("读取失败：%v", err)
	}
	failed := 0
	for _, run := range runs {
		if run.Status == RunStatusFailed {
			failed++
		}
	}
	if failed != 2 {
		t.Fatalf("两轮都应记为 failed，实际 %d", failed)
	}
}
