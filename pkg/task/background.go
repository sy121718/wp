package task

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// ErrRunnerClosing 表示 Runner 已进入停机排空阶段，拒绝新任务。
var ErrRunnerClosing = errors.New("task: runner is closing")

// DefaultBackgroundTimeout 是 RunnerOptions.DefaultTimeout <= 0 时采用的默认单任务超时。
const DefaultBackgroundTimeout = 30 * time.Second

// RunnerOptions 配置轻异步 Runner。
type RunnerOptions struct {
	// DefaultTimeout 是单个异步任务的默认超时（<=0 用 DefaultBackgroundTimeout）。
	DefaultTimeout time.Duration
	// MaxConcurrent 限制同时**执行**的任务数（<=0 不限）；等信号量的任务仍计入 InFlight。
	MaxConcurrent int
	// OnError 接收任务返回的错误与捕获的 *PanicError，以及停机后新投递的 ErrRunnerClosing。
	OnError func(err error)
}

// Runner 是轻异步任务的投递与停机排空器，不持久化、不做重试。
//
// 它只解决一件事：请求收尾时的非关键异步工作（通知、审计、触发重建）不能丢在
// 进程退出前的半空中，也不能被请求取消连坐。需要持久化与重试的作业走 pkg/queue。
type Runner struct {
	defaultTimeout time.Duration
	sem            chan struct{}
	onError        func(error)

	mu       sync.Mutex
	closing  bool
	inflight int64

	wg sync.WaitGroup
}

// NewRunner 构造一个独立的 Runner（本包不提供包级全局实例）。
func NewRunner(opts RunnerOptions) *Runner {
	timeout := opts.DefaultTimeout
	if timeout <= 0 {
		timeout = DefaultBackgroundTimeout
	}
	r := &Runner{
		defaultTimeout: timeout,
		onError:        opts.OnError,
	}
	if opts.MaxConcurrent > 0 {
		r.sem = make(chan struct{}, opts.MaxConcurrent)
	}
	return r
}

// Go 投递一个轻异步任务。
//
//  1. ctx 处于活跃事务作用域中时，任务挂起到最外层 COMMIT 成功后才启动；事务回滚则丢弃。
//  2. 启动的 goroutine 继承 ctx 的值，但用 context.WithoutCancel 剥离请求取消信号，
//     并施加 DefaultTimeout 上限。
//  3. 任务返回的错误或捕获的 *PanicError 统一交 OnError。
//  4. Runner 已进入关闭阶段时拒绝新任务并上报 ErrRunnerClosing。
func (r *Runner) Go(ctx context.Context, fn func(context.Context) error) {
	if r == nil || fn == nil {
		return
	}
	ctx = normalizeCtx(ctx)

	// 事务内投递：挂在最外层提交后，回滚时由 Discard 直接抹掉。
	if AfterCommit(ctx, func() { r.dispatch(ctx, fn) }) {
		return
	}
	r.dispatch(ctx, fn)
}

// GoCommitted 在事务提交后立刻投递（供 AfterCommit 之外的自定义提交点使用）。
func (r *Runner) GoCommitted(ctx context.Context, fn func(context.Context) error) {
	if r == nil || fn == nil {
		return
	}
	r.dispatch(normalizeCtx(ctx), fn)
}

// dispatch 做关闭检查、计数与启动 goroutine。异步任务之间互不阻塞调用方。
func (r *Runner) dispatch(ctx context.Context, fn func(context.Context) error) {
	if err := r.begin(); err != nil {
		r.report(err)
		return
	}
	go func() {
		defer r.finish()
		if r.sem != nil {
			r.sem <- struct{}{}
			defer func() { <-r.sem }()
		}
		runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.defaultTimeout)
		defer cancel()
		if err := invoke(runCtx, fn); err != nil {
			r.report(err)
		}
	}()
}

// begin 登记一个在途任务；已关闭时返回 ErrRunnerClosing。
func (r *Runner) begin() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closing {
		return ErrRunnerClosing
	}
	atomic.AddInt64(&r.inflight, 1)
	r.wg.Add(1)
	return nil
}

func (r *Runner) finish() {
	atomic.AddInt64(&r.inflight, -1)
	r.wg.Done()
}

func (r *Runner) report(err error) {
	if err == nil {
		return
	}
	if handler := r.onError; handler != nil {
		handler(err)
	}
}

// Wait 标记 Runner 进入关闭状态并阻塞等待所有在途异步任务完成，或 ctx 超时返回 ctx.Err()。
//
// 关闭是一次性的：第一次调用之后，新投递一律得到 ErrRunnerClosing。
func (r *Runner) Wait(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	r.closing = true
	r.mu.Unlock()

	ctx = normalizeCtx(ctx)
	if r.inflightNow() == 0 {
		return nil
	}

	drained := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(drained)
	}()

	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// InFlight 返回当前仍在执行（或等并发额度）的异步任务数。
func (r *Runner) InFlight() int64 {
	if r == nil {
		return 0
	}
	return r.inflightNow()
}

func (r *Runner) inflightNow() int64 {
	return atomic.LoadInt64(&r.inflight)
}
