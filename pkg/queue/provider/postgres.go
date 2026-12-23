package queueprovider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/clock"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"

	"gorm.io/gorm"
)

// PostgresProvider 是 PostgreSQL 事务型持久化队列。
//
// 投递语义是**至少一次**：任务成功后若进程在写回前崩溃，租约到期后会被重新领取再执行一次。
// 因此 handler 必须自己对业务幂等（或依赖任务内的唯一键约束），本包不做「恰好一次」的承诺。
//
// 与 asynq 的关键差别有两点，也解释了为什么需要它：
//  1. EnqueueTx 与业务写共享同一个数据库事务 —— 事务回滚则任务不落库；
//  2. 运行态在表里，可用同一条 SQL 观察与运维（Stats / RetryDiscarded），不依赖 Redis。
type PostgresProvider struct {
	db  *gorm.DB
	cfg postgresConfig

	mu       sync.RWMutex
	inited   bool
	running  bool
	cancel   context.CancelFunc
	handlers map[string]Handler
	wg       sync.WaitGroup
}

const (
	defaultPostgresConcurrency       = 4
	defaultPostgresLeaseTTL          = 30 * time.Second
	defaultPostgresHeartbeatInterval = 10 * time.Second
	defaultPostgresPollInterval      = 500 * time.Millisecond
	defaultPostgresJobTimeout        = 10 * time.Minute
	defaultPostgresShutdownTimeout   = 30 * time.Second
	defaultPostgresBackoffBase       = 2 * time.Second
	defaultPostgresBackoffMax        = 10 * time.Minute
	defaultPostgresMaxAttempts       = 6
)

type postgresConfig struct {
	workerID          string
	concurrency       int
	leaseTTL          time.Duration
	heartbeatInterval time.Duration
	pollInterval      time.Duration
	jobTimeout        time.Duration
	shutdownTimeout   time.Duration
	backoffBase       time.Duration
	backoffMax        time.Duration
	queues            []string
}

func defaultPostgresConfig() postgresConfig {
	return postgresConfig{
		workerID:          defaultWorkerID(),
		concurrency:       defaultPostgresConcurrency,
		leaseTTL:          defaultPostgresLeaseTTL,
		heartbeatInterval: defaultPostgresHeartbeatInterval,
		pollInterval:      defaultPostgresPollInterval,
		jobTimeout:        defaultPostgresJobTimeout,
		shutdownTimeout:   defaultPostgresShutdownTimeout,
		backoffBase:       defaultPostgresBackoffBase,
		backoffMax:        defaultPostgresBackoffMax,
	}
}

// PostgresOption 只影响 postgres provider 自身；入队选项走通用的 Option。
type PostgresOption func(*postgresConfig)

// WithPostgresWorkerID 指定租约持有者标识前缀（多实例部署时应能区分进程）。
func WithPostgresWorkerID(id string) PostgresOption {
	return func(c *postgresConfig) {
		if strings.TrimSpace(id) != "" {
			c.workerID = strings.TrimSpace(id)
		}
	}
}

// WithPostgresConcurrency 指定并发 worker 数。
func WithPostgresConcurrency(n int) PostgresOption {
	return func(c *postgresConfig) {
		if n > 0 {
			c.concurrency = n
		}
	}
}

// WithPostgresLease 指定租约时长与心跳间隔（心跳必须显著小于租约，否则续租来不及）。
func WithPostgresLease(ttl, heartbeat time.Duration) PostgresOption {
	return func(c *postgresConfig) {
		if ttl > 0 {
			c.leaseTTL = ttl
		}
		if heartbeat > 0 && heartbeat < c.leaseTTL {
			c.heartbeatInterval = heartbeat
		}
	}
}

// WithPostgresPollInterval 指定空闲轮询间隔。
func WithPostgresPollInterval(d time.Duration) PostgresOption {
	return func(c *postgresConfig) {
		if d > 0 {
			c.pollInterval = d
		}
	}
}

// WithPostgresQueues 限定消费哪些队列；不设置表示消费全部队列。
func WithPostgresQueues(names ...string) PostgresOption {
	return func(c *postgresConfig) {
		cleaned := make([]string, 0, len(names))
		for _, name := range names {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		slices.Sort(cleaned)
		c.queues = slices.Compact(cleaned)
	}
}

// WithPostgresBackoff 指定指数退避的基数与上限。
func WithPostgresBackoff(base, max time.Duration) PostgresOption {
	return func(c *postgresConfig) {
		if base > 0 {
			c.backoffBase = base
		}
		if max > 0 {
			c.backoffMax = max
		}
	}
}

// WithPostgresShutdownTimeout 指定优雅停机等待在途任务的上限。
func WithPostgresShutdownTimeout(d time.Duration) PostgresOption {
	return func(c *postgresConfig) {
		if d > 0 {
			c.shutdownTimeout = d
		}
	}
}

// NewPostgresProvider 用显式数据库句柄构造 PG 队列 provider。
//
// db 为 nil 不 panic：构造函数保持无 error 的工厂签名，首次使用（Init / Enqueue）返回确定错误。
func NewPostgresProvider(db *gorm.DB, opts ...PostgresOption) *PostgresProvider {
	cfg := defaultPostgresConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &PostgresProvider{
		db:       db,
		cfg:      cfg,
		handlers: make(map[string]Handler),
	}
}

func defaultWorkerID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "worker"
	}
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%s-%d", host, os.Getpid())
	}
	return fmt.Sprintf("%s-%d-%s", host, os.Getpid(), hex.EncodeToString(buf[:]))
}

// Init 校验数据库句柄并吸收配置文件里的调优项；入队/执行不依赖 Init 的调用顺序。
func (p *PostgresProvider) Init(cfg Config) error {
	if p.db == nil {
		return fmt.Errorf("queue: postgres provider 需要数据库句柄")
	}
	p.applyTune(cfg.Postgres)
	p.mu.Lock()
	p.inited = true
	p.mu.Unlock()
	return nil
}

func (p *PostgresProvider) applyTune(tune PostgresTuneConfig) {
	if tune.Concurrency > 0 {
		p.cfg.concurrency = tune.Concurrency
	}
	if tune.LeaseSeconds > 0 {
		p.cfg.leaseTTL = time.Duration(tune.LeaseSeconds) * time.Second
		if p.cfg.heartbeatInterval >= p.cfg.leaseTTL {
			p.cfg.heartbeatInterval = p.cfg.leaseTTL / 3
		}
	}
	if tune.PollMillis > 0 {
		p.cfg.pollInterval = time.Duration(tune.PollMillis) * time.Millisecond
	}
}

func (p *PostgresProvider) IsInited() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.inited
}

// Register 登记任务处理器；可运行期追加，下一次领取按最新注册表过滤。
func (p *PostgresProvider) Register(taskType string, handler Handler) {
	taskType = strings.TrimSpace(taskType)
	if taskType == "" || handler == nil {
		return
	}
	p.mu.Lock()
	p.handlers[taskType] = handler
	p.mu.Unlock()
}

// Start 启动 worker 与僵死回收循环；重复调用幂等。
func (p *PostgresProvider) Start() error {
	if p.db == nil {
		return fmt.Errorf("queue: postgres provider 需要数据库句柄")
	}
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.running = true
	concurrency := p.cfg.concurrency
	p.mu.Unlock()

	for i := 0; i < concurrency; i++ {
		workerID := fmt.Sprintf("%s-%d", p.cfg.workerID, i)
		p.wg.Add(1)
		go p.worker(ctx, workerID)
	}
	p.wg.Add(1)
	go p.reclaimLoop(ctx)
	return nil
}

// Shutdown 停止领取新任务并等待在途任务完成；超过 shutdownTimeout 才返回错误。
//
// 在途任务用 context.WithoutCancel 执行：停机不把「已经领取的任务」半途撕开，
// 否则它只会等租约过期后被另一个 worker 重跑一遍（至少一次语义下多付一次执行成本）。
func (p *PostgresProvider) Shutdown() error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil
	}
	cancel := p.cancel
	p.cancel = nil
	p.running = false
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	timeout := p.cfg.shutdownTimeout
	if timeout <= 0 {
		timeout = defaultPostgresShutdownTimeout
	}
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("queue: 停机等待在途任务超时（%s）", timeout)
	}
}

func (p *PostgresProvider) worker(ctx context.Context, workerID string) {
	defer p.wg.Done()
	for ctx.Err() == nil {
		processed, err := p.processOne(ctx, workerID)
		if err != nil && ctx.Err() == nil {
			logger.Scene("queue").
				WithFields(map[string]any{"worker": workerID}).
				Error(err, "队列领取任务失败")
		}
		if processed {
			continue
		}
		if !sleepOrDone(ctx, p.cfg.pollInterval) {
			return
		}
	}
}

func (p *PostgresProvider) reclaimLoop(ctx context.Context) {
	defer p.wg.Done()
	interval := p.cfg.pollInterval
	if interval < time.Second {
		interval = time.Second
	}
	for {
		if !sleepOrDone(ctx, interval) {
			return
		}
		if _, err := p.ReclaimExpired(ctx); err != nil && ctx.Err() == nil {
			logger.Scene("queue").Error(err, "队列回收僵死任务失败")
		}
	}
}

func sleepOrDone(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// RunOnce 同步领取并执行一条任务（测试与一次性排空共用），返回是否处理了任务。
func (p *PostgresProvider) RunOnce(ctx context.Context) (bool, error) {
	return p.processOne(ctx, p.cfg.workerID+"-manual")
}

func (p *PostgresProvider) processOne(ctx context.Context, workerID string) (bool, error) {
	job, err := p.claim(ctx, workerID)
	if err != nil {
		return false, err
	}
	if job == nil {
		return false, nil
	}

	handler := p.handler(job.Kind)
	if handler == nil {
		// 领取后才发现未注册：按失败写回，交给重试/死信，绝不静默丢弃。
		return true, p.finish(ctx, job, workerID, fmt.Errorf("queue: 未注册的任务处理器 %s", job.Kind))
	}

	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.cfg.jobTimeout)
	defer cancel()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.heartbeat(runCtx, job, workerID, stop)
	}()

	handlerErr := invokeHandler(runCtx, handler, job.Payload)
	close(stop)
	<-done

	return true, p.finish(ctx, job, workerID, handlerErr)
}

func invokeHandler(ctx context.Context, handler Handler, payload []byte) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("queue: 任务处理器 panic: %v\n%s", rec, debug.Stack())
		}
	}()
	return handler(ctx, payload)
}

func (p *PostgresProvider) handler(taskType string) Handler {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.handlers[taskType]
}

func (p *PostgresProvider) kindList() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.handlers) == 0 {
		return nil
	}
	out := make([]string, 0, len(p.handlers))
	for kind := range p.handlers {
		out = append(out, kind)
	}
	slices.Sort(out)
	return out
}

type claimedJob struct {
	ID          int64
	Kind        string
	Payload     []byte
	Attempt     int
	MaxAttempts int
	LeaseEpoch  int64
}

// claim 用一条语句完成「选中候选行 → 立即改 running → 返回新租约」。
//
// 为什么不是 GORM 的「SELECT … FOR UPDATE → UPDATE」两步：一条语句本身就是一次隐式事务，
// 行锁在语句结束即释放，是能做到的最短持锁；GORM 链式既无法保留 SKIP LOCKED 的候选锁，
// 也无法在 UPDATE … FROM 上 RETURNING 新租约。Raw 在这里是必要表达力，不是省事。
func (p *PostgresProvider) claim(ctx context.Context, workerID string) (*claimedJob, error) {
	kinds := p.kindList()
	if len(kinds) == 0 {
		return nil, nil
	}

	now := clock.Now(ctx)
	query := `WITH picked AS (
	SELECT id FROM public.sys_jobs
	WHERE state IN ('available', 'retryable') AND run_at <= ? AND kind IN ?`
	args := []any{now, kinds}
	if len(p.cfg.queues) > 0 {
		query += ` AND queue IN ?`
		args = append(args, p.cfg.queues)
	}
	query += `
	ORDER BY priority DESC, run_at ASC, id ASC
	LIMIT 1
	FOR UPDATE SKIP LOCKED
)
UPDATE public.sys_jobs AS j
SET state = 'running',
    lease_owner = ?,
    lease_epoch = j.lease_epoch + 1,
    lease_until = ?,
    attempt = j.attempt + 1,
    update_time = ?
FROM picked
WHERE j.id = picked.id
RETURNING j.id, j.kind, j.payload, j.attempt, j.max_attempts, j.lease_epoch`
	args = append(args, workerID, now.Add(p.cfg.leaseTTL), now)

	var row claimedJob
	if err := p.db.WithContext(ctx).Raw(query, args...).Scan(&row).Error; err != nil {
		return nil, fmt.Errorf("queue: 领取任务失败: %w", err)
	}
	if row.ID == 0 {
		return nil, nil
	}
	return &row, nil
}

// heartbeat 定期续租；写回条件带 lease_owner + lease_epoch，租约被回收后旧 worker 立即停止续租。
// 单次 DB 瞬时错误只记日志并在下一周期重试，绝不因一次抖动永久退出续租。
func (p *PostgresProvider) heartbeat(ctx context.Context, job *claimedJob, owner string, stop <-chan struct{}) {
	if p.cfg.heartbeatInterval <= 0 {
		return
	}
	hbTimeout := p.cfg.heartbeatInterval
	if hbTimeout > 5*time.Second {
		hbTimeout = 5 * time.Second
	}
	ticker := time.NewTicker(p.cfg.heartbeatInterval)
	defer ticker.Stop()
	consecutiveFailures := 0
	for {
		select {
		case <-stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !p.renewLeaseOnce(ctx, job, owner, hbTimeout, &consecutiveFailures) {
				return
			}
		}
	}
}

// renewLeaseOnce 执行单次续租；返回 false 表示租约已确认丢失或上下文结束，应停止续租。
func (p *PostgresProvider) renewLeaseOnce(ctx context.Context, job *claimedJob, owner string, timeout time.Duration, consecutiveFailures *int) bool {
	if ctx.Err() != nil {
		return false
	}
	hbCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	now := clock.Now(hbCtx)
	res := p.db.WithContext(hbCtx).Exec(
		`UPDATE public.sys_jobs
		 SET lease_until = ?, update_time = ?
		 WHERE id = ? AND state = 'running' AND lease_owner = ? AND lease_epoch = ?`,
		now.Add(p.cfg.leaseTTL), now, job.ID, owner, job.LeaseEpoch,
	)
	if res.Error != nil {
		if ctx.Err() != nil {
			return false
		}
		if consecutiveFailures != nil {
			*consecutiveFailures++
		}
		fields := map[string]any{"job_id": job.ID, "kind": job.Kind}
		if consecutiveFailures != nil {
			fields["consecutive_failures"] = *consecutiveFailures
		}
		logger.Scene("queue").
			WithFields(fields).
			Error(res.Error, "队列续租失败，将在下一周期重试")
		return true
	}
	if consecutiveFailures != nil {
		*consecutiveFailures = 0
	}
	if res.RowsAffected == 0 {
		logger.Scene("queue").
			WithFields(map[string]any{"job_id": job.ID, "kind": job.Kind, "worker": owner}).
			Warn("队列租约已丢失，停止续租并放弃写回")
		return false
	}
	return true
}

// finish 把执行结果写回，成功 / 重试 / 死信三条路径都必须匹配 owner + epoch。
func (p *PostgresProvider) finish(ctx context.Context, job *claimedJob, owner string, handlerErr error) error {
	ctx = context.WithoutCancel(ctx)
	now := clock.Now(ctx)

	if handlerErr == nil {
		res := p.db.WithContext(ctx).Exec(
			`UPDATE public.sys_jobs
			 SET state = 'completed', lease_until = NULL, last_error = '', update_time = ?
			 WHERE id = ? AND state = 'running' AND lease_owner = ? AND lease_epoch = ?`,
			now, job.ID, owner, job.LeaseEpoch,
		)
		if res.Error != nil {
			return fmt.Errorf("queue: 写回任务完成状态失败: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			p.warnLeaseLost(job, owner)
			return ErrLeaseLost
		}
		return nil
	}

	message := truncateError(handlerErr)
	if job.Attempt >= job.MaxAttempts {
		res := p.db.WithContext(ctx).Exec(
			`UPDATE public.sys_jobs
			 SET state = 'discarded', lease_until = NULL, last_error = ?, update_time = ?
			 WHERE id = ? AND state = 'running' AND lease_owner = ? AND lease_epoch = ?`,
			message, now, job.ID, owner, job.LeaseEpoch,
		)
		if res.Error != nil {
			return fmt.Errorf("queue: 写回死信状态失败: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			p.warnLeaseLost(job, owner)
			return ErrLeaseLost
		}
		return nil
	}

	runAt := now.Add(p.backoff(job.Attempt))
	res := p.db.WithContext(ctx).Exec(
		`UPDATE public.sys_jobs
		 SET state = 'retryable', run_at = ?, lease_until = NULL, last_error = ?, update_time = ?
		 WHERE id = ? AND state = 'running' AND lease_owner = ? AND lease_epoch = ?`,
		runAt, message, now, job.ID, owner, job.LeaseEpoch,
	)
	if res.Error != nil {
		return fmt.Errorf("queue: 写回重试状态失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		p.warnLeaseLost(job, owner)
		return ErrLeaseLost
	}
	return nil
}

func (p *PostgresProvider) warnLeaseLost(job *claimedJob, owner string) {
	logger.Scene("queue").
		WithFields(map[string]any{"job_id": job.ID, "kind": job.Kind, "worker": owner}).
		Warn("任务租约已被回收，旧 worker 放弃写回（不覆盖新租约）")
}

// backoff 是确定性的指数退避：attempt 从 1 起，base、2*base、4*base … 封顶 backoffMax。
func (p *PostgresProvider) backoff(attempt int) time.Duration {
	base := p.cfg.backoffBase
	if base <= 0 {
		base = defaultPostgresBackoffBase
	}
	limit := p.cfg.backoffMax
	if limit <= 0 {
		limit = defaultPostgresBackoffMax
	}
	d := base
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= limit {
			return limit
		}
	}
	if d > limit {
		return limit
	}
	return d
}

func truncateError(err error) string {
	if err == nil {
		return ""
	}
	const limit = 2000
	msg := err.Error()
	if len(msg) <= limit {
		return msg
	}
	return msg[:limit]
}

// ReclaimExpired 回收租约已到期的 running 任务：未超次数的回 retryable，超次数的直接 discarded。
func (p *PostgresProvider) ReclaimExpired(ctx context.Context) (int64, error) {
	now := clock.Now(ctx)
	res := p.db.WithContext(ctx).Exec(
		`UPDATE public.sys_jobs
		 SET state = CASE WHEN attempt >= max_attempts THEN 'discarded' ELSE 'retryable' END,
		     lease_owner = CASE WHEN attempt >= max_attempts THEN lease_owner ELSE '' END,
		     lease_until = NULL,
		     run_at = ?,
		     last_error = CASE WHEN attempt >= max_attempts THEN '租约过期且重试次数用尽' ELSE last_error END,
		     update_time = ?
		 WHERE state = 'running' AND lease_until IS NOT NULL AND lease_until < ?`,
		now, now, now,
	)
	if res.Error != nil {
		return 0, fmt.Errorf("queue: 回收僵死任务失败: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// Stats 按状态返回只读计数。
func (p *PostgresProvider) Stats(ctx context.Context) (JobStats, error) {
	rows, err := p.db.WithContext(ctx).
		Raw(`SELECT state, count(*) AS total FROM public.sys_jobs GROUP BY state`).
		Rows()
	if err != nil {
		return JobStats{}, fmt.Errorf("queue: 读取队列统计失败: %w", err)
	}
	defer rows.Close()

	var out JobStats
	for rows.Next() {
		var (
			state string
			total int64
		)
		if err := rows.Scan(&state, &total); err != nil {
			return JobStats{}, fmt.Errorf("queue: 读取队列统计失败: %w", err)
		}
		switch state {
		case JobStateAvailable:
			out.Available = total
		case JobStateRunning:
			out.Running = total
		case JobStateCompleted:
			out.Completed = total
		case JobStateRetryable:
			out.Retryable = total
		case JobStateDiscarded:
			out.Discarded = total
		}
	}
	if err := rows.Err(); err != nil {
		return JobStats{}, fmt.Errorf("queue: 读取队列统计失败: %w", err)
	}
	return out, nil
}

// RetryDiscarded 把一条死信重新放回可领取状态（attempt 归零，保留 max_attempts）。
func (p *PostgresProvider) RetryDiscarded(ctx context.Context, id int64) error {
	now := clock.Now(ctx)
	res := p.db.WithContext(ctx).Exec(
		`UPDATE public.sys_jobs
		 SET state = 'available', attempt = 0, lease_owner = '', lease_until = NULL,
		     run_at = ?, last_error = '', update_time = ?
		 WHERE id = ? AND state = 'discarded'`,
		now, now, id,
	)
	if res.Error != nil {
		return fmt.Errorf("queue: 重试死信失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrJobNotFound
	}
	return nil
}

func (p *PostgresProvider) Enqueue(taskType string, payload any, opts ...Option) error {
	return p.enqueue(context.Background(), p.db, taskType, payload, time.Time{}, opts...)
}

func (p *PostgresProvider) EnqueueIn(taskType string, delay time.Duration, payload any, opts ...Option) error {
	if delay < 0 {
		return fmt.Errorf("queue: 延迟时长不能为负")
	}
	return p.enqueue(context.Background(), p.db, taskType, payload, time.Now().Add(delay), opts...)
}

func (p *PostgresProvider) EnqueueAt(taskType string, at time.Time, payload any, opts ...Option) error {
	if at.IsZero() {
		return fmt.Errorf("queue: 入队时刻不能为零值")
	}
	return p.enqueue(context.Background(), p.db, taskType, payload, at, opts...)
}

// EnqueueTx 在调用方事务内入队；tx 为 nil 时只接受 ctx 中的活跃事务。
func (p *PostgresProvider) EnqueueTx(ctx context.Context, tx *gorm.DB, taskType string, payload any, opts ...Option) error {
	if tx == nil {
		active, _, ok := database.ActiveTx(ctx)
		if !ok || active == nil {
			return ErrTxRequired
		}
		tx = active
	}
	return p.enqueue(ctx, tx, taskType, payload, time.Time{}, opts...)
}

type enqueueConfig struct {
	queue    string
	maxRetry int
	retrySet bool
	unique   time.Duration
}

func resolveEnqueueOptions(opts ...Option) (enqueueConfig, error) {
	var bag providerOptionBag
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&bag); err != nil {
			return enqueueConfig{}, err
		}
	}
	return enqueueConfig{
		queue:    bag.Queue,
		maxRetry: bag.MaxRetry,
		retrySet: bag.MaxRetrySet,
		unique:   bag.Unique,
	}, nil
}

func (p *PostgresProvider) enqueue(ctx context.Context, db *gorm.DB, taskType string, payload any, runAt time.Time, opts ...Option) error {
	if db == nil {
		return fmt.Errorf("queue: postgres provider 没有可用的数据库句柄")
	}
	taskType = strings.TrimSpace(taskType)
	if taskType == "" {
		return fmt.Errorf("queue: 任务类型不能为空")
	}
	cfg, err := resolveEnqueueOptions(opts...)
	if err != nil {
		return err
	}
	raw, err := encodePayload(payload)
	if err != nil {
		return err
	}

	now := clock.Now(ctx)
	if runAt.IsZero() {
		runAt = now
	}
	queueName := cfg.queue
	if queueName == "" {
		queueName = "default"
	}
	maxAttempts := defaultPostgresMaxAttempts
	if cfg.retrySet {
		maxAttempts = cfg.maxRetry + 1
	}
	uniqueKey := ""
	if cfg.unique > 0 {
		uniqueKey = buildUniqueKey(taskType, raw)
	}

	// ON CONFLICT DO NOTHING 只会在 uq_sys_jobs_unique_key 命中时生效：
	// 同一业务键在活动态被重复投递视为幂等成功，调用方不需要先查再写。
	res := db.WithContext(ctx).Exec(
		`INSERT INTO public.sys_jobs
		 (queue, kind, payload, state, priority, attempt, max_attempts, unique_key, run_at, lease_owner, lease_epoch, lease_until, last_error, create_time, update_time)
		 VALUES (?, ?, ?::jsonb, 'available', 0, 0, ?, ?, ?, '', 0, NULL, '', ?, ?)
		 ON CONFLICT DO NOTHING`,
		queueName, taskType, string(raw), maxAttempts, uniqueKey, runAt, now, now,
	)
	if res.Error != nil {
		return fmt.Errorf("queue: 任务入队失败: %w", res.Error)
	}
	return nil
}

func encodePayload(payload any) ([]byte, error) {
	switch v := payload.(type) {
	case nil:
		return []byte("{}"), nil
	case []byte:
		if !json.Valid(v) {
			return nil, fmt.Errorf("queue: 任务载荷不是合法 JSON")
		}
		return slices.Clone(v), nil
	case json.RawMessage:
		if !json.Valid(v) {
			return nil, fmt.Errorf("queue: 任务载荷不是合法 JSON")
		}
		return slices.Clone([]byte(v)), nil
	default:
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("queue: 序列化任务载荷失败: %w", err)
		}
		return raw, nil
	}
}

func buildUniqueKey(taskType string, payload []byte) string {
	h := sha256.New()
	h.Write([]byte(taskType))
	h.Write([]byte{0})
	h.Write(payload)
	key := "u:" + taskType + ":" + hex.EncodeToString(h.Sum(nil))
	if len(key) > 191 {
		key = key[:191]
	}
	return key
}

var _ Provider = (*PostgresProvider)(nil)
var _ TxEnqueuer = (*PostgresProvider)(nil)
var _ StatsReader = (*PostgresProvider)(nil)
var _ DiscardedRetrier = (*PostgresProvider)(nil)
