package imbotservice

import (
	"context"
	"slices"
	"strings"

	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	projectcontract "go_wp/internal/module/project/contract"
)

// BotsPageData 汇总机器人管理页与管理员 IM 绑定列表所需数据。
func (s *Service) BotsPageData(ctx context.Context, currentUserID uint64, isSuper bool) (*imbotdto.BotsPageResp, error) {
	bots, err := s.ListBots(ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := s.ListBindings(ctx, currentUserID, isSuper)
	if err != nil {
		return nil, err
	}
	return &imbotdto.BotsPageResp{
		Bots:          bots,
		Bindings:      bindings,
		CurrentUserID: currentUserID,
		IsSuperAdmin:  isSuper,
	}, nil
}

// BotFormPageData 准备机器人新建或编辑抽屉的数据。
func (s *Service) BotFormPageData(ctx context.Context, id string) (*imbotdto.BotFormPageResp, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return &imbotdto.BotFormPageResp{
			IsEdit: false,
			Bot: imbotdto.BotResp{
				Platform: imbotenums.PlatformFeishu,
				Status:   imbotenums.StatusEnabled,
			},
		}, nil
	}
	bot, err := s.GetBot(ctx, id)
	if err != nil {
		return nil, err
	}
	return &imbotdto.BotFormPageResp{
		IsEdit: true,
		Bot:    *bot,
	}, nil
}

// BotTestPageData 准备机器人测试发送抽屉的数据。
func (s *Service) BotTestPageData(ctx context.Context, id string) (*imbotdto.BotTestPageResp, error) {
	bot, err := s.GetBot(ctx, id)
	if err != nil {
		return nil, err
	}
	return &imbotdto.BotTestPageResp{Bot: *bot}, nil
}

// ReportsPageData 汇总数据汇报任务列表与分页投递日志。
func (s *Service) ReportsPageData(ctx context.Context, q *imbotdto.ReportListQuery) (*imbotdto.ReportsPageResp, error) {
	var projects []projectcontract.ProjectResp
	if s.projects != nil {
		var err error
		projects, err = s.projects.List(ctx)
		if err != nil {
			return nil, err
		}
	}
	reqProj := ""
	page, limit := 1, 20
	if q != nil {
		reqProj = q.Project
		page, limit = q.Page, q.Limit
	}
	selected := projectcontract.PickSelected(reqProj, projects)
	if selected == "" {
		return &imbotdto.ReportsPageResp{Projects: projects}, nil
	}

	jobs, err := s.ListReportJobs(ctx, selected)
	if err != nil {
		return nil, err
	}
	logsPage, err := s.ListDeliveryLogs(ctx, selected, page, limit)
	if err != nil {
		return nil, err
	}
	return &imbotdto.ReportsPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Jobs:            jobs,
		Logs:            logsPage.Items,
		Result:          logsPage,
	}, nil
}

// ReportFormPageData 准备汇报任务新建或编辑抽屉的数据。
func (s *Service) ReportFormPageData(ctx context.Context, q *imbotdto.ReportListQuery) (*imbotdto.ReportFormPageResp, error) {
	var projects []projectcontract.ProjectResp
	if s.projects != nil {
		var err error
		projects, err = s.projects.List(ctx)
		if err != nil {
			return nil, err
		}
	}
	reqProj, id := "", ""
	if q != nil {
		reqProj = q.Project
		id = strings.TrimSpace(q.ID)
	}
	selected := projectcontract.PickSelected(reqProj, projects)
	bots, err := s.ListBots(ctx)
	if err != nil {
		return nil, err
	}

	out := &imbotdto.ReportFormPageResp{
		Projects:        projects,
		SelectedProject: selected,
		Bots:            bots,
		HasTraffic:      true,
		HasOrders:       true,
		HasInventory:    true,
		Job: imbotdto.ReportJobResp{
			ProjectID:  selected,
			TargetType: imbotenums.TargetChat,
			CronExpr:   "0 9 * * *",
			Status:     imbotenums.StatusEnabled,
		},
	}
	if id != "" && selected != "" {
		job, err := s.GetReportJob(ctx, selected, id)
		if err != nil {
			return nil, err
		}
		out.IsEdit = true
		out.Job = *job
		out.HasTraffic = slices.Contains(job.Metrics, imbotenums.MetricTraffic)
		out.HasOrders = slices.Contains(job.Metrics, imbotenums.MetricOrders)
		out.HasInventory = slices.Contains(job.Metrics, imbotenums.MetricInventory)
	}
	return out, nil
}

// BotCapabilitiesPageData 准备机器人权限体检抽屉所需数据。
func (s *Service) BotCapabilitiesPageData(ctx context.Context, botID string) (*imbotdto.BotCapabilitiesPageResp, error) {
	bot, err := s.GetBot(ctx, botID)
	if err != nil {
		return nil, err
	}
	rep, perr := s.InspectBotCapabilities(ctx, bot.ID)
	errMsg := ""
	if perr != nil {
		errMsg = perr.Error()
	}
	return &imbotdto.BotCapabilitiesPageResp{
		Bot:        *bot,
		Report:     rep,
		ProbeError: errMsg,
	}, nil
}

// DirectBindDrawerData 准备从飞书通讯录直接绑定管理员抽屉所需数据。
// 超管可见全部启用管理员；普通管理员仅可见本人，避免账号泄露及默认选中他人导致 403。
func (s *Service) DirectBindDrawerData(ctx context.Context, currentUserID uint64, isSuper bool, botID string) (*imbotdto.DirectBindDrawerResp, error) {
	bot, err := s.GetBot(ctx, botID)
	if err != nil {
		return nil, err
	}
	out := &imbotdto.DirectBindDrawerResp{Bot: *bot}
	if s.admins != nil {
		if isSuper {
			if rows, aerr := s.admins.ListActiveAdminsBasic(ctx); aerr == nil {
				for _, a := range rows {
					out.Admins = append(out.Admins, imbotdto.AdminChoice{
						ID:          a.ID,
						Username:    a.Username,
						DisplayName: a.DisplayName,
					})
				}
			}
		} else if currentUserID > 0 {
			if basics, aerr := s.admins.AdminsByIDs(ctx, []uint64{currentUserID}); aerr == nil {
				if a, ok := basics[currentUserID]; ok {
					out.Admins = append(out.Admins, imbotdto.AdminChoice{
						ID:          a.ID,
						Username:    a.Username,
						DisplayName: a.DisplayName,
					})
				}
			}
		}
	}
	users, uerr := s.ListBotDirectoryUsers(ctx, bot.ID)
	if uerr != nil {
		out.LoadError = uerr.Error()
	} else {
		out.Members = users
	}
	return out, nil
}
