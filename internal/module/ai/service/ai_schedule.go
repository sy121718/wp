package aiservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web/safepath"
)

var scheduleZone = time.FixedZone("UTC+8", 8*3600)

func nextSchedule(clock, frequency string, weekday int, now time.Time) (time.Time, error) {
	t, err := time.Parse("15:04", clock)
	if err != nil || t.Format("15:04") != clock || (frequency != "daily" && frequency != "workdays" && frequency != "weekly") || (frequency == "weekly" && (weekday < 1 || weekday > 7)) {
		return time.Time{}, ErrInvalidParam
	}
	local := now.In(scheduleZone)
	next := time.Date(local.Year(), local.Month(), local.Day(), t.Hour(), t.Minute(), 0, 0, scheduleZone)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	for {
		day := (int(next.Weekday())+6)%7 + 1
		if frequency == "daily" || frequency == "workdays" && day <= 5 || frequency == "weekly" && day == weekday {
			return next.UTC(), nil
		}
		next = next.AddDate(0, 0, 1)
	}
}

func scheduleFromInput(k aimodel.MemoryScope, req *aidto.ScheduleWriteReq, provider, model string, now time.Time) (*aimodel.Schedule, error) {
	goal := strings.TrimSpace(req.Goal)
	if goal == "" || len([]rune(goal)) > 2000 || RedactSensitiveText(goal) != goal || provider == "" || model == "" ||
		(req.Workflow != "" && req.Workflow != "operations" && req.Workflow != "seo" && req.Workflow != "proactive") ||
		req.Workflow == "proactive" && (k.ProjectID == "" || req.Frequency == "page_live" || req.Expert != "" && req.Expert != "none") {
		return nil, ErrInvalidParam
	}
	day := req.Weekday
	if req.Frequency != "weekly" {
		day = 1
	}
	workflow := req.Workflow
	next := now.UTC()
	if req.Frequency == "page_live" {
		if k.ProjectID == "" || k.SiteID == "" {
			return nil, ErrInvalidParam
		}
		workflow = "seo"
	} else {
		var err error
		next, err = nextSchedule(strings.TrimSpace(req.Clock), req.Frequency, day, now)
		if err != nil {
			return nil, err
		}
	}
	r := &aimodel.Schedule{ID: req.ID, MemoryScope: k, Goal: goal, ProviderKey: provider, ModelID: model,
		Frequency: req.Frequency, Weekday: day, Workflow: workflow, Enabled: true, NextRun: next, EventAfter: now.UTC(), LastState: "scheduled", Version: req.Version}
	if req.ID == "" {
		r.ID = uuid.NewString()
		r.Version = 1
	}
	return r, nil
}

// CreateDailySchedule 从已核验当前会话范围和模型的工具创建只读计划。
func (s *Service) CreateDailySchedule(ctx context.Context, uid int64, projectID, siteID, clock, goal, provider, model string) (string, error) {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return "", err
	}
	row, err := scheduleFromInput(k, &aidto.ScheduleWriteReq{Frequency: "daily", Goal: goal, Clock: clock}, strings.TrimSpace(provider), strings.TrimSpace(model), time.Now())
	if err != nil {
		return "", err
	}
	return row.ID, s.saveSchedule(ctx, row, true, "")
}

// ListDailySchedules 列出同作用域下所有已启用的只读巡检。
func (s *Service) ListDailySchedules(ctx context.Context, uid int64, projectID, siteID string) ([]aimodel.Schedule, error) {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return nil, err
	}
	return s.m.ListSchedules(ctx, k)
}

// StopDailySchedule 按 ID 停用同作用域下的只读巡检。
func (s *Service) StopDailySchedule(ctx context.Context, uid int64, projectID, siteID, id string) error {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if _, err := uuid.Parse(id); err != nil {
		return ErrInvalidParam
	}
	n, err := s.m.StopSchedule(ctx, k, id)
	if err == nil && n == 0 {
		return ErrInvalidParam
	}
	return err
}

// DailyRunner 每次执行重新检查账号和 AI 权限，业务读取继续走本人代调及路由守卫。
type DailyRunner struct {
	Tasks    *TaskService
	Sessions *SessionService
	States   admincontract.AdminStatusReader
}

const scheduleTimeout = 4 * time.Minute

// 领取先推进已到期的时点。手动执行保留未来的排期；运行标识隔离中断后的迟到回执。
func (s *TaskService) claimScheduleTx(tx *gorm.DB, item *aimodel.Schedule, now time.Time) error {
	if !item.Enabled {
		return errManagerConflict
	}
	if item.Frequency == "page_live" {
		item.NextRun = now.Add(time.Minute)
		run := uuid.NewString()
		item.RunID = &run
		return managerWriteResult(s.model.ReservePageCheckTx(tx, item, now))
	}
	if !item.NextRun.After(now) {
		next, err := nextSchedule(item.NextRun.In(scheduleZone).Format("15:04"), item.Frequency, item.Weekday, now)
		if err != nil {
			return err
		}
		item.NextRun = next
	}
	run := uuid.NewString()
	item.RunID = &run
	item.LastState = TaskStatusRunning
	return managerWriteResult(s.model.AdvanceScheduleTx(tx, item, now))
}

func (r DailyRunner) Control(ctx context.Context, uid int64, req *aidto.ScheduleActionReq) error {
	if r.Tasks == nil || r.Tasks.assistant == nil {
		return ErrSessionChatUnavailable
	}
	k, err := r.Tasks.assistant.writableScope(ctx, uid, req.ManagerRecord, false)
	if err != nil {
		return err
	}
	if req.Action == "delete" {
		return managerWriteResult(r.Tasks.assistant.m.DeleteSchedule(ctx, k, req.ID, req.Version))
	}
	var item *aimodel.Schedule
	_, err = database.WithTx(ctx, r.Tasks.model.DB(), func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, func() error {
			var err error
			item, err = r.Tasks.model.LockScheduleTx(tx, k, req.ID, req.Version)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errManagerConflict
			}
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			switch req.Action {
			case "run":
				return r.Tasks.claimScheduleTx(tx, item, now)
			case "pause", "resume":
				if req.Action == "resume" {
					if err := r.Tasks.assistant.validateScheduleExpertTx(tx, item); err != nil {
						return err
					}
				}
				next := item.NextRun
				if req.Action == "resume" && item.Frequency == "page_live" {
					item.EventAfter, item.EventCursor, item.LastState = now, 0, "scheduled"
					next = now
				} else if req.Action == "resume" {
					next, err = nextSchedule(item.NextRun.In(scheduleZone).Format("15:04"), item.Frequency, item.Weekday, now)
					if err != nil {
						return err
					}
				}
				return managerWriteResult(r.Tasks.model.SetScheduleEnabledTx(tx, item, req.Action == "resume", next))
			default:
				return ErrInvalidParam
			}
		}()
	})
	if err != nil || req.Action != "run" {
		return err
	}
	return r.execute(ctx, item, true)
}

func (r DailyRunner) Run(ctx context.Context) error {
	now := time.Now().UTC()
	if err := r.Tasks.model.RecoverStaleSchedules(ctx, now.Add(-2*scheduleTimeout), now, "interrupted"); err != nil {
		return err
	}
	var item *aimodel.Schedule
	_, err := database.WithTx(ctx, r.Tasks.model.DB(), func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, func() error {
			var err error
			item, err = r.Tasks.model.DueScheduleTx(tx, now)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				item = nil
				return nil
			}
			if err != nil {
				return err
			}
			return r.Tasks.claimScheduleTx(tx, item, now)
		}()
	})
	if err != nil || item == nil {
		return err
	}
	return r.execute(ctx, item, false)
}

func (r DailyRunner) execute(ctx context.Context, item *aimodel.Schedule, manual bool) (runErr error) {
	ctx, cancelRun := context.WithTimeout(ctx, scheduleTimeout)
	defer cancelRun()
	state := TaskStatusFailed
	var turn taskTurn
	var brief *proactiveBrief
	summary := "daily_failed"
	var commits []aicontract.PageCommit
	idle := false
	defer func() {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if manual && state == "denied" && runErr == nil {
			runErr = enums.AuthError(enums.ErrPermissionDenied)
		}
		_, joinErr := database.WithTx(end, r.Tasks.model.DB(), func(tx *gorm.DB) (struct{}, error) {
			return struct{}{}, func() error {
				if idle {
					return managerWriteResult(r.Tasks.model.FinishIdleCheckTx(tx, item))
				}
				var taskID *string
				if state == "idle" {
					taskID = item.LastTask
				}
				if turn.ID != "" {
					taskID = &turn.ID
					ent, err := r.Tasks.model.GetForUpdateTx(tx, turn.ID)
					if err != nil {
						return err
					}
					switch {
					case ent.ActiveRunID != turn.Run:
						state = "interrupted"
					case ent.Status != TaskStatusRunning:
						state = ent.Status
					default:
						if err := r.Tasks.markTurnOutcomeTx(context.WithValue(end, turnKey{}, turn), tx, ent, item.OwnerID, state, summary); err != nil {
							return err
						}
						state = ent.Status
						if state == TaskStatusCompleted && brief != nil {
							if err := brief.attachReportTx(tx, ent); err != nil {
								return err
							}
						}
					}
				}
				// 处理结果和事件游标一起提交。失败、中断和失权不推进，也不自动重复扣费。
				if state == TaskStatusCompleted && len(commits) > 0 {
					last := commits[len(commits)-1]
					item.EventAfter, item.EventCursor = last.CompletedAt, last.ID
				}
				return managerWriteResult(r.Tasks.model.FinishScheduleTx(tx, item, state, taskID, time.Now().UTC()))
			}()
		})
		runErr = errors.Join(runErr, joinErr)
	}()
	uid := item.OwnerID
	if uid <= 0 || r.States == nil || r.Tasks.assistant == nil {
		state = "denied"
		return nil
	}
	if id := actor.From(ctx).ID; id != 0 && id != uid {
		state = "denied"
		return nil
	}
	ctx = actor.WithActor(ctx, actor.Actor{ID: uid})
	active, err := r.States.AdminActive(ctx, uint64(uid))
	if err != nil {
		return err
	}
	if !active {
		state = "denied"
		return nil
	}
	scope, err := r.Tasks.assistant.workbenchScope(ctx, uid, item.ProjectID, item.SiteID, false)
	if err != nil {
		if code, ok := facing.StatusOf(err); ok && (code == http.StatusForbidden || code == http.StatusNotFound) {
			state = "denied"
			return nil
		}
		return err
	}
	if item.Workflow == "proactive" && (item.ExpertRef != "" || item.Frequency == "page_live" || scope.project == "") {
		return ErrInvalidParam
	}
	var roleAdvice string
	if item.ExpertRef != "" {
		profiles, err := r.Tasks.assistant.expertProfiles(ctx, uid, scope)
		if err != nil {
			return err
		}
		p, err := channelExpert(profiles, item.ExpertRef, "")
		if err != nil {
			state = "expert_invalid"
			if manual {
				return err
			}
			return nil
		}
		// 仅约束本次只读报告的表达；不写入任务目标，不额外执行技能、调用模型或扩大数据范围。
		roleAdvice = "请从以下专业视角解读本次只读巡检证据，严格遵守巡检指定的格式和范围。\n" + specialistInstruction(p.Base) + "\n" + personalRoleAdvice(p)
	}
	var evidence string
	var trigger []byte
	if item.Frequency == "page_live" {
		if !scope.ReadPages || scope.site == "" || scope.project == "" {
			state = "denied"
			return nil
		}
		source := r.Tasks.assistant.pages.PageEvents
		if source == nil {
			return ErrSessionChatUnavailable
		}
		commits, err = source.PageCommits(ctx, scope.project, scope.site, item.EventAfter, item.EventCursor)
		if err != nil {
			return err
		}
		if len(commits) == 0 {
			idle = true
			return nil
		}
		ids := make([]int64, 0, len(commits))
		var paths []string
		for _, c := range commits {
			ids = append(ids, c.ID)
			if safepath.IsSameOriginPath(c.Path) && !strings.ContainsAny(c.Path, "?#") {
				paths = append(paths, fmt.Sprintf("%.240s", c.Path))
			}
		}
		trigger, err = json.Marshal(struct {
			ReceiptIDs []int64 `json:"receiptIds"`
			ScheduleID string  `json:"scheduleId"`
		}{ids, item.ID})
		if err != nil {
			return err
		}
		evidence = fmt.Sprintf("本轮由本站 %d 条已提交的页面发布回执触发。以下是回执中的曾发布路径，不代表仍在线。只给出 SEO 回查建议与验证方法，不声称已抓取页面。\n", len(ids)) + WrapUntrustedData("publication_paths", strings.Join(paths, "\n"))
		item.LastState = TaskStatusRunning
	}
	if item.ProviderKey == "" || item.ModelID == "" || r.Sessions == nil {
		return ErrSessionChatUnavailable
	}
	if _, _, err = r.Tasks.assistant.ResolveWorkbenchModel(ctx, item.ProviderKey, item.ModelID); err != nil {
		return err
	}
	ctx = WithWorkbenchAccess(ctx, scope.WorkbenchAccess)
	taskReq := &aidto.TaskCreateReq{Goal: item.Goal, ProjectID: item.ProjectID, SiteID: item.SiteID, SourceEntry: "daily"}
	budget := DefaultTaskBudgetConfig()
	if item.Workflow == "proactive" {
		brief, err = r.proactiveTask(ctx, operationScope(uid, scope), taskReq, &budget)
		if err != nil {
			return err
		}
		if brief == nil {
			state = "idle"
			return nil
		}
	}
	// 任务创建、激活和巡检关联共同提交。供应商请求在两个短事务之间执行。
	turn, err = database.WithTx(ctx, r.Tasks.model.DB(), func(tx *gorm.DB) (taskTurn, error) {
		task, err := r.Tasks.createTaskTx(tx, uid, taskReq, budget)
		if err != nil {
			return taskTurn{}, err
		}
		if len(trigger) > 0 {
			if _, err = r.Tasks.model.AppendEventTx(tx, task.ID, "page_publication_trigger", "", task.PlanVersion, string(trigger), ""); err != nil {
				return taskTurn{}, err
			}
		}
		claimed, err := r.Tasks.beginTurnTx(tx, uid, task.ID, 0)
		if err != nil {
			return taskTurn{}, err
		}
		if err = managerWriteResult(r.Tasks.model.AttachScheduleTaskTx(tx, item, task.ID)); err != nil {
			return taskTurn{}, err
		}
		return claimed, nil
	})
	if err != nil {
		return err
	}
	// 复用任务停止入口，用户在报告页取消时也及时中止模型调用。
	r.Tasks.active.Store(turn.Run, cancelRun)
	defer r.Tasks.active.Delete(turn.Run)
	if item.Workflow == "operations" && scope.project != "" {
		if tools, ok := r.Sessions.tools.(*OpenAPIToolProvider); ok && tools.getAssistant() != nil {
			scan, e := tools.suggestOperations(ctx, operationScope(uid, scope))
			if e != nil {
				return e
			}
			evidence += scan
		}
	}
	runCtx := WithOverview(context.WithValue(ctx, turnKey{}, turn), uid, item.ProjectID, item.SiteID)
	if brief != nil {
		if err := r.runProactive(runCtx, item, turn.ID, brief); err != nil {
			return err
		}
		summary, state = proactiveGoal, TaskStatusCompleted
		return nil
	}
	input := fmt.Sprintf("只读巡检。北京时间 %s。限定 projectId=%q siteId=%q。查不到请说明缺失，不做写入。\n%s", time.Now().In(scheduleZone).Format("2006-01-02 15:04"), item.ProjectID, item.SiteID, item.Goal)
	// 经营报告使用工作台相同的流式供应商链路，外层巡检截止时间仍是总上限。
	var emit func(StreamEvent)
	var maxOutput int64
	if scope.project == "" {
		input += "\n当前为个人只读巡检。请仅使用用户提供的内容、已授权的个人技能和个人或平台资料，不得自行选择工程，不得编造指标或业务变更。"
	}
	if item.Workflow == "operations" && scope.project != "" {
		// 推理与正文共用输出额度。模型目录仍然是硬上限；不指定推理参数，避免兼容重试。
		maxOutput = 8192
		input += "\n经营日报控制在400字以内，不展开思考过程。只列最重要的至多三项异常，合并同一原因的信号。每项写一组关键对照数字、一个可人工执行的建议及复查条件。无证据不推断、不重复列全表。经营行动以 signals 的完整 UTC 七日为准，其他日期范围仅作背景。lowStock 表示预留占满，不能写成低库存。订单、成交、流量变化不能直接归为同一原因，处理后须等次日起七个完整 UTC 日结束再复查。"
		emit = func(StreamEvent) {}
	}
	input += "\n" + evidenceLimits
	if directCopyRequested(item.Goal) {
		input += directCopy
	}
	res, err := r.Sessions.SendMessageStream(runCtx, aidto.SendMessageReq{Scheduled: true, SessionKey: "wb-task:" + turn.ID, UserID: uid, ProviderKey: item.ProviderKey, Model: item.ModelID, Input: input, UserText: item.Goal, TurnAdvice: roleAdvice + evidence, Workflow: item.Workflow, MaxOutputTokens: maxOutput, ExecutionMode: ExecModeReadOnly}, emit)
	if err != nil {
		return err
	}
	summary = res.AssistantEvent.Content
	state = TaskStatusCompleted
	return nil
}
