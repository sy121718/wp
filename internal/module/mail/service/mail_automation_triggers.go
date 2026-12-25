package mailservice

import (
	"context"
	"errors"
	"fmt"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"strings"
	"sync"
	"time"
)

const (
	// AutomationDraftEntryKey 是新建自动化唯一的入口节点 key。
	AutomationDraftEntryKey    = "n1"
	mailAutomationTickInterval = time.Minute

	mailAutomationTickLimit = 500

	mailAutomationTickTimeout = 30 * time.Second
)

func (s *Service) EnqueueDueRuns(ctx context.Context, limit int) (queued int, err error) {
	now := time.Now()
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		runs, err := s.m.LockDueRunsTx(ctx, tx, now, limit)
		if err != nil {
			return err
		}
		for _, run := range runs {
			if err = s.m.UpdateActiveRunTx(ctx, tx, run.ID, map[string]any{"status": mailmodel.RunStatusRunning, "next_run_at": nil, "update_time": now}); err != nil {
				return err
			}
			payload := AutomationRunPayload{RunID: run.ID}
			err = queue.EnqueueTx(ctx, tx, TaskMailAutomationRun, payload, queue.WithQueue("default"), queue.WithMaxRetry(3))
			if errors.Is(err, queue.ErrTxEnqueueUnsupported) {
				err = automationRunTask.Enqueue(payload)
			}
			if err != nil {
				return err
			}
			queued++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return queued, nil
}

// StartMailAutomationScheduler 启动自动化延时兜底扫描；返回的 stop 取消循环并等待在途一轮结束。
//
// ctx 是进程/装配级上下文：收尾时先 cancel、再 stop 等待，最后关数据库。
func StartMailAutomationScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	return startMailAutomationScheduler(ctx, svc, mailAutomationTickInterval)
}

// StartMailAutomationSchedulerWithInterval 与上同，只是显式指定间隔（测试与运维用）。
func StartMailAutomationSchedulerWithInterval(ctx context.Context, svc *Service, interval time.Duration) func() {
	return startMailAutomationScheduler(ctx, svc, interval)
}

func startMailAutomationScheduler(ctx context.Context, svc *Service, interval time.Duration) func() {
	return runMailAutomationTickLoop(ctx, func(runCtx context.Context) {
		if svc == nil {
			return
		}
		queued, err := svc.EnqueueDueRuns(runCtx, mailAutomationTickLimit)
		if err != nil {
			logger.Scene("mail").Error(err, "自动化延时兜底扫描失败（下一轮重试）")
			return
		}
		if queued > 0 {
			logger.Scene("mail").With("queued", queued).
				Info("自动化延时兜底：已重新投递到点的等待实例")
		}
		// segment_joined 没有天然事件源：同一轮里增量扫描分群新增成员并触发。
		fired, serr := svc.ScanSegmentJoins(runCtx, segmentJoinBatch)
		if serr != nil {
			logger.Scene("mail").Error(serr, "分群加入扫描失败（下一轮重试）")
		} else if fired > 0 {
			logger.Scene("mail").With("fired", fired).Info("分群加入：已触发自动化实例")
		}
	}, interval)
}

// runMailAutomationTickLoop 用共享周期原语跑兜底扫描：取消后不再启动新轮，
// 返回的 stop 等待在途一轮结束。
func runMailAutomationTickLoop(ctx context.Context, run func(context.Context), interval time.Duration) (stop func()) {
	if interval <= 0 {
		interval = mailAutomationTickInterval
	}
	if ctx == nil {
		ctx = context.Background()
	}
	loopCtx, cancelLoop := context.WithCancel(ctx)
	wait := lifecycle.PeriodicTask{
		Interval: interval,
		Timeout:  mailAutomationTickTimeout,
		Round:    run,
		OnPanic: func(r any) {
			logger.Scene("mail").Error(fmt.Errorf("panic: %v", r),
				"自动化延时兜底扫描单轮 panic（已收敛，下一轮照常；不影响进程）")
		},
	}.Start(loopCtx)

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			cancelLoop()
			wait()
		})
	}
}

func (s *Service) StartRun(ctx context.Context, automationID, contactID uint64, triggerEvent string) (newRun bool, err error) {
	if automationID == 0 || contactID == 0 {
		return false, mailenums.Err(mailenums.ErrInvalidParam)
	}
	automation, err := s.m.GetAutomation(ctx, automationID)
	if err != nil {
		return false, mailenums.Err(mailenums.ErrAutomationNotFound)
	}

	if automation.Status != mailmodel.AutomationStatusActive {
		return false, nil
	}
	return s.startRunWithAutomation(ctx, automation, contactID, triggerEvent)
}

func (s *Service) startRunWithAutomation(ctx context.Context, automation *mailmodel.MailAutomationEntity,
	contactID uint64, triggerEvent string) (newRun bool, err error) {
	if automation == nil || automation.ID == 0 || contactID == 0 {
		return false, mailenums.Err(mailenums.ErrInvalidParam)
	}
	if _, cerr := s.m.GetContact(ctx, contactID); cerr != nil {
		return false, mailenums.Err(mailenums.ErrContactNotFound)
	}
	def, derr := ParseDefinition(automation.Definition)
	if derr != nil {
		return false, graphInvalidError(derr)
	}

	if _, aerr := s.m.ActiveRun(ctx, automation.ID, contactID); aerr == nil {

		return false, nil
	}

	if automation.TriggerFrequency == mailmodel.TriggerFrequencyOnce {
		seen, herr := s.m.HasAnyRun(ctx, automation.ID, contactID)
		if herr != nil {
			return false, herr
		}
		if seen {
			logger.Scene("mail").With("automation_id", automation.ID).With("contact_id", contactID).
				Info("流程配置为「只跑一次」，该联系人已有实例，本次触发跳过")
			return false, nil
		}
	}

	now := time.Now()
	entry := def.Entry
	e := &mailmodel.MailAutomationRunEntity{
		AutomationID:      automation.ID,
		AutomationVersion: automation.Version,
		ContactID:         contactID,
		Status:            mailmodel.RunStatusRunning,
		StartedAt:         &now,
	}
	if entry != "" {
		e.CurrentNode = &entry
	}
	if ev := strings.TrimSpace(triggerEvent); ev != "" {
		e.TriggerEvent = &ev
	}
	if cerr := s.m.CreateRun(ctx, e); cerr != nil {

		return false, nil
	}
	if qerr := enqueueAutomationRun(e.ID, time.Time{}); qerr != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		fallbackAt := time.Now()
		rerr := s.m.UpdateRunFields(cleanupCtx, e.ID, map[string]any{
			"status":      mailmodel.RunStatusWaiting,
			"next_run_at": fallbackAt,
			"update_time": fallbackAt,
		})
		entry := logger.Scene("mail").With("automation_id", automation.ID).With("run_id", e.ID)
		if rerr != nil {
			entry = entry.With("rollback_err", rerr)
		}
		entry.Error(qerr, "自动化实例即时入队失败，已尝试回退为 waiting")
		return false, qerr
	}
	return true, nil
}

func (s *Service) StartRunsByTrigger(ctx context.Context, triggerType string, contactID uint64, extra map[string]any) (started int, err error) {
	autos, lerr := s.activeAutomationsFor(ctx, triggerType, extra)
	if lerr != nil {
		return 0, lerr
	}
	ok, serr := s.startRunsWithAutomations(ctx, autos, []uint64{contactID}, triggerType)
	return ok, serr
}

func (s *Service) activeAutomations(ctx context.Context) []*mailmodel.MailAutomationEntity {
	list, err := s.m.ListActiveAutomations(ctx)
	if err != nil {
		logger.Scene("mail").Error(err, "读取启用中的自动化流程失败，本次不触发（业务动作本身不受影响）")
		return nil
	}
	return list
}

func (s *Service) activeAutomationsFor(ctx context.Context, triggerType string, extra map[string]any) ([]*mailmodel.MailAutomationEntity, error) {
	list, err := s.m.ListActiveAutomations(ctx)
	if err != nil {
		return nil, err
	}
	return automationsForTrigger(list, triggerType, extra), nil
}

func automationsForTrigger(list []*mailmodel.MailAutomationEntity, triggerType string, extra map[string]any) []*mailmodel.MailAutomationEntity {
	out := make([]*mailmodel.MailAutomationEntity, 0, len(list))
	for _, a := range list {
		if a == nil || a.TriggerType != triggerType {
			continue
		}
		if !triggerParamsMatch(a.TriggerParams, extra) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func hasTriggerType(list []*mailmodel.MailAutomationEntity, triggerType string) bool {
	for _, a := range list {
		if a != nil && a.TriggerType == triggerType {
			return true
		}
	}
	return false
}

func (s *Service) startRunsWithAutomations(ctx context.Context, autos []*mailmodel.MailAutomationEntity,
	contactIDs []uint64, triggerEvent string) (started int, err error) {
	if len(autos) == 0 || len(contactIDs) == 0 {
		return 0, nil
	}
	seen := make(map[uint64]bool, len(contactIDs))
	var firstErr error
	for _, contactID := range contactIDs {
		if contactID == 0 || seen[contactID] {
			continue
		}
		seen[contactID] = true
		if ctx.Err() != nil {
			break
		}
		for _, a := range autos {
			ok, serr := s.startRunWithAutomation(ctx, a, contactID, triggerEvent)
			if serr != nil {

				if firstErr == nil {
					firstErr = serr
				}
				continue
			}
			if ok {
				started++
			}
		}
	}
	return started, firstErr
}

func (s *Service) StartRunsByTriggerBatch(ctx context.Context, triggerType string, contactIDs []uint64, extra map[string]any) (started int, err error) {
	autos, lerr := s.activeAutomationsFor(ctx, triggerType, extra)
	if lerr != nil {
		return 0, lerr
	}
	return s.startRunsWithAutomations(ctx, autos, contactIDs, triggerType)
}

func (s *Service) OnContactCreated(ctx context.Context, contactID uint64) {
	s.fireTrigger(ctx, mailmodel.TriggerContactCreated, contactID, nil)
}

func (s *Service) OnContactsCreated(ctx context.Context, contactIDs []uint64) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("mail").With("component", "automation_triggers").Error(fmt.Errorf("panic recovered: %v", r), "自动化触发异常已隔离")
		}
	}()
	if _, err := s.StartRunsByTriggerBatch(ctx, mailmodel.TriggerContactCreated, contactIDs, nil); err != nil {
		logger.Scene("mail").With("trigger", mailmodel.TriggerContactCreated).Error(err, "批量触发联系人创建自动化失败")
	}
}

// OnContactUnsubscribed 在联系人全部退订时触发自动化（contact_unsubscribed）。
func (s *Service) OnContactUnsubscribed(ctx context.Context, contactID uint64) {
	if contactID > 0 {
		s.fireTrigger(ctx, mailmodel.TriggerContactUnsubscribed, contactID, nil)
	}
}

// OnSegmentJoined 在联系人加入某分群时触发自动化（segment_joined）。
func (s *Service) OnSegmentJoined(ctx context.Context, segmentID, contactID uint64) {
	if contactID > 0 {
		s.fireTrigger(ctx, mailmodel.TriggerSegmentJoined, contactID, map[string]any{"segment_id": segmentID})
	}
}

func (s *Service) OnContactSubscribed(ctx context.Context, contactID uint64) {
	s.fireTrigger(ctx, mailmodel.TriggerContactSubscribed, contactID, nil)
}

func (s *Service) OnTagsAdded(ctx context.Context, contactID uint64, tags []string) {
	for _, tag := range tags {
		s.fireTrigger(ctx, mailmodel.TriggerTagAdded, contactID, map[string]any{"tag": tag})
	}
}

func (s *Service) OnTagsAddedBatch(ctx context.Context, tag string, contactIDs []uint64) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("mail").With("component", "automation_triggers").Error(fmt.Errorf("panic recovered: %v", r), "自动化触发异常已隔离")
		}
	}()
	if _, err := s.StartRunsByTriggerBatch(ctx, mailmodel.TriggerTagAdded, contactIDs, map[string]any{"tag": tag}); err != nil {
		logger.Scene("mail").With("trigger", mailmodel.TriggerTagAdded).With("tag", tag).Error(err, "批量触发标签添加自动化失败")
	}
}

func (s *Service) OnEmailOpened(ctx context.Context, contactID uint64) {
	if contactID > 0 {
		s.fireTrigger(ctx, mailmodel.TriggerEmailOpened, contactID, nil)
	}
}

// OnEmailReplied 在接入入站回复解析后调用（当前投递商不提供回复事件，本函数暂无生产调用方）。
// 本期已按计划书移除 exit_on_reply：回信退出不再是可选项，以下仅保留显式停止能力。
func (s *Service) OnEmailReplied(ctx context.Context, contactID uint64) {
	if contactID == 0 {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("mail").With("component", "automation_triggers").Error(fmt.Errorf("panic recovered: %v", r), "自动化触发异常已隔离")
		}
	}()
	if err := s.StopRunsOnReply(ctx, contactID); err != nil {
		logger.Scene("mail").With("contact_id", contactID).
			Error(err, "回信退出：停止流程实例失败（不影响回信本身）")
	}
}

func (s *Service) StopRunsOnReply(ctx context.Context, contactID uint64) error {
	runs, err := s.m.ListActiveRunsOfContact(ctx, contactID)
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		return nil
	}
	now := time.Now()
	for _, run := range runs {
		if serr := s.m.UpdateRunFields(ctx, run.ID, map[string]any{
			"status":        mailmodel.RunStatusStopped,
			"error_message": mailenums.EncodeRunText(mailenums.RunKeyStoppedByReply, nil),
			"finished_at":   now,
			"update_time":   now,
			"next_run_at":   nil,
		}); serr != nil {
			return serr
		}
	}
	return nil
}

func (s *Service) OnEmailClicked(ctx context.Context, contactID uint64) {
	if contactID > 0 {
		s.fireTrigger(ctx, mailmodel.TriggerEmailClicked, contactID, nil)
	}
}

func (s *Service) fireTrigger(ctx context.Context, triggerType string, contactID uint64, extra map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("mail").With("component", "automation_triggers").Error(fmt.Errorf("panic recovered: %v", r), "自动化触发异常已隔离")
		}
	}()
	if _, err := s.StartRunsByTrigger(ctx, triggerType, contactID, extra); err != nil {
		logger.Scene("mail").With("trigger", triggerType).With("contact_id", contactID).Error(err, "触发自动化失败")
	}
}

// triggerParamsMatch 校验触发器参数：tag_added 比对标签，segment_joined 比对分群 id。
func triggerParamsMatch(params map[string]any, extra map[string]any) bool {
	if len(params) == 0 {
		return true
	}
	// segment_id 在 JSON 里可能是数字（jsonb 读出为 float64）或字符串，事件侧是 uint64：
	// 统一按数值比对，否则数字型参数会跳过校验、字符串型参数永远不匹配。
	if wantSeg, ok := toUint64(params["segment_id"]); ok {
		var gotSeg uint64
		if extra != nil {
			gotSeg, _ = toUint64(extra["segment_id"])
		}
		return wantSeg == gotSeg
	}
	wantTag := strings.TrimSpace(toString(params["tag"]))
	if wantTag == "" {
		return true
	}
	gotTag := ""
	if extra != nil {
		gotTag = strings.TrimSpace(toString(extra["tag"]))
	}
	return wantTag == gotTag
}

const TaskMailAutomationRun = "mail:automation_run"

type AutomationRunPayload struct {
	RunID uint64 `json:"run_id"`
}

var automationRunTask = queue.NewTask(TaskMailAutomationRun, queue.WithQueue("default"), queue.WithMaxRetry(3))

func enqueueAutomationRun(runID uint64, at time.Time) error {
	if !queue.IsInited() || runID == 0 {
		return nil
	}
	p := AutomationRunPayload{RunID: runID}
	if at.IsZero() {
		return automationRunTask.Enqueue(p)
	}
	return automationRunTask.EnqueueAt(at, p)
}

// RegisterAutomationTaskHandler 登记自动化推进处理器，复用本服务实例。
func (s *Service) RegisterAutomationTaskHandler() {
	queue.Register(TaskMailAutomationRun, s.handleAutomationRun)
}

func (s *Service) handleAutomationRun(ctx context.Context, raw []byte) error {
	var p AutomationRunPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if p.RunID == 0 {
		return errors.New("推进任务载荷缺少 run_id")
	}
	return s.RunAutomation(ctx, p.RunID)
}

// NewAutomationDraft 交出新建自动化的初始事实（草稿、手工触发、单入口节点）。
func (s *Service) NewAutomationDraft() *maildto.AutomationItem {
	return &maildto.AutomationItem{
		TriggerType: mailmodel.TriggerManual,
		Status:      mailmodel.AutomationStatusDraft,
		Nodes: []maildto.AutomationNodeItem{
			{Key: AutomationDraftEntryKey, Type: "trigger", Out: map[string]string{}},
		},
	}
}

// AutomationStructureEditable 判断该状态的自动化还能否改结构（运行中不可改）。
func (s *Service) AutomationStructureEditable(status string) bool {
	return status != mailmodel.AutomationStatusActive
}

// AutomationFrequencyFacts 判定触发频率落在「每次」还是「仅一次」。
func (s *Service) AutomationFrequencyFacts(freq string) (everyTime, once bool) {
	once = freq == mailmodel.TriggerFrequencyOnce
	return !once, once
}
