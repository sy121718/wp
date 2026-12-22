package schedule

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go_wp/pkg/logger"

	"gorm.io/gorm"
)

var errNoDatabase = errors.New("schedule: 需要数据库连接")

// Clock 提供当前时刻。sys 侧用系统时间，测试侧用 pkg/clock.Fake：
// Fake.Advance 之后调 Tick 即可确定性地触发多轮 Cron，无需 time.Sleep。
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// MisfirePolicy 决定停机期间错过的触发点如何处理。
type MisfirePolicy int

const (
	// SkipMisfire 是默认策略：错过的历史点不补跑，只从当前时刻重新排程。
	SkipMisfire MisfirePolicy = iota
	// RunOnceIfMissed 在跨过完整周期后补跑一次（不逐个历史点雪崩补跑）。
	RunOnceIfMissed
)

// Task 是一个声明式定时任务。
type Task struct {
	// Name 是运行记录与 advisory lock 的稳定标识，必须非空且全局唯一。
	Name string
	// Expr 是 5/6 段 cron 表达式（分 时 日 月 周，或 秒 分 时 日 月 周）。
	Expr string
	// Handler 是任务本体；返回 error 只记失败，不影响后续调度。
	Handler func(context.Context) error
	// Location 是该任务的时区；nil 表示 Config.Location（默认 UTC），不隐式依赖宿主机时区。
	Location *time.Location
	// Misfire 是该任务的错过触发策略；零值即 SkipMisfire。
	Misfire MisfirePolicy
	// WithoutOverlapping 为 true 时，同实例内上一次未完成则跳过本轮（跨实例互斥始终由 Locker 保证）。
	WithoutOverlapping bool
}

// Config 是调度器装配参数。
type Config struct {
	// DB 用于运行记录与 PG advisory lock；nil 时用内存锁且不记录运行（仅限单机测试）。
	DB *gorm.DB
	// Clock 默认系统时间。
	Clock Clock
	// Locker 默认：有 DB 用 PG advisory lock，无 DB 用内存锁。
	Locker Locker
	// Location 是任务默认时区，nil 表示 UTC。
	Location *time.Location
	// PollInterval 是后台循环的检查间隔，默认 1 秒。
	PollInterval time.Duration
	// RetentionDays 是 PruneRuns 的默认保留天数，默认 30 天。
	RetentionDays int
}

type job struct {
	Task
	cron    *Cron
	loc     *time.Location
	next    time.Time
	running bool
	lockKey int64
}

// Scheduler 是声明式定时调度器：多实例经 advisory lock 互斥，运行记录落 sys_schedule_runs。
type Scheduler struct {
	db            *gorm.DB
	clock         Clock
	locker        Locker
	defaultLoc    *time.Location
	pollInterval  time.Duration
	retentionDays int

	mu        sync.Mutex
	jobs      []*job
	started   bool
	cancel    context.CancelFunc
	jobCancel context.CancelFunc
	wg        sync.WaitGroup
}

const defaultPollInterval = time.Second

// New 解析并校验全部任务；任一表达式/时区/重名不合法都直接失败，不做静默降级。
func New(cfg Config, tasks ...Task) (*Scheduler, error) {
	clockSource := cfg.Clock
	if clockSource == nil {
		clockSource = realClock{}
	}
	loc := cfg.Location
	if loc == nil {
		loc = time.UTC
	}
	locker := cfg.Locker
	if locker == nil {
		if cfg.DB != nil {
			locker = NewPostgresLocker(cfg.DB)
		} else {
			locker = NewMemoryLocker()
		}
	}
	poll := cfg.PollInterval
	if poll <= 0 {
		poll = defaultPollInterval
	}
	retention := cfg.RetentionDays
	if retention <= 0 {
		retention = DefaultRetentionDays
	}

	seen := make(map[string]bool, len(tasks))
	jobs := make([]*job, 0, len(tasks))
	for _, task := range tasks {
		name := task.Name
		if name == "" {
			return nil, fmt.Errorf("schedule: 任务名不能为空")
		}
		if seen[name] {
			return nil, fmt.Errorf("schedule: 任务名重复：%s", name)
		}
		seen[name] = true
		if task.Handler == nil {
			return nil, fmt.Errorf("schedule: 任务 %s 缺少 Handler", name)
		}
		parsed, err := ParseCron(task.Expr)
		if err != nil {
			return nil, fmt.Errorf("schedule: 任务 %s 的 cron 无效: %w", name, err)
		}
		taskLoc := task.Location
		if taskLoc == nil {
			taskLoc = loc
		}
		jobs = append(jobs, &job{
			Task:    task,
			cron:    parsed,
			loc:     taskLoc,
			lockKey: AdvisoryKey(name),
		})
	}

	return &Scheduler{
		db:            cfg.DB,
		clock:         clockSource,
		locker:        locker,
		defaultLoc:    loc,
		pollInterval:  poll,
		retentionDays: retention,
		jobs:          jobs,
	}, nil
}

// Start 启动后台检查循环；重复调用幂等。
func (s *Scheduler) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	jobCtx, jobCancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel = cancel
	s.jobCancel = jobCancel
	s.started = true
	s.mu.Unlock()

	s.wg.Add(1)
	go s.loop(runCtx, jobCtx)
	return nil
}

// Stop 停止新触发并等待在途任务完成；超过 ctx 期限时取消在途任务并返回 ctx 的错误。
func (s *Scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return nil
	}
	cancel := s.cancel
	jobCancel := s.jobCancel
	s.cancel = nil
	s.jobCancel = nil
	s.started = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		if jobCancel != nil {
			jobCancel()
		}
		return nil
	case <-ctx.Done():
		if jobCancel != nil {
			jobCancel()
		}
		return ctx.Err()
	}
}

func (s *Scheduler) loop(ctx, jobCtx context.Context) {
	defer s.wg.Done()
	interval := s.pollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.dispatchDueJobs(jobCtx)
		}
	}
}

// dispatchDueJobs 在后台循环里异步派发到期任务，避免单个慢任务阻塞后续轮询或其他任务。
func (s *Scheduler) dispatchDueJobs(jobCtx context.Context) {
	now := s.clock.Now()
	for _, j := range s.jobs {
		if jobCtx.Err() != nil {
			return
		}
		j := j
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			if _, err := s.tickJob(jobCtx, j, now); err != nil && jobCtx.Err() == nil {
				logger.Scene("schedule").Error(err, "调度检查失败")
			}
		}()
	}
}

// Tick 检查全部任务并执行到期项，返回本轮实际执行的任务数。
//
// 它是唯一触发入口：后台循环按 PollInterval 调它，测试则用 FakeClock.Advance + Tick 精确驱动。
func (s *Scheduler) Tick(ctx context.Context) (int, error) {
	now := s.clock.Now()
	executed := 0
	var errs []error
	for _, j := range s.jobs {
		n, err := s.tickJob(ctx, j, now)
		executed += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return executed, errors.Join(errs...)
	}
	return executed, nil
}

func (s *Scheduler) tickJob(ctx context.Context, j *job, now time.Time) (int, error) {
	nowLoc := now.In(j.loc)

	s.mu.Lock()
	curNext := j.next
	if curNext.IsZero() {
		next, ok := j.cron.Next(nowLoc, j.loc)
		if !ok {
			s.mu.Unlock()
			return 0, fmt.Errorf("schedule: 任务 %s 的表达式在 5 年内没有下一次触发", j.Name)
		}
		j.next = next
		s.mu.Unlock()
		return 0, nil
	}
	if curNext.After(nowLoc) {
		s.mu.Unlock()
		return 0, nil
	}

	scheduled := curNext

	// 重新排到未来：跳过全部已过期点（默认不雪崩补跑）。
	next, ok := j.cron.Next(nowLoc, j.loc)
	if !ok {
		// 表达式再也不会命中：停在未来不可达处，避免每轮重复报错。
		j.next = nowLoc.AddDate(100, 0, 0)
	} else {
		j.next = next
	}
	s.mu.Unlock()

	// 「跨过完整周期」才算 misfire：正常到点时 Next(scheduled) 仍晚于 now。
	missed := false
	if afterScheduled, okAfter := j.cron.Next(scheduled, j.loc); okAfter && !afterScheduled.After(nowLoc) {
		missed = true
	}
	if missed && j.Misfire != RunOnceIfMissed {
		return 0, nil
	}
	// RunOnceIfMissed 只补一次：scheduled 保留首个被错过的点，已跳过的其余点不再执行。

	s.mu.Lock()
	if j.running && j.WithoutOverlapping {
		s.mu.Unlock()
		s.recordSkipped(ctx, j, scheduled)
		return 0, nil
	}
	j.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		j.running = false
		s.mu.Unlock()
	}()

	// handler 跟随传入 ctx 的生命周期（loop 传 jobCtx，停机超时才取消；正常 Stop 等待完成）。
	acquired, err := s.locker.WithLock(ctx, j.lockKey, func(lockCtx context.Context) error {
		return s.execute(lockCtx, j, scheduled)
	})
	if err != nil {
		return 1, fmt.Errorf("schedule: 任务 %s 执行失败: %w", j.Name, err)
	}
	if !acquired {
		// 另一个实例正在跑同一任务：本轮不执行，记 skipped 便于观察。
		s.recordSkipped(ctx, j, scheduled)
		return 0, nil
	}
	return 1, nil
}

func (s *Scheduler) execute(ctx context.Context, j *job, scheduled time.Time) (err error) {
	started := s.clock.Now()
	runID := s.insertRun(ctx, j.Name, scheduled, started, RunStatusRunning)
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("schedule: 任务 %s panic: %v", j.Name, rec)
		}
		s.finishRun(ctx, runID, started, s.clock.Now(), err)
	}()
	return j.Handler(ctx)
}

func (s *Scheduler) recordSkipped(ctx context.Context, j *job, scheduled time.Time) {
	now := s.clock.Now()
	_ = s.insertRun(context.WithoutCancel(ctx), j.Name, scheduled, now, RunStatusSkipped)
}

// SchedulerStatus 供运行诊断页读取的调度器只读快照。
type SchedulerStatus struct {
	Started   bool
	TaskCount int
	Tasks     []string
	NextRuns  map[string]time.Time
}

// Status 线程安全地返回调度器运行状态、任务清单与下次计划触发时刻。
func (s *Scheduler) Status() (SchedulerStatus, bool) {
	if s == nil {
		return SchedulerStatus{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	tasks := make([]string, 0, len(s.jobs))
	nextRuns := make(map[string]time.Time, len(s.jobs))
	for _, j := range s.jobs {
		tasks = append(tasks, j.Name)
		if !j.next.IsZero() {
			nextRuns[j.Name] = j.next
			continue
		}
		if next, ok := j.cron.Next(now.In(j.loc), j.loc); ok {
			nextRuns[j.Name] = next
		}
	}
	return SchedulerStatus{
		Started:   s.started,
		TaskCount: len(tasks),
		Tasks:     tasks,
		NextRuns:  nextRuns,
	}, true
}

// NextRuns 返回每个任务的下一次计划触发时刻（诊断面板与测试断言共用）。
func (s *Scheduler) NextRuns() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	out := make(map[string]time.Time, len(s.jobs))
	for _, j := range s.jobs {
		if g := j.next; !g.IsZero() {
			out[j.Name] = g
			continue
		}
		if next, ok := j.cron.Next(now.In(j.loc), j.loc); ok {
			out[j.Name] = next
		}
	}
	return out
}

// TaskNames 返回已注册任务名（按注册顺序）。
func (s *Scheduler) TaskNames() []string {
	out := make([]string, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j.Name)
	}
	return out
}
