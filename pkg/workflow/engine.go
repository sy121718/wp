// Package workflow 是持久化长周期工作流引擎。
//
// 设计取舍（与任务书一致，不夸大保证）：
//   - 已记账 completed 的步骤在重放时直接返回缓存输出，所以「进程重启」不会重复执行此前已完整的步骤；
//   - 若外部副作用已成功、步骤完成记录尚未落库时进程崩溃，重放会再次调用该步骤：
//     引擎把确定性的 IdempotencyKey（workflowID + ":" + stepKey）交给调用方，
//     由业务侧做幂等或结果回查。引擎不宣称自动保证外部零副作用；
//   - 所有状态写回都校验 lease_epoch，旧 worker 的迟到写回被拒绝。
//
// 本包是纯基础设施：不 import internal/**，不持有包级可变状态。
package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/utils"
)

// 工作流状态。
const (
	StatusRunning   = "running"
	StatusWaiting   = "waiting"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusTimedOut  = "timed_out"
)

// 步骤状态。
const (
	stepRunning   = "running"
	stepWaiting   = "waiting"
	stepCompleted = "completed"
	stepFailed    = "failed"
)

// 队列任务类型。
const (
	TaskResume = "workflow:resume"
	TaskWake   = "workflow:wake"
)

// sleepWaitPrefix 标记「定时睡眠」的等待事件，唤醒后继续而不是判超时。
const sleepWaitPrefix = "sleep:"

// 错误。
var (
	// ErrAwaiting 表示工作流已挂起等待事件或睡眠到期：不是失败，执行函数应原样返回。
	ErrAwaiting = errors.New("workflow: 工作流已挂起")
	// ErrLeaseLost 表示写回时租约代次已过期（另一个 worker 接管了该工作流）。
	ErrLeaseLost = errors.New("workflow: 租约已失效")
	// ErrUnknownFlow 表示没有注册同名工作流定义。
	ErrUnknownFlow = errors.New("workflow: 未注册的工作流定义")
	// ErrAwaitTimeout 表示等待事件超时。
	ErrAwaitTimeout = errors.New("workflow: 等待事件超时")
)

// WorkflowFunc 是工作流定义：通过 Run 的 Step / AwaitEvent / Sleep 推进。
type WorkflowFunc func(ctx context.Context, run *Run) error

// ResumePayload 是恢复任务载荷。
type ResumePayload struct {
	WorkflowID string `json:"workflow_id"`
}

// WakePayload 是超时唤醒任务载荷。
type WakePayload struct {
	WorkflowID string `json:"workflow_id"`
}

// StepMeta 是交给步骤函数的确定性元数据。
type StepMeta struct {
	// WorkflowID 是工作流实例号。
	WorkflowID string
	// StepKey 是步骤键。
	StepKey string
	// IdempotencyKey 由 workflowID + ":" + stepKey 派生，重放时保持不变。
	IdempotencyKey string
	// Attempt 是该步骤被执行的次数（含本次）。
	Attempt int
}

// Engine 是工作流引擎。
type Engine struct {
	db       *gorm.DB
	nodeID   string
	leaseTTL time.Duration
	now      func() time.Time

	mu   sync.RWMutex
	defs map[string]WorkflowFunc

	// crashHook 只供测试注入「副作用成功、记录未落库」窗口的崩溃。
	crashHook func(stepKey string)
}

// Config 配置引擎。
type Config struct {
	DB       *gorm.DB
	NodeID   string
	LeaseTTL time.Duration
	Clock    func() time.Time
}

// New 构造引擎。
func New(cfg Config) *Engine {
	nodeID := strings.TrimSpace(cfg.NodeID)
	if nodeID == "" {
		nodeID = "node-" + utils.NewTimeOrderedID()
	}
	leaseTTL := cfg.LeaseTTL
	if leaseTTL <= 0 {
		leaseTTL = 30 * time.Second
	}
	now := cfg.Clock
	if now == nil {
		now = time.Now
	}
	return &Engine{
		db:       cfg.DB,
		nodeID:   nodeID,
		leaseTTL: leaseTTL,
		now:      now,
		defs:     make(map[string]WorkflowFunc),
	}
}

// Register 注册一个工作流定义。
func (e *Engine) Register(name string, fn WorkflowFunc) {
	if e == nil || fn == nil {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	e.mu.Lock()
	e.defs[name] = fn
	e.mu.Unlock()
}

// RegisterQueueHandlers 把恢复与唤醒任务挂到队列（组合根在 queue.Init 后调用一次）。
func (e *Engine) RegisterQueueHandlers() {
	queue.Register(TaskResume, func(ctx context.Context, raw []byte) error {
		var payload ResumePayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("workflow: 恢复任务载荷非法: %w", err)
		}
		return e.Resume(ctx, payload.WorkflowID)
	})
	queue.Register(TaskWake, func(ctx context.Context, raw []byte) error {
		var payload WakePayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("workflow: 唤醒任务载荷非法: %w", err)
		}
		return e.HandleWake(ctx, payload.WorkflowID)
	})
}

// Start 创建并立即排队一个工作流实例。
func (e *Engine) Start(ctx context.Context, name string, input any) (string, error) {
	if e == nil || e.db == nil {
		return "", errors.New("workflow: 引擎未初始化")
	}
	e.mu.RLock()
	_, ok := e.defs[strings.TrimSpace(name)]
	e.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownFlow, name)
	}

	raw, err := json.Marshal(input)
	if err != nil {
		return "", fmt.Errorf("workflow: 输入编码失败: %w", err)
	}
	id := "wf_" + utils.NewTimeOrderedID()

	_, err = database.WithTx(ctx, e.db, func(tx *gorm.DB) (struct{}, error) {
		if err := tx.Exec(
			`INSERT INTO sys_workflows (id, name, status, input) VALUES (?, ?, ?, ?)`,
			id, name, StatusWaiting, raw,
		).Error; err != nil {
			return struct{}{}, err
		}
		txCtx := database.WithTxCtx(ctx, tx, "")
		return struct{}{}, queue.EnqueueTx(txCtx, tx, TaskResume, ResumePayload{WorkflowID: id})
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// Resume 领取并执行一个工作流；没有可领取的实例时返回 nil。
func (e *Engine) Resume(ctx context.Context, workflowID string) error {
	if e == nil || e.db == nil {
		return errors.New("workflow: 引擎未初始化")
	}
	claim, ok, err := e.claim(ctx, workflowID, StatusWaiting)
	if err != nil || !ok {
		return err
	}
	return e.execute(ctx, claim)
}

type claimed struct {
	ID    string `gorm:"column:id"`
	Name  string `gorm:"column:name"`
	Epoch int64  `gorm:"column:lease_epoch"`
	Input []byte `gorm:"column:input"`
}

// claim 用「状态 + 到期租约」CAS 拿下一个实例；并发领取只有一个成功。
func (e *Engine) claim(ctx context.Context, workflowID, fromStatus string) (claimed, bool, error) {
	now := e.now()
	var row claimed
	res := e.db.WithContext(ctx).Raw(`
		UPDATE sys_workflows
		SET status = ?, lease_owner = ?, lease_epoch = lease_epoch + 1, lease_until = ?, update_time = ?
		WHERE id = ?
		  AND (status = ? OR (status = ? AND (lease_until IS NULL OR lease_until < ?)))
		RETURNING id, name, lease_epoch, input`,
		StatusRunning, e.nodeID, now.Add(e.leaseTTL), now,
		workflowID,
		fromStatus, StatusRunning, now,
	).Scan(&row)
	if res.Error != nil {
		return claimed{}, false, res.Error
	}
	if res.RowsAffected == 0 {
		return claimed{}, false, nil
	}
	return row, true, nil
}

func (e *Engine) execute(ctx context.Context, claim claimed) (err error) {
	e.mu.RLock()
	fn := e.defs[claim.Name]
	e.mu.RUnlock()
	if fn == nil {
		e.finish(ctx, claim, StatusFailed, "未注册的工作流定义")
		return fmt.Errorf("%w: %s", ErrUnknownFlow, claim.Name)
	}

	run := &Run{engine: e, id: claim.ID, name: claim.Name, epoch: claim.Epoch, input: claim.Input}

	defer func() {
		if r := recover(); r != nil {
			// 崩溃窗口：外部副作用可能已发生，但完成记录未落库。保持 waiting 让租约过期后被重放，
			// 重放时 Step 会把同一个 IdempotencyKey 交回业务方做幂等/回查。
			e.markWaiting(ctx, run, fmt.Sprintf("panic: %v", r))
			err = fmt.Errorf("workflow: 执行 panic: %v", r)
		}
	}()

	if execErr := fn(ctx, run); execErr != nil {
		if errors.Is(execErr, ErrAwaiting) {
			return nil
		}
		e.finish(ctx, claim, StatusFailed, execErr.Error())
		return execErr
	}
	e.finish(ctx, claim, StatusCompleted, "")
	return nil
}

func (e *Engine) finish(ctx context.Context, claim claimed, status, lastErr string) {
	output := ""
	if status == StatusCompleted {
		output = "{}"
	}
	res := e.db.WithContext(ctx).Exec(`
		UPDATE sys_workflows
		SET status = ?, output = COALESCE(NULLIF(?, '')::jsonb, output), wait_event = '', wait_until = NULL,
		    lease_owner = '', lease_until = NULL, last_error = ?, update_time = ?
		WHERE id = ? AND lease_epoch = ?`,
		status, output, lastErr, e.now(), claim.ID, claim.Epoch)
	if res.Error != nil {
		logger.Scene("workflow").WithFields(map[string]any{"workflow_id": claim.ID}).Error(res.Error, "更新工作流状态失败")
		return
	}
	if res.RowsAffected == 0 {
		logger.Scene("workflow").WithFields(map[string]any{
			"workflow_id": claim.ID, "epoch": claim.Epoch, "status": status,
		}).Warn("工作流写回被拒（租约已失效）")
	}
}

func (e *Engine) markWaiting(ctx context.Context, run *Run, reason string) {
	_ = e.db.WithContext(ctx).Exec(`
		UPDATE sys_workflows
		SET status = ?, last_error = ?, update_time = ?
		WHERE id = ? AND lease_epoch = ? AND status = ?`,
		StatusWaiting, reason, e.now(), run.id, run.epoch, StatusRunning).Error
}

// HandleWake 处理超时唤醒：等待业务信号到期判超时，sleep 到期则继续执行。
func (e *Engine) HandleWake(ctx context.Context, workflowID string) error {
	now := e.now()
	var row struct {
		Status    string     `gorm:"column:status"`
		WaitEvent string     `gorm:"column:wait_event"`
		WaitUntil *time.Time `gorm:"column:wait_until"`
	}
	if err := e.db.WithContext(ctx).Raw(
		`SELECT status, wait_event, wait_until FROM sys_workflows WHERE id = ?`, workflowID,
	).Scan(&row).Error; err != nil {
		return err
	}
	if row.Status != StatusWaiting || row.WaitUntil == nil {
		return nil
	}
	if now.Before(*row.WaitUntil) {
		// 任务被提前投递（或时钟漂移）：交给到期扫描兜底，避免忙等。
		return nil
	}

	if strings.HasPrefix(row.WaitEvent, sleepWaitPrefix) {
		claim, ok, err := e.claim(ctx, workflowID, StatusWaiting)
		if err != nil || !ok {
			return err
		}
		return e.execute(ctx, claim)
	}

	res := e.db.WithContext(ctx).Exec(`
		UPDATE sys_workflows
		SET status = ?, last_error = ?, wait_event = '', wait_until = NULL,
		    lease_owner = '', lease_until = NULL, update_time = ?
		WHERE id = ? AND status = ? AND wait_until IS NOT NULL AND wait_until <= ?`,
		StatusTimedOut, ErrAwaitTimeout.Error(), now, workflowID, StatusWaiting, now)
	if res.Error != nil {
		return res.Error
	}
	return nil
}

// Tick 扫描已到期的等待，作为唤醒任务的兜底（建议挂到周期任务，间隔 <= 1s）。
func (e *Engine) Tick(ctx context.Context, limit int) (int, error) {
	if e == nil || e.db == nil {
		return 0, errors.New("workflow: 引擎未初始化")
	}
	if limit <= 0 {
		limit = 100
	}
	var rows []struct {
		ID        string `gorm:"column:id"`
		WaitEvent string `gorm:"column:wait_event"`
	}
	if err := e.db.WithContext(ctx).Raw(`
		SELECT id, wait_event FROM sys_workflows
		WHERE status = ? AND wait_until IS NOT NULL AND wait_until <= ?
		ORDER BY wait_until LIMIT ?`, StatusWaiting, e.now(), limit).Scan(&rows).Error; err != nil {
		return 0, err
	}
	n := 0
	for _, row := range rows {
		if err := e.HandleWake(ctx, row.ID); err != nil {
			logger.Scene("workflow").WithFields(map[string]any{"workflow_id": row.ID}).Error(err, "唤醒工作流失败")
			continue
		}
		n++
	}
	return n, nil
}

// Signal 投递外部信号：按 dedupe_key 幂等落表，并在状态仍为 waiting 时唤醒工作流。
//
// 返回 accepted=false 表示重复信号（同一 dedupe_key 已存在）或工作流已不在等待态。
func (e *Engine) Signal(ctx context.Context, workflowID, eventKey, dedupeKey string, payload any) (bool, error) {
	if e == nil || e.db == nil {
		return false, errors.New("workflow: 引擎未初始化")
	}
	eventKey = strings.TrimSpace(eventKey)
	if eventKey == "" {
		return false, errors.New("workflow: 事件键不能为空")
	}
	dedupeKey = strings.TrimSpace(dedupeKey)
	if dedupeKey == "" {
		dedupeKey = eventKey
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return false, fmt.Errorf("workflow: 信号载荷编码失败: %w", err)
	}

	accepted := false
	_, err = database.WithTx(ctx, e.db, func(tx *gorm.DB) (struct{}, error) {
		var inserted int64
		if err := tx.Raw(`
			INSERT INTO sys_workflow_signals (workflow_id, event_key, dedupe_key, payload)
			VALUES (?, ?, ?, ?)
			ON CONFLICT (workflow_id, dedupe_key) DO NOTHING
			RETURNING id`, workflowID, eventKey, dedupeKey, raw).Scan(&inserted).Error; err != nil {
			return struct{}{}, err
		}
		if inserted == 0 {
			return struct{}{}, nil // 重复信号：不重复唤醒
		}

		now := e.now()
		res := tx.Exec(`
			UPDATE sys_workflows
			SET status = ?, wait_event = '', wait_until = NULL,
			    lease_owner = '', lease_until = NULL, lease_epoch = lease_epoch + 1, update_time = ?
			WHERE id = ? AND status = ?`,
			StatusRunning, now, workflowID, StatusWaiting)
		if res.Error != nil {
			return struct{}{}, res.Error
		}
		if res.RowsAffected == 0 {
			// 工作流已不在等待态（例如已被超时判定）：信号留档但不唤醒。
			return struct{}{}, nil
		}
		accepted = true
		txCtx := database.WithTxCtx(ctx, tx, "")
		return struct{}{}, queue.EnqueueTx(txCtx, tx, TaskResume, ResumePayload{WorkflowID: workflowID})
	})
	if err != nil {
		return false, err
	}
	return accepted, nil
}

// Status 读取工作流当前状态与等待信息（供测试与诊断）。
func (e *Engine) Status(ctx context.Context, workflowID string) (string, string, *time.Time, error) {
	var row struct {
		Status    string     `gorm:"column:status"`
		WaitEvent string     `gorm:"column:wait_event"`
		WaitUntil *time.Time `gorm:"column:wait_until"`
	}
	err := e.db.WithContext(ctx).Raw(`
		SELECT status, wait_event, wait_until FROM sys_workflows WHERE id = ?`, workflowID).Scan(&row).Error
	return row.Status, row.WaitEvent, row.WaitUntil, err
}

// Run 是一次执行中的工作流上下文。
type Run struct {
	engine *Engine
	id     string
	name   string
	epoch  int64
	input  []byte
}

// ID 返回工作流实例号。
func (r *Run) ID() string { return r.id }

// Name 返回工作流定义名。
func (r *Run) Name() string { return r.name }

// Input 返回原始输入 JSON。
func (r *Run) Input() []byte { return r.input }

// IdempotencyKey 返回步骤的确定性幂等键（workflowID + ":" + stepKey）。
func (r *Run) IdempotencyKey(stepKey string) string {
	return r.id + ":" + stepKey
}

// now 走引擎注入的时钟（测试可固定）。
func (r *Run) now() time.Time {
	if r.engine != nil && r.engine.now != nil {
		return r.engine.now()
	}
	return time.Now()
}
