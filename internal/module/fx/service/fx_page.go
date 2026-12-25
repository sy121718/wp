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
	out.Currencies = s.currencyOptions(ctx)
	out.SelectedProject = projectcontract.PickSelected(q.Project, out.Projects)
	if out.SelectedProject == "" {
		base, quote := s.resolvePair(ctx, "", q.Base, q.Quote)
		out.BaseCurrency = base
		out.QuoteCurrency = quote
		out.Settings = &fxcontract.Settings{DeviationThresholdPct: 20}
		return out, nil
	}

	// 主币种与报价币种只有一处算法：页面、抽屉、手动同步都必须用同一个（否则会出现 USD → USD）。
	base, quote := s.resolvePair(ctx, out.SelectedProject, q.Base, q.Quote)
	out.BaseCurrency = base
	out.QuoteCurrency = quote

	settings, err := s.GetSettings(ctx, out.SelectedProject)
	if err != nil {
		return nil, err
	}
	out.Settings = settings
	out.Rates, err = s.ListRates(ctx, &fxcontract.ListRatesReq{
		ProjectID: out.SelectedProject, Base: base, Quote: quote, Limit: 100,
	})
	if err != nil {
		return nil, err
	}
	out.SyncLogs, err = s.ListSyncLogs(ctx, &fxcontract.ListSyncLogsReq{
		ProjectID: out.SelectedProject, Limit: 50,
	})
	if err != nil {
		return nil, err
	}
	out.Audits, err = s.ListSettingAudits(ctx, out.SelectedProject, "", 20)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// currencyOptions 读系统字典里的币种代码；读不到就退回「主币种 + 反对币种」两个，
// 至少保证切换器能显示当前这一对（空下拉比缺数据更让人困惑）。
func (s *Service) currencyOptions(ctx context.Context) []string {
	if s.dict != nil {
		if opts, err := s.dict.ListDictOptions(ctx, "currency"); err == nil {
			out := make([]string, 0, len(opts))
			for _, o := range opts {
				if code := strings.ToUpper(strings.TrimSpace(o.Code)); code != "" {
					out = append(out, code)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

// resolvePair 决定「哪一对币」：显式 base 优先，其次工程主币种，最后兜底 CNY；
// 报价币种不能等于基准币种（否则汇率恒为 1，同步与手工录入都毫无意义），
// 相等时按 USD → EUR、其余 → USD 换一个可用的对立币种。
func (s *Service) resolvePair(ctx context.Context, projectID, base, quote string) (string, string) {
	b := strings.ToUpper(strings.TrimSpace(base))
	if b == "" {
		b, _ = s.BaseCurrency(ctx, projectID)
	}
	if b == "" {
		b = s.defaultBase
	}
	q := strings.ToUpper(strings.TrimSpace(quote))
	if q == "" || q == b {
		q = defaultQuoteFor(b)
	}
	return b, q
}

// defaultQuoteFor 给某个基准币种挑一个默认的对照币种（永远不等于基准）。
func defaultQuoteFor(base string) string {
	if strings.EqualFold(strings.TrimSpace(base), "USD") {
		return "EUR"
	}
	return "USD"
}

// RateFormData 聚合「手工新增汇率」抽屉所需事实。
func (s *Service) RateFormData(ctx context.Context, projectID, base, quote string) (*fxdto.RateFormResp, error) {
	resolvedBase, resolvedQuote := s.resolvePair(ctx, strings.TrimSpace(projectID), base, quote)
	return &fxdto.RateFormResp{Project: strings.TrimSpace(projectID), Base: resolvedBase, Quote: resolvedQuote}, nil
}
