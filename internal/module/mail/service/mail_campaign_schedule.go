package mailservice

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/sitetz"
)

// StartOrScheduleCampaign 按 scheduleAt 决定：空则立即启动，非空则按站点时区解析后定时；
// 时区解析失败返回参数错误。控制器只把表单值交进来，业务分支在这里。
func (s *Service) StartOrScheduleCampaign(ctx context.Context, campaignID uint64, scheduleAt string) error {
	if strings.TrimSpace(scheduleAt) == "" {
		_, err := s.StartCampaign(ctx, &maildto.StartCampaignReq{CampaignID: campaignID})
		return err
	}
	at, perr := time.ParseInLocation("2006-01-02T15:04", strings.TrimSpace(scheduleAt), sitetz.Location())
	if perr != nil {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	return s.ScheduleCampaign(ctx, campaignID, at)
}

// ScheduleCampaign 把草稿活动排到指定时刻发送（scheduled 状态）。
func (s *Service) ScheduleCampaign(ctx context.Context, campaignID uint64, at time.Time) error {
	if campaignID == 0 || at.IsZero() {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	c, err := s.m.GetCampaign(ctx, campaignID)
	if err != nil {
		return mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	if c.Status != mailmodel.CampaignStatusDraft && c.Status != mailmodel.CampaignStatusFailed {
		return mailenums.Err(mailenums.ErrCampaignNotDraft)
	}
	return s.m.UpdateCampaignFields(ctx, campaignID, map[string]any{
		"status":       mailmodel.CampaignStatusScheduled,
		"scheduled_at": at,
		"update_time":  time.Now(),
	})
}

// CancelSchedule 把定时活动退回草稿（只允许 scheduled → draft）。
func (s *Service) CancelSchedule(ctx context.Context, campaignID uint64) error {
	if campaignID == 0 {
		return mailenums.Err(mailenums.ErrInvalidParam)
	}
	c, err := s.m.GetCampaign(ctx, campaignID)
	if err != nil {
		return mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	if c.Status != mailmodel.CampaignStatusScheduled {
		return mailenums.Err(mailenums.ErrCampaignNotDraft)
	}
	return s.m.UpdateCampaignFields(ctx, campaignID, map[string]any{
		"status": mailmodel.CampaignStatusDraft, "scheduled_at": nil, "update_time": time.Now(),
	})
}

// LaunchScheduledCampaigns 扫描到点的定时活动，用原子抢占转为 sending 并入队展开。
// 同一活动被多个实例同时扫到也只有一个能抢到（UPDATE ... WHERE status='scheduled' RETURNING）。
func (s *Service) LaunchScheduledCampaigns(ctx context.Context, now time.Time, limit int) (launched int, err error) {
	if limit <= 0 {
		limit = 20
	}
	ids, err := s.m.ClaimScheduledCampaigns(ctx, now, limit)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		// 定时到点重新校验：模板可渲染、目标人数 > 0、账号可用。
		if rerr := s.revalidateAndStart(ctx, id); rerr != nil {
			logger.Scene("mail").With("campaign_id", id).Error(rerr, "定时活动到点校验失败，已置为失败")
			_ = s.m.UpdateCampaignFields(ctx, id, map[string]any{
				"status": mailmodel.CampaignStatusFailed, "update_time": time.Now(),
			})
			continue
		}
		launched++
	}
	return launched, nil
}

// revalidateAndStart 在活动已抢占为 sending 后重新核对并入队展开。
func (s *Service) revalidateAndStart(ctx context.Context, campaignID uint64) error {
	c, err := s.m.GetCampaign(ctx, campaignID)
	if err != nil {
		return err
	}
	tpl, terr := s.m.GetTemplateByID(ctx, c.TemplateID)
	if terr != nil {
		return mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	baseVars := map[string]any{}
	for k, v := range c.Variables {
		baseVars[k] = v
	}
	campHTML, campText := bodyOf(tpl)
	if _, _, _, rerr := RenderTemplate(tpl.Subject, campHTML, campText, withSampleVars(baseVars)); rerr != nil {
		return rerr
	}
	cond, cerr := s.campaignAudienceCondition(ctx, c)
	if cerr != nil {
		return cerr
	}
	total, err := s.m.CountContactsByCondition(ctx, cond.SQL, cond.Args, true)
	if err != nil {
		return err
	}
	if total == 0 {
		return mailenums.Err(mailenums.ErrCampaignNoRecipient)
	}
	// 定时活动与立即启动必须走同一条快照链路：不落快照，展开阶段读到空列表会直接把活动标 sent。
	if err = s.snapshotAudience(ctx, campaignID, cond); err != nil {
		return err
	}
	if err = s.m.UpdateCampaignFields(ctx, campaignID, map[string]any{
		"started_at": time.Now(), "total_count": total, "sent_count": 0, "failed_count": 0,
	}); err != nil {
		return err
	}
	phase := campaignPhaseFull
	if c.ABEnabled {
		phase = campaignPhaseTest
	}
	if qerr := enqueueCampaignDispatch(CampaignDispatchPayload{CampaignID: campaignID, AfterID: 0, Phase: phase}); qerr != nil {
		return qerr
	}
	return nil
}

const (
	mailScheduleTickInterval = time.Minute
	mailScheduleTickLimit    = 20
	mailScheduleTickTimeout  = 30 * time.Second
)

// StartMailScheduleScheduler 启动定时活动扫描；返回的 stop 取消循环并等待在途一轮结束。
func StartMailScheduleScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() {
		return func() {}
	}
	return startMailScheduleScheduler(ctx, svc, mailScheduleTickInterval)
}

// StartMailScheduleSchedulerWithInterval 与上同，显式指定间隔（测试与运维用）。
func StartMailScheduleSchedulerWithInterval(ctx context.Context, svc *Service, interval time.Duration) func() {
	return startMailScheduleScheduler(ctx, svc, interval)
}

func startMailScheduleScheduler(ctx context.Context, svc *Service, interval time.Duration) func() {
	if svc == nil {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if interval <= 0 {
		interval = mailScheduleTickInterval
	}
	loopCtx, cancelLoop := context.WithCancel(ctx)
	wait := lifecycle.PeriodicTask{
		Interval: interval,
		Timeout:  mailScheduleTickTimeout,
		Round: func(runCtx context.Context) {
			n, err := svc.LaunchScheduledCampaigns(runCtx, time.Now(), mailScheduleTickLimit)
			if err != nil {
				logger.Scene("mail").Error(err, "定时活动扫描失败（下一轮重试）")
				return
			}
			if n > 0 {
				logger.Scene("mail").With("launched", n).Info("定时活动到点，已入队展开")
			}
			// A/B 到点选胜者：等 ab_wait_hours 后按指标自动选（仅 ab_auto_winner）。
			if m, merr := svc.runABWinnerSweep(runCtx); merr != nil {
				logger.Scene("mail").Error(merr, "A/B 选胜者扫描失败（下一轮重试）")
			} else if m > 0 {
				logger.Scene("mail").With("selected", m).Info("A/B 已选定胜者")
			}
		},
		OnPanic: func(r any) {
			logger.Scene("mail").Error(fmt.Errorf("panic: %v", r),
				"定时活动扫描单轮 panic（已收敛，下一轮照常；不影响进程）")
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

// runABWinnerSweep 扫描到点的 A/B 活动并选胜者（ab_auto_winner 开启且在 ab_wait_hours 之后）。
func (s *Service) runABWinnerSweep(ctx context.Context) (int, error) {
	campaigns, _, err := s.m.ListCampaigns(ctx, mailmodel.CampaignListFilter{Status: mailmodel.CampaignStatusSending}, 0, 200)
	if err != nil {
		return 0, err
	}
	selected := 0
	now := time.Now()
	for _, c := range campaigns {
		if !c.ABEnabled || !c.ABAutoWinner || c.StartedAt == nil {
			continue
		}
		wait := time.Duration(c.ABWaitHours) * time.Hour
		if wait > 0 && now.Before(c.StartedAt.Add(wait)) {
			continue
		}
		variants, verr := s.m.ListVariants(ctx, c.ID)
		if verr != nil || len(variants) == 0 {
			continue
		}
		already := false
		for _, v := range variants {
			if v.IsWinner {
				already = true
			}
		}
		if already {
			continue
		}
		if _, serr := s.SelectABWinner(ctx, c.ID); serr == nil {
			selected++
		}
	}
	return selected, nil
}
