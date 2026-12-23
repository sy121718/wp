package imbotservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
	imbotcontract "go_wp/internal/module/imbot/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/clock"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/schedule"
	"go_wp/pkg/utils"
)

const reportMarkStatusTimeout = 5 * time.Second

func reportJobLockKey(projectID, jobID string) int64 {
	return schedule.AdvisoryKey("imbot:report:" + strings.TrimSpace(projectID) + ":" + strings.TrimSpace(jobID))
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func (s *Service) ListReportJobs(ctx context.Context, projectID string) ([]imbotdto.ReportJobResp, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, imbotenums.Err(imbotenums.ErrImProjReq)
	}
	if err := validateUUIDParam(projectID); err != nil {
		return nil, err
	}
	rows, err := s.reports.List(ctx, projectID)
	if err != nil {
		return nil, mapRLSErr(err)
	}
	bots, _ := s.bots.List(ctx)
	botMap := make(map[string]*imbotmodel.BotEntity, len(bots))
	for _, b := range bots {
		botMap[b.ID] = b
	}
	out := make([]imbotdto.ReportJobResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, toReportJobResp(r, botMap[r.BotID]))
	}
	return out, nil
}

func (s *Service) GetReportJob(ctx context.Context, projectID, id string) (*imbotdto.ReportJobResp, error) {
	projectID = strings.TrimSpace(projectID)
	id = strings.TrimSpace(id)
	if projectID == "" {
		return nil, imbotenums.Err(imbotenums.ErrImProjReq)
	}
	if err := validateUUIDParam(projectID); err != nil {
		return nil, err
	}
	if err := validateUUIDParam(id); err != nil {
		return nil, err
	}
	row, err := s.reports.Get(ctx, projectID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil, mapRLSErr(err)
	}
	bot, _ := s.bots.Get(ctx, row.BotID)
	resp := toReportJobResp(row, bot)
	return &resp, nil
}

func (s *Service) SaveReportJob(ctx context.Context, req *imbotdto.ReportJobFormReq) (*imbotdto.ReportJobResp, error) {
	if req == nil {
		return nil, imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if _, err := cronParser.Parse(req.CronExpr); err != nil {
		return nil, imbotenums.Err(imbotenums.ErrImCronBad)
	}
	bot, err := s.bots.Get(ctx, req.BotID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil, err
	}

	status := imbotenums.StatusEnabled
	if req.Status == imbotenums.StatusDisabled {
		status = imbotenums.StatusDisabled
	}
	metricsBytes, _ := json.Marshal(req.SelectedMetrics())
	aiSummary := req.WantAISummary()
	now := clock.Now(ctx)

	var saved *imbotmodel.ReportJobEntity
	err = s.reports.InProjectTx(ctx, req.ProjectID, func(tx *gorm.DB) error {
		if req.ID == "" {
			saved = &imbotmodel.ReportJobEntity{
				ID:          uuid.NewString(),
				ProjectID:   req.ProjectID,
				BotID:       bot.ID,
				Name:        req.Name,
				TargetType:  req.TargetType,
				TargetID:    req.TargetID,
				CronExpr:    req.CronExpr,
				MetricsJSON: metricsBytes,
				AISummary:   aiSummary,
				Status:      status,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			return s.reports.CreateTx(ctx, tx, saved)
		}

		cur, gerr := s.reports.GetTx(ctx, tx, req.ProjectID, req.ID)
		if gerr != nil {
			if errors.Is(gerr, gorm.ErrRecordNotFound) {
				return imbotenums.Err(imbotenums.ErrImNotFound)
			}
			return gerr
		}
		saved = &imbotmodel.ReportJobEntity{
			ID:          cur.ID,
			ProjectID:   cur.ProjectID,
			BotID:       bot.ID,
			Name:        req.Name,
			TargetType:  req.TargetType,
			TargetID:    req.TargetID,
			CronExpr:    req.CronExpr,
			MetricsJSON: metricsBytes,
			AISummary:   aiSummary,
			Status:      status,
			LastRunAt:   cur.LastRunAt,
			LastStatus:  cur.LastStatus,
			LastError:   cur.LastError,
			CreatedAt:   cur.CreatedAt,
			UpdatedAt:   now,
		}
		n, uerr := s.reports.UpdateTx(ctx, tx, saved)
		if uerr != nil {
			return uerr
		}
		if n == 0 {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil
	})
	if err != nil {
		return nil, mapRLSErr(err)
	}
	resp := toReportJobResp(saved, bot)
	return &resp, nil
}

func (s *Service) DeleteReportJob(ctx context.Context, projectID, id string) error {
	projectID = strings.TrimSpace(projectID)
	id = strings.TrimSpace(id)
	if projectID == "" {
		return imbotenums.Err(imbotenums.ErrImProjReq)
	}
	if err := validateUUIDParam(projectID); err != nil {
		return err
	}
	if err := validateUUIDParam(id); err != nil {
		return err
	}
	now := clock.Now(ctx)
	return mapRLSErr(s.reports.InProjectTx(ctx, projectID, func(tx *gorm.DB) error {
		n, err := s.reports.SoftDeleteTx(ctx, tx, projectID, id, now)
		if err != nil {
			return err
		}
		if n == 0 {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil
	}))
}

// RunReportJob 立即执行一次指定汇报任务并将数据推送到绑定 IM 目标。
func (s *Service) RunReportJob(ctx context.Context, projectID, id string) error {
	return s.runReportJob(ctx, projectID, id, false, clock.Now(ctx))
}

func (s *Service) runReportJob(ctx context.Context, projectID, id string, scheduled bool, tickNow time.Time) error {
	projectID = strings.TrimSpace(projectID)
	id = strings.TrimSpace(id)
	if projectID == "" {
		return imbotenums.Err(imbotenums.ErrImProjReq)
	}
	if err := validateUUIDParam(projectID); err != nil {
		return err
	}
	if err := validateUUIDParam(id); err != nil {
		return err
	}

	exec := func(runCtx context.Context) error {
		job, err := s.reports.Get(runCtx, projectID, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return imbotenums.Err(imbotenums.ErrImNotFound)
			}
			return mapRLSErr(err)
		}
		now := tickNow
		if now.IsZero() {
			now = clock.Now(runCtx)
		}
		// 定时任务拿锁后二次复核到期时间，防止多实例串行接力重复推送。
		if scheduled && !isReportDue(job, now) {
			return nil
		}

		day := now.UTC().AddDate(0, 0, -1).Format("2006-01-02")
		metrics := decodeMetrics(job.MetricsJSON)
		markdown := s.buildReportMarkdown(runCtx, job.ProjectID, job.Name, day, metrics, job.AISummary)

		sendErr := s.deliverMessage(runCtx, deliveryInput{
			ProjectID:  job.ProjectID,
			BotID:      job.BotID,
			JobID:      job.ID,
			BizType:    imbotenums.BizTypeReport,
			TargetType: job.TargetType,
			TargetID:   job.TargetID,
			Title:      fmt.Sprintf("%s（%s）", job.Name, day),
			Markdown:   markdown,
		})

		runStatus := imbotenums.DeliveryStatusOK
		errMsg := ""
		if sendErr != nil {
			runStatus = imbotenums.DeliveryStatusFailed
			errMsg = sendErr.Error()
		}
		// 脱离可能已超时/取消的 ctx 回写执行状态，并显式记录与上抛写库失败。
		markCtx, cancel := context.WithTimeout(context.WithoutCancel(runCtx), reportMarkStatusTimeout)
		defer cancel()
		markErr := s.reports.InProjectTx(markCtx, job.ProjectID, func(tx *gorm.DB) error {
			return s.reports.MarkRunResultTx(markCtx, tx, job.ProjectID, job.ID, now, runStatus, errMsg)
		})
		if markErr != nil {
			logger.Scene("imbot").With("job", job.ID).Error(markErr, "回写汇报任务执行状态失败")
			return errors.Join(sendErr, markErr)
		}
		return sendErr
	}

	if s.locker == nil {
		return exec(ctx)
	}
	acquired, err := s.locker.WithLock(ctx, reportJobLockKey(projectID, id), exec)
	if err != nil {
		return err
	}
	if !acquired {
		if scheduled {
			return nil
		}
		return imbotenums.Err(imbotenums.ErrImRptBusy)
	}
	return nil
}

// TickDueReports 扫描各工程到期的定时汇报任务并触发执行。
func (s *Service) TickDueReports(ctx context.Context, now time.Time) {
	if s == nil || s.projects == nil {
		return
	}
	projects, err := s.projects.List(ctx)
	if err != nil {
		logger.Scene("imbot").Error(err, "扫描汇报任务时读取工程列表失败")
		return
	}
	for _, p := range projects {
		if ctx.Err() != nil {
			return
		}
		jobs, err := s.reports.ListEnabled(ctx, p.ID)
		if err != nil {
			logger.Scene("imbot").With("project", p.ID).Error(err, "读取工程汇报任务失败")
			continue
		}
		for _, job := range jobs {
			if !isReportDue(job, now) {
				continue
			}
			if rerr := s.runReportJob(ctx, p.ID, job.ID, true, now); rerr != nil {
				logger.Scene("imbot").With("job", job.ID).With("err", rerr).Warn("定时汇报发送失败")
			}
		}
	}
}

func isReportDue(job *imbotmodel.ReportJobEntity, now time.Time) bool {
	if job == nil || job.Status != imbotenums.StatusEnabled {
		return false
	}
	sched, err := cronParser.Parse(job.CronExpr)
	if err != nil {
		return false
	}
	ref := now.Add(-1 * time.Minute)
	if job.LastRunAt != nil && !job.LastRunAt.IsZero() {
		ref = *job.LastRunAt
	}
	next := sched.Next(ref)
	return !next.After(now)
}

func (s *Service) buildReportMarkdown(ctx context.Context, projectID, jobName, day string, metrics []string, wantAI bool) string {
	var sections []*imbotdto.ReportSection
	for _, m := range metrics {
		switch m {
		case imbotenums.MetricTraffic:
			if sec := s.collectTraffic(ctx, projectID, day); sec != nil {
				sections = append(sections, sec)
			}
		case imbotenums.MetricOrders:
			if sec := s.collectOrders(ctx, projectID, day); sec != nil {
				sections = append(sections, sec)
			}
		case imbotenums.MetricInventory:
			if sec := s.collectInventory(ctx, projectID, day); sec != nil {
				sections = append(sections, sec)
			}
		default:
			if sec := s.collectRegisteredSource(ctx, m, projectID, day); sec != nil {
				sections = append(sections, sec)
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "统计日期：%s\n", day)
	if len(sections) == 0 {
		b.WriteString("\n暂无可汇总的数据指标。")
	} else {
		for _, sec := range sections {
			fmt.Fprintf(&b, "\n**%s**\n", sec.Title)
			for _, line := range sec.Lines {
				fmt.Fprintf(&b, "- %s\n", line)
			}
		}
	}

	rawReport := b.String()
	if wantAI {
		if comment := s.summarizeWithAI(ctx, jobName, rawReport); comment != "" {
			b.WriteString("\n**AI 经营简评**\n")
			b.WriteString(comment)
		}
	}
	return b.String()
}

func (s *Service) collectTraffic(ctx context.Context, projectID, day string) *imbotdto.ReportSection {
	if s.traffic == nil {
		return nil
	}
	resp, err := s.traffic.Summary(ctx, &analyticscontract.SummaryReq{
		ProjectID: projectID,
		From:      day,
		To:        day,
	})
	if err != nil || resp == nil {
		return nil
	}
	return &imbotdto.ReportSection{
		Key:   imbotenums.MetricTraffic,
		Title: "流量访问",
		Lines: []string{
			fmt.Sprintf("浏览量（PV）：%d", resp.Total),
			fmt.Sprintf("独立访客（UV）：%d", resp.Visitors),
		},
	}
}

func (s *Service) collectOrders(ctx context.Context, projectID, day string) *imbotdto.ReportSection {
	if s.orders == nil {
		return nil
	}
	resp, err := s.orders.SummaryByRange(ctx, &ordercontract.OrderRangeSummaryReq{
		ProjectID: projectID,
		From:      day,
		To:        day,
	})
	if err != nil || resp == nil {
		return nil
	}
	return &imbotdto.ReportSection{
		Key:   imbotenums.MetricOrders,
		Title: "订单销售",
		Lines: []string{
			fmt.Sprintf("总订单数：%d", resp.OrderCount),
			fmt.Sprintf("已付款订单：%d", resp.PaidOrderCount),
			fmt.Sprintf("净销售额：%s", resp.NetSalesLabel),
		},
	}
}

func (s *Service) collectInventory(ctx context.Context, projectID, day string) *imbotdto.ReportSection {
	if s.inventory == nil {
		return nil
	}
	stats, err := s.inventory.WarehouseOverview(ctx, projectID, day, day)
	if err != nil || stats == nil {
		return nil
	}
	return &imbotdto.ReportSection{
		Key:   imbotenums.MetricInventory,
		Title: "库存风险",
		Lines: []string{
			fmt.Sprintf("可用总库存：%d", stats.TotalAvailable),
			fmt.Sprintf("缺货预警 SKU：%d，低库存预警 SKU：%d", stats.OutAlertCount, stats.LowAlertCount),
		},
	}
}

func (s *Service) collectRegisteredSource(ctx context.Context, key, projectID, day string) *imbotdto.ReportSection {
	s.srcMu.RLock()
	var target imbotcontract.ReportSource
	for _, src := range s.sources {
		if src.Key() == key {
			target = src
			break
		}
	}
	s.srcMu.RUnlock()
	if target == nil {
		return nil
	}
	sec, err := target.Collect(ctx, projectID, day, day)
	if err != nil {
		return nil
	}
	return sec
}

func (s *Service) summarizeWithAI(ctx context.Context, jobName, rawReport string) string {
	if s.ai == nil {
		return ""
	}
	providers, err := s.ai.ListProviders(ctx)
	if err != nil {
		return ""
	}
	var providerKey, model string
	for _, p := range providers {
		if p.Status == 1 && p.HasAPIKey && len(p.Models) > 0 {
			providerKey = p.ProviderKey
			model = p.Models[0].ID
			break
		}
	}
	if providerKey == "" || model == "" {
		return ""
	}
	res, err := s.ai.Chat(ctx, &aicontract.ChatReq{
		ProviderKey:     providerKey,
		Model:           model,
		MaxOutputTokens: 300,
		Input: fmt.Sprintf("请基于以下「%s」每日站点数据，用简练中文给出不超过 3 条核心观察或行动建议：\n\n%s",
			jobName, rawReport),
	})
	if err != nil || res == nil {
		return ""
	}
	return strings.TrimSpace(res.Output)
}

func decodeMetrics(raw []byte) []string {
	var list []string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &list)
	}
	if len(list) == 0 {
		return []string{imbotenums.MetricTraffic, imbotenums.MetricOrders, imbotenums.MetricInventory}
	}
	return list
}

func toReportJobResp(e *imbotmodel.ReportJobEntity, bot *imbotmodel.BotEntity) imbotdto.ReportJobResp {
	botName := ""
	botPlatform := ""
	if bot != nil {
		botName = bot.Name
		botPlatform = bot.Platform
	}
	var lastRunAt time.Time
	if e.LastRunAt != nil {
		lastRunAt = *e.LastRunAt
	}
	return imbotdto.ReportJobResp{
		ID:          e.ID,
		ProjectID:   e.ProjectID,
		BotID:       e.BotID,
		BotName:     botName,
		BotPlatform: botPlatform,
		Name:        e.Name,
		TargetType:  e.TargetType,
		TargetID:    e.TargetID,
		CronExpr:    e.CronExpr,
		Metrics:     decodeMetrics(e.MetricsJSON),
		AISummary:   e.AISummary,
		Status:      e.Status,
		LastRunAt:   utils.NewJSONTime(lastRunAt),
		LastRunTime: lastRunAt,
		LastStatus:  e.LastStatus,
		LastError:   e.LastError,
		UpdateTime:  utils.NewJSONTime(e.UpdatedAt),
		UpdatedAt:   e.UpdatedAt,
	}
}
