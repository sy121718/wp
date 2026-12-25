package aiservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
)

var scheduleZone = time.FixedZone("UTC+8", 8*3600)

func nextDaily(clock string, now time.Time) (time.Time, error) {
	t, e := time.Parse("15:04", clock)
	if e != nil {
		return time.Time{}, ErrInvalidParam
	}
	local := now.In(scheduleZone)
	next := time.Date(local.Year(), local.Month(), local.Day(), t.Hour(), t.Minute(), 0, 0, scheduleZone)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.UTC(), nil
}

// CreateDailySchedule 在当前用户+工程+站点作用域下创建一条每日只读计划（UTC+8 HH:MM）。
func (s *Service) CreateDailySchedule(ctx context.Context, uid int64, projectID, siteID, clock, goal, provider, model string) (string, error) {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return "", err
	}
	goal = strings.TrimSpace(goal)
	next, e := nextDaily(strings.TrimSpace(clock), time.Now())
	if e != nil || goal == "" || len([]rune(goal)) > 2000 || RedactSensitiveText(goal) != goal {
		return "", ErrInvalidParam
	}
	r := &aimodel.Schedule{
		ID:          uuid.NewString(),
		MemoryScope: k,
		Goal:        goal,
		ProviderKey: strings.TrimSpace(provider),
		ModelID:     strings.TrimSpace(model),
		Enabled:     true,
		NextRun:     next,
		LastState:   "scheduled",
	}
	return r.ID, s.m.CreateSchedule(ctx, r)
}

// ListDailySchedules 列出同作用域下的每日只读计划。
func (s *Service) ListDailySchedules(ctx context.Context, uid int64, projectID, siteID string) ([]aimodel.Schedule, error) {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return nil, err
	}
	return s.m.ListSchedules(ctx, k)
}

// StopDailySchedule 按 ID 停用同作用域下的每日只读计划。
func (s *Service) StopDailySchedule(ctx context.Context, uid int64, projectID, siteID, id string) error {
	k, err := normalizeMemoryScope(uid, projectID, siteID)
	if err != nil {
		return err
	}
	return s.stopDaily(ctx, k, strings.TrimSpace(id))
}

// DailyRunner 每次执行重新检查账号和 AI 权限，业务读取继续走本人代调及路由守卫。
type DailyRunner struct {
	Tasks     *TaskService
	Sessions  *SessionService
	Directory admincontract.AuthzContextService
	States    admincontract.AdminStatusReader
}

func (r DailyRunner) allowed(ctx context.Context, uid uint64) bool {
	if r.Directory == nil || r.States == nil {
		return false
	}
	active, e := r.States.AdminActive(ctx, uid)
	if e != nil || !active {
		return false
	}
	super, e := r.Directory.IsSuperAdmin(ctx, uid)
	if e != nil {
		return false
	}
	if super {
		return true
	}
	roles, e := r.Directory.GetRoleCodesByUserID(ctx, uid)
	if e != nil || len(roles) == 0 {
		return false
	}
	codes, e := r.Directory.EffectivePermissionCodes(ctx, uid)
	return e == nil && slices.Contains(codes, "ai:chat")
}

// claim 先推进到下一自然日再调用模型，进程退出后不重复扣费或补跑多天。
func (s *TaskService) claimDailyTx(tx *gorm.DB, now time.Time) (*aimodel.Schedule, error) {
	item, err := s.model.DueScheduleTx(tx, now)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.NextRun, err = nextDaily(item.NextRun.In(scheduleZone).Format("15:04"), now)
	if err != nil {
		return nil, err
	}
	return item, s.model.AdvanceScheduleTx(tx, item.ID, item.NextRun, TaskStatusRunning)
}
func (r DailyRunner) Run(ctx context.Context) error {
	var item *aimodel.Schedule
	e := r.Tasks.model.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		item, err = r.Tasks.claimDailyTx(tx, time.Now())
		return err
	})
	if e != nil || item == nil {
		return e
	}
	state := TaskStatusFailed
	var id *string
	defer func() {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = r.Tasks.model.FinishSchedule(end, item, state, id)
	}()
	uid := item.OwnerID
	if !r.allowed(ctx, uint64(uid)) {
		state = "denied"
		return nil
	}
	task, e := r.Tasks.Create(ctx, uid, &aidto.TaskCreateReq{Goal: item.Goal, ProjectID: item.ProjectID, SiteID: item.SiteID, SourceEntry: "daily"})
	if e != nil {
		return e
	}
	id = &task.ID
	turn, e := r.Tasks.BeginTurn(ctx, uid, task.ID, 0)
	if e != nil {
		return e
	}
	turn = WithOverview(turn, uid, item.ProjectID, item.SiteID)
	input := fmt.Sprintf("只读日报。当前 UTC 日期 %s。限定 projectId=%q siteId=%q。查不到请说明缺失，不做写入。\n%s", time.Now().UTC().Format("2006-01-02"), item.ProjectID, item.SiteID, item.Goal)
	res, err := r.Sessions.SendMessage(turn, aidto.SendMessageReq{SessionKey: "wb-task:" + task.ID, UserID: uid, ProviderKey: item.ProviderKey, Model: item.ModelID, Input: input, UserText: item.Goal, ExecutionMode: ExecModeReadOnly})
	end, cancel := context.WithTimeout(context.WithoutCancel(turn), 5*time.Second)
	defer cancel()
	if err != nil {
		_ = r.Tasks.MarkTurnOutcome(end, uid, task.ID, state, "daily_failed")
		return err
	}
	if err = r.Tasks.MarkTurnOutcome(end, uid, task.ID, TaskStatusCompleted, res.AssistantEvent.Content); err != nil {
		return err
	}
	state = TaskStatusCompleted
	return nil
}

func (s *Service) stopDaily(ctx context.Context, k aimodel.MemoryScope, goal string) error {

	if _, e := uuid.Parse(goal); e != nil {
		return ErrInvalidParam
	}
	n, e := s.m.StopSchedule(ctx, k, goal)
	if e == nil && n == 0 {
		return ErrInvalidParam
	}
	return e

}
