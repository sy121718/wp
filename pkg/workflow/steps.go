package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/queue"
)

// Step 执行一个可重放步骤。
//
// 已 completed 的步骤直接返回缓存输出，不再次调用 fn；否则调用 fn 并在成功后记账。
// fn 拿到的 IdempotencyKey 在重放时保持不变——涉及外部副作用的步骤必须用它做幂等或回查。
func (r *Run) Step[R any](ctx context.Context, key string, fn func(context.Context, StepMeta) (R, error)) (R, error) {
	var zero R
	key = strings.TrimSpace(key)
	if key == "" {
		return zero, errors.New("workflow: 步骤键不能为空")
	}
	if fn == nil {
		return zero, errors.New("workflow: 步骤函数为空")
	}

	output, attempts, done, err := r.loadStep(ctx, key)
	if err != nil {
		return zero, err
	}
	if done {
		if err := json.Unmarshal(output, &zero); err != nil {
			return zero, fmt.Errorf("workflow: 步骤 %s 缓存输出解码失败: %w", key, err)
		}
		return zero, nil
	}

	meta := StepMeta{
		WorkflowID:     r.id,
		StepKey:        key,
		IdempotencyKey: r.IdempotencyKey(key),
		Attempt:        attempts + 1,
	}
	out, callErr := fn(ctx, meta)
	if callErr != nil {
		_ = r.recordStepFailure(ctx, key, callErr)
		return zero, callErr
	}

	// 崩溃窗口注入点：外部副作用已经成功，完成记录还没落库。
	if r.engine != nil && r.engine.crashHook != nil {
		r.engine.crashHook(key)
	}

	raw, err := json.Marshal(out)
	if err != nil {
		return zero, fmt.Errorf("workflow: 步骤 %s 输出编码失败: %w", key, err)
	}
	if err := r.saveStepCompleted(ctx, key, raw); err != nil {
		return zero, err
	}
	return out, nil
}

// AwaitEvent 等待一个外部信号。
//
// 已到达的未消费信号会被立即消费并返回；否则把工作流挂起到绝对时刻并投递超时唤醒任务，
// 同时返回 ErrAwaiting，执行函数应原样上抛。
func (r *Run) AwaitEvent[E any](ctx context.Context, eventKey string, timeout time.Duration) (E, error) {
	var zero E
	eventKey = strings.TrimSpace(eventKey)
	if eventKey == "" {
		return zero, errors.New("workflow: 事件键不能为空")
	}

	raw, ok, err := r.consumeSignal(ctx, eventKey)
	if err != nil {
		return zero, err
	}
	if ok {
		if err := json.Unmarshal(raw, &zero); err != nil {
			return zero, fmt.Errorf("workflow: 信号 %s 载荷解码失败: %w", eventKey, err)
		}
		return zero, nil
	}

	var deadline *time.Time
	if timeout > 0 {
		at := r.now().Add(timeout)
		deadline = &at
	}
	if err := r.suspend(ctx, eventKey, deadline); err != nil {
		return zero, err
	}
	if timeout > 0 {
		_ = queue.EnqueueIn(TaskWake, timeout, WakePayload{WorkflowID: r.id})
	}
	return zero, ErrAwaiting
}

// Sleep 让工作流在指定时长后继续。
//
// 首次进入把绝对到期时刻持久化到步骤记录；重启/重放读到同一个 wake_at，不会重新顺延。
func (r *Run) Sleep(ctx context.Context, key string, d time.Duration) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("workflow: 睡眠键不能为空")
	}
	if d < 0 {
		d = 0
	}
	now := r.now()

	wakeAt, exists, err := r.loadSleep(ctx, key)
	if err != nil {
		return err
	}
	if !exists {
		wakeAt = now.Add(d)
		if err := r.saveSleep(ctx, key, wakeAt); err != nil {
			return err
		}
	} else if !now.Before(wakeAt) {
		if err := r.markStepStatus(ctx, key, stepCompleted, ""); err != nil {
			return err
		}
		return nil
	}

	if err := r.suspend(ctx, sleepWaitPrefix+key, &wakeAt); err != nil {
		return err
	}
	if remaining := wakeAt.Sub(now); remaining > 0 {
		_ = queue.EnqueueIn(TaskWake, remaining, WakePayload{WorkflowID: r.id})
	}
	return ErrAwaiting
}

func (r *Run) loadStep(ctx context.Context, key string) ([]byte, int, bool, error) {
	var row struct {
		Status   string
		Output   []byte
		Attempts int
	}
	res := r.engine.db.WithContext(ctx).Raw(`
		SELECT status, output, attempts FROM sys_workflow_steps
		WHERE workflow_id = ? AND step_key = ?`, r.id, key).Scan(&row)
	if res.Error != nil {
		return nil, 0, false, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, 0, false, nil
	}
	return row.Output, row.Attempts, row.Status == stepCompleted, nil
}

// saveStepCompleted 在「租约仍有效」的前提下记账，旧 worker 的写回被 CTE 直接过滤掉。
func (r *Run) saveStepCompleted(ctx context.Context, key string, output []byte) error {
	var id int64
	res := r.engine.db.WithContext(ctx).Raw(`
		WITH ok AS (
			SELECT 1 AS v FROM sys_workflows
			WHERE id = ? AND lease_epoch = ? AND status = ?
		)
		INSERT INTO sys_workflow_steps (workflow_id, step_key, status, output, attempts)
		SELECT ?, ?, ?, ?, 1 FROM ok
		ON CONFLICT (workflow_id, step_key) DO UPDATE
		SET status = EXCLUDED.status, output = EXCLUDED.output,
		    attempts = sys_workflow_steps.attempts + 1, last_error = '', update_time = ?
		RETURNING id`,
		r.id, r.epoch, StatusRunning,
		r.id, key, stepCompleted, output, r.now(),
	).Scan(&id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeaseLost
	}
	return nil
}

func (r *Run) recordStepFailure(ctx context.Context, key string, cause error) error {
	if cause == nil {
		return nil
	}
	var id int64
	res := r.engine.db.WithContext(ctx).Raw(`
		WITH ok AS (
			SELECT 1 AS v FROM sys_workflows
			WHERE id = ? AND lease_epoch = ? AND status = ?
		)
		INSERT INTO sys_workflow_steps (workflow_id, step_key, status, output, attempts, last_error)
		SELECT ?, ?, ?, '{}'::jsonb, 1, ? FROM ok
		ON CONFLICT (workflow_id, step_key) DO UPDATE
		SET status = EXCLUDED.status, attempts = sys_workflow_steps.attempts + 1,
		    last_error = EXCLUDED.last_error, update_time = ?
		RETURNING id`,
		r.id, r.epoch, StatusRunning,
		r.id, key, stepFailed, cause.Error(), r.now(),
	).Scan(&id)
	return res.Error
}

// consumeSignal 用 SKIP LOCKED 抢一条未消费信号；并发消费者不会拿到同一条。
func (r *Run) consumeSignal(ctx context.Context, eventKey string) ([]byte, bool, error) {
	var row struct {
		Payload []byte
	}
	res := r.engine.db.WithContext(ctx).Raw(`
		UPDATE sys_workflow_signals
		SET consumed_at = ?
		WHERE id = (
			SELECT id FROM sys_workflow_signals
			WHERE workflow_id = ? AND event_key = ? AND consumed_at IS NULL
			ORDER BY id
			LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING payload`, r.now(), r.id, eventKey).Scan(&row)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, false, nil
	}
	return row.Payload, true, nil
}

func (r *Run) suspend(ctx context.Context, waitEvent string, until *time.Time) error {
	res := r.engine.db.WithContext(ctx).Exec(`
		UPDATE sys_workflows
		SET status = ?, wait_event = ?, wait_until = ?, lease_owner = '', lease_until = NULL, update_time = ?
		WHERE id = ? AND lease_epoch = ? AND status = ?`,
		StatusWaiting, waitEvent, until, r.now(), r.id, r.epoch, StatusRunning)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeaseLost
	}
	return nil
}

func (r *Run) loadSleep(ctx context.Context, key string) (time.Time, bool, error) {
	output, _, done, err := r.loadStep(ctx, key)
	if err != nil || done {
		return time.Time{}, false, err
	}
	if len(output) == 0 {
		return time.Time{}, false, nil
	}
	var payload struct {
		WakeAt time.Time `json:"wake_at"`
	}
	if err := json.Unmarshal(output, &payload); err != nil {
		return time.Time{}, false, fmt.Errorf("workflow: 睡眠记录 %s 解码失败: %w", key, err)
	}
	if payload.WakeAt.IsZero() {
		return time.Time{}, false, nil
	}
	return payload.WakeAt, true, nil
}

func (r *Run) saveSleep(ctx context.Context, key string, wakeAt time.Time) error {
	raw, err := json.Marshal(struct {
		WakeAt time.Time `json:"wake_at"`
	}{WakeAt: wakeAt})
	if err != nil {
		return err
	}
	return r.markStepStatus(ctx, key, stepWaiting, string(raw))
}

func (r *Run) markStepStatus(ctx context.Context, key, status, rawOutput string) error {
	var id int64
	res := r.engine.db.WithContext(ctx).Raw(`
		WITH ok AS (
			SELECT 1 AS v FROM sys_workflows
			WHERE id = ? AND lease_epoch = ? AND status = ?
		)
		INSERT INTO sys_workflow_steps (workflow_id, step_key, status, output, attempts)
		SELECT ?, ?, ?, COALESCE(NULLIF(?, '')::jsonb, '{}'::jsonb), 1 FROM ok
		ON CONFLICT (workflow_id, step_key) DO UPDATE
		SET status = EXCLUDED.status, output = EXCLUDED.output, update_time = ?
		RETURNING id`,
		r.id, r.epoch, StatusRunning,
		r.id, key, status, rawOutput, r.now(),
	).Scan(&id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeaseLost
	}
	return nil
}
