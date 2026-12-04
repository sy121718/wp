// Package event 提供强类型、事务感知的事件总线。
//
// 投递语义分三档，互不混用（档位越靠后越弱，但都不会静默丢事件）：
//
//   - 档 1（OnSync）：立即在当前调用栈内执行。返回 error 直接中断业务，
//     调用方在事务里时随之外层回滚——用于 Before* 一类的拦截校验。
//   - 档 2（OnAfterCommitAsync）：挂到最外层事务 COMMIT 之后经 task.Runner 异步执行，
//     事务回滚则整批丢弃。监听器失败只进 OnListenerError 与结构化日志，
//     绝不改写原业务已经成功的提交结果。
//   - 档 3（OnDurable）：在原事务内把事件写进 sys_jobs（queue.EnqueueTx），
//     提交之后即使进程立刻崩溃，重启后仍能被 worker 可靠消费。
//
// 事件结构体是只读值对象：监听器不得原地修改共享 slice/map。异步监听器拿到的 ctx
// 由 task.Runner 用 context.WithoutCancel 剥掉请求取消信号并施加超时，保留其中的
// 追踪、操作人与语言值。
//
// 本包是纯基础设施：不 import internal/**，不持有包级可变状态。
package event

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/task"
)

// 监听阶段标识，出现在 ListenerError.Stage 与日志字段里。
const (
	StageSync        = "sync"
	StageAfterCommit = "after_commit_async"
	StageDurable     = "durable"
)

// ErrDurableOutsideTx 表示持久事件在没有事务的语境里派发。
var ErrDurableOutsideTx = errors.New("event: 持久事件必须在事务内派发")

// ListenerError 描述一次监听器失败的事实，供独立错误上报使用。
type ListenerError struct {
	// Stage 是失败发生在哪一档（StageSync / StageAfterCommit / StageDurable）。
	Stage string
	// EventType 是事件类型的完整名字，形如 "module.OrderPlaced"。
	EventType string
	// Handler 是监听器函数名，便于定位具体注册点。
	Handler string
	// Err 是监听器返回的错误或恢复出来的 panic。
	Err error
}

func (e ListenerError) Error() string {
	return fmt.Sprintf("event: %s 监听器 %s 处理 %s 失败: %v", e.Stage, e.Handler, e.EventType, e.Err)
}

// Unwrap 支持 errors.Is/As 追到监听器原始错误。
func (e ListenerError) Unwrap() error { return e.Err }

// 监听器统一按 any 存储，派发时再按事件类型断言回去；类型不匹配属于编程错误。
type listener struct {
	name string
	call func(context.Context, any) error
}

// durableListener 是档 3 的一次注册：序列化后落到 sys_jobs 的任务名与消费入口。
type durableListener struct {
	taskType string
}

type entry struct {
	sync    []listener
	async   []listener
	durable []durableListener
}

// durableGroup 按任务名归并同一事件类型的多个持久监听器，保证一次入队只注册一个 handler。
type durableGroup struct {
	handlers []queue.Handler
}

func (g *durableGroup) invoke(ctx context.Context, payload []byte) error {
	for _, h := range g.handlers {
		if err := h(ctx, payload); err != nil {
			return err
		}
	}
	return nil
}

// Bus 是事件总线本体。零值不可用，请用 New 构造。
type Bus struct {
	mu      sync.RWMutex
	entries map[reflect.Type]*entry
	durable map[string]*durableGroup

	runner  *task.Runner
	onError func(ListenerError)
}

// Option 配置 Bus。
type Option func(*Bus)

// WithRunner 注入外部 Runner，复用应用统一的异步超时、并发上限与停机排空。
func WithRunner(runner *task.Runner) Option {
	return func(b *Bus) {
		if runner != nil {
			b.runner = runner
		}
	}
}

// WithListenerErrorHandler 接管提交后监听器失败与持久/同步档的 panic 上报。
func WithListenerErrorHandler(fn func(ListenerError)) Option {
	return func(b *Bus) {
		if fn != nil {
			b.onError = fn
		}
	}
}

// New 构造一条事件总线。未注入 Runner 时自建一个（只服务本总线，不是全局单例）。
func New(opts ...Option) *Bus {
	b := &Bus{
		entries: make(map[reflect.Type]*entry),
		durable: make(map[string]*durableGroup),
		onError: logListenerError,
	}
	for _, opt := range opts {
		opt(b)
	}
	if b.runner == nil {
		b.runner = task.NewRunner(task.RunnerOptions{})
	}
	return b
}

// Runner 返回总线使用的异步 Runner，供组合根在停机时统一排空。
func (b *Bus) Runner() *task.Runner { return b.runner }

// OnSync 注册档 1 监听器：派发时同步执行，返回 error 中断业务并触发外层事务回滚。
func (b *Bus) OnSync[E any](fn func(context.Context, E) error) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	e := b.entryOf(eventType[E]())
	e.sync = append(e.sync, wrapListener(fn))
	b.mu.Unlock()
}

// OnAfterCommitAsync 注册档 2 监听器：只在原事务提交后经 Runner 异步执行。
//
// 监听器的返回值与 panic 都不会回传业务调用方，统一交 OnListenerError 与结构化日志。
func (b *Bus) OnAfterCommitAsync[E any](fn func(context.Context, E) error) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	e := b.entryOf(eventType[E]())
	e.async = append(e.async, wrapListener(fn))
	b.mu.Unlock()
}

// OnDurable 注册档 3 监听器：派发时事件在原事务内写入 sys_jobs，提交后由 worker 消费。
//
// taskType 为空时按事件类型派生（见 DurableTaskType）；同一任务名的多个监听器会在
// 一次消费里按注册顺序依次执行，前一个报错则停止。
func (b *Bus) OnDurable[E any](taskType string, fn func(context.Context, E) error) {
	if b == nil || fn == nil {
		return
	}
	taskType = strings.TrimSpace(taskType)
	if taskType == "" {
		taskType = DurableTaskType[E]()
	}

	handler := queue.Handler(func(ctx context.Context, payload []byte) error {
		var event E
		if err := json.Unmarshal(payload, &event); err != nil {
			return fmt.Errorf("event: 持久事件 %s 反序列化失败: %w", taskType, err)
		}
		return invokeListener(ctx, wrapListener(fn), event)
	})

	b.mu.Lock()
	b.entryOf(eventType[E]()).durable = append(
		b.entryOf(eventType[E]()).durable,
		durableListener{taskType: taskType},
	)
	group, ok := b.durable[taskType]
	if !ok {
		group = &durableGroup{}
		b.durable[taskType] = group
	}
	group.handlers = append(group.handlers, handler)
	b.mu.Unlock()

	queue.Register(taskType, group.invoke)
}

// DispatchTx 是事务内派发的推荐入口：先把 tx 绑进 ctx 再派发。
//
// 三档语义都依赖「ctx 处在事务作用域」这个事实：档 2 靠它挂到 COMMIT 上，
// 档 3 靠它拿到 tx 落库。直接调 Dispatch 时若 ctx 未绑定事务，档 2 会退化成
// 立即异步执行、档 3 报 ErrDurableOutsideTx——所以事务里请用本方法。
func (b *Bus) DispatchTx[E any](ctx context.Context, tx *gorm.DB, event E) error {
	if tx == nil {
		return b.Dispatch(ctx, event)
	}
	// database.WithTx 已经把「事务句柄 + 提交后作用域」绑进 tx.Statement.Context，
	// 直接复用它才留得住档 2 的 COMMIT 挂点；手工构造的 tx 才现场补绑。
	if tx.Statement != nil && tx.Statement.Context != nil {
		return b.Dispatch(tx.Statement.Context, event)
	}
	return b.Dispatch(database.WithTxCtx(ctx, tx, ""), event)
}

// Dispatch 按三档语义派发一个事件。
//
// 档 1 失败立即返回错误（事务随之回滚，档 2/3 不会发生）；档 2 只是登记到
// AfterCommit，调用方拿不到它的结果；档 3 必须在事务内（见 DispatchTx）。
func (b *Bus) Dispatch[E any](ctx context.Context, event E) error {
	if b == nil {
		return nil
	}
	key := eventType[E]()

	b.mu.RLock()
	var syncFns, asyncFns []listener
	var durable []durableListener
	if e := b.entries[key]; e != nil {
		syncFns = append(syncFns, e.sync...)
		asyncFns = append(asyncFns, e.async...)
		durable = append(durable, e.durable...)
	}
	b.mu.RUnlock()

	for _, l := range syncFns {
		if err := invokeListener(ctx, l, event); err != nil {
			return ListenerError{Stage: StageSync, EventType: key.String(), Handler: l.name, Err: err}
		}
	}

	// 持久档先落库：它可能失败并中断业务，此时事务回滚，档 2 也不会执行。
	for _, d := range durable {
		if err := queue.EnqueueTx(ctx, nil, d.taskType, event); err != nil {
			if errors.Is(err, queue.ErrTxRequired) {
				return fmt.Errorf("%w: 事件 %s", ErrDurableOutsideTx, key)
			}
			return fmt.Errorf("event: 持久事件 %s 落库失败: %w", key, err)
		}
	}

	if len(asyncFns) > 0 {
		ev := event
		// Runner.Go 在事务作用域内自动挂到最外层 COMMIT，回滚时整批丢弃。
		b.runner.Go(ctx, func(runCtx context.Context) error {
			for _, l := range asyncFns {
				if err := invokeListener(runCtx, l, ev); err != nil {
					b.report(ListenerError{
						Stage:     StageAfterCommit,
						EventType: key.String(),
						Handler:   l.name,
						Err:       err,
					})
				}
			}
			return nil
		})
	}
	return nil
}

// DurableTaskType 返回事件类型的默认持久任务名，形如 "event:module.OrderPlaced"。
func DurableTaskType[E any]() string {
	t := eventType[E]()
	name := strings.TrimSpace(t.String())
	if name == "" {
		name = "anonymous"
	}
	return "event:" + name
}

// Subscribers 返回某事件类型已注册的三档监听器数量，供诊断与测试核对。
func (b *Bus) Subscribers(eventTypeName string) (sync, async, durable int) {
	if b == nil {
		return 0, 0, 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for t, e := range b.entries {
		if t.String() != eventTypeName {
			continue
		}
		return len(e.sync), len(e.async), len(e.durable)
	}
	return 0, 0, 0
}

func (b *Bus) report(le ListenerError) {
	if b.onError != nil {
		b.onError(le)
		return
	}
	logListenerError(le)
}

func (b *Bus) entryOf(t reflect.Type) *entry {
	if e, ok := b.entries[t]; ok {
		return e
	}
	e := &entry{}
	b.entries[t] = e
	return e
}

// eventType 把泛型参数摊平到反射类型；指针与接口同样可用（按静态类型归组）。
func eventType[E any]() reflect.Type {
	return reflect.TypeOf((*E)(nil)).Elem()
}

func wrapListener[E any](fn func(context.Context, E) error) listener {
	return listener{
		name: listenerName(fn),
		call: func(ctx context.Context, ev any) error {
			typed, ok := ev.(E)
			if !ok {
				return fmt.Errorf("event: 监听器收到不匹配的事件类型 %T", ev)
			}
			return fn(ctx, typed)
		},
	}
}

// invokeListener 把监听器的 panic 收敛成 error，避免一个订阅者拖垮派发链。
func invokeListener(ctx context.Context, l listener, event any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("监听器 panic: %v\n%s", r, debug.Stack())
		}
	}()
	return l.call(ctx, event)
}

func listenerName(fn any) string {
	v := reflect.ValueOf(fn)
	if !v.IsValid() || v.Kind() != reflect.Func || v.IsNil() {
		return "anonymous"
	}
	f := runtime.FuncForPC(v.Pointer())
	if f == nil {
		return "anonymous"
	}
	return shortFuncName(f.Name())
}

// shortFuncName 把 "go_wp/pkg/event.(*Bus).OnSync[...]..." 这类长名压成
// "event.OnSync" 级别的可读片段，日志里足够定位而不刷屏。
func shortFuncName(full string) string {
	if idx := strings.LastIndex(full, "/"); idx >= 0 {
		full = full[idx+1:]
	}
	return strings.TrimSuffix(full, "-fm")
}

func logListenerError(le ListenerError) {
	logger.Scene("event").WithFields(map[string]any{
		"stage":      le.Stage,
		"event_type": le.EventType,
		"handler":    le.Handler,
	}).Error(le.Err, "事件监听器失败")
}
