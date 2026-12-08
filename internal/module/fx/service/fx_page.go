package fxservice

import (
	"context"
	"strings"

	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	projectcontract "go_wp/internal/module/project/contract"
)

// PageProjectLister 是设置页需要的工程读口（与 service 的 ProjectResolver 分开声明）。
type PageProjectLister interface {
	List(ctx context.Context) ([]projectcontract.ProjectResp, error)
}

// FxLinkDeps 是 fx 的晚接依赖。
type FxLinkDeps struct {
	// PageProjects 是设置页的工程列表读口（基础层 service 不直接持有列表口）。
	PageProjects PageProjectLister
}

// Link 接齐 fx 的晚接端口。
func (s *Service) Link(d FxLinkDeps) {
	if s == nil || d.PageProjects == nil {
		return
	}
	s.pageProjects = d.PageProjects
}

// SettingsPageData 聚合一页渲染所需的全部事实：控制器只渲染，不串调多个 service。
func (s *Service) SettingsPageData(ctx context.Context, q *fxdto.SettingsQuery) (*fxdto.SettingsPageResp, error) {
	if q == nil {
		q = &fxdto.SettingsQuery{}
	}
	out := &fxdto.SettingsPageResp{}
	if s.pageProjects != nil {
		list, err := s.pageProjects.List(ctx)
		if err != nil {
			return nil, err
		}
		out.Projects = list
	}
	out.SelectedProject = projectcontract.PickSelected(q.Project, out.Projects)
	if out.SelectedProject == "" {
		base, _ := s.BaseCurrency(ctx, "")
		if base == "" {
			base = "CNY"
		}
		quote := "USD"
		if base == "USD" {
			quote = "EUR"
		}
		out.BaseCurrency = base
		out.QuoteCurrency = quote
		out.Settings = &fxcontract.Settings{DeviationThresholdPct: 20}
		return out, nil
	}

	base, _ := s.BaseCurrency(ctx, out.SelectedProject)
	out.BaseCurrency = base
	quote := strings.ToUpper(strings.TrimSpace(q.Quote))
	if quote == "" {
		quote = "USD"
		if base == "USD" {
			quote = "EUR"
		}
	}
	out.QuoteCurrency = quote

	settings, err := s.GetSettings(ctx, out.SelectedProject)
	if err != nil {
		return nil, err
	}
	out.Settings = settings
	out.Rates, _ = s.ListRates(ctx, &fxcontract.ListRatesReq{
		ProjectID: out.SelectedProject, Base: base, Quote: quote, Limit: 100,
	})
	out.SyncLogs, _ = s.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{
		ProjectID: out.SelectedProject, Limit: 50,
	})
	out.Audits, _ = s.ListSettingAudits(ctx, out.SelectedProject, "", 20)
	return out, nil
}

// RateFormData 聚合「手工新增汇率」抽屉所需事实。
func (s *Service) RateFormData(ctx context.Context, projectID, quote string) (*fxdto.RateFormResp, error) {
	base, _ := s.BaseCurrency(ctx, strings.TrimSpace(projectID))
	q := strings.ToUpper(strings.TrimSpace(quote))
	if q == "" {
		q = "USD"
	}
	return &fxdto.RateFormResp{Project: strings.TrimSpace(projectID), Base: base, Quote: q}, nil
}
