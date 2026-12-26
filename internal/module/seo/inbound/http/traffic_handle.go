package seohttp

import (
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// TrafficHandle 是流量总览页与区块接口。
type TrafficHandle struct {
	svc   *seoservice.Service
	sites projectcontract.SiteReader
}

// NewTrafficHandle 构造流量页句柄。
func NewTrafficHandle(svc *seoservice.Service) *TrafficHandle {
	return &TrafficHandle{svc: svc}
}

// SetSites 注入工程内站点读口，供流量总览页渲染站点筛选下拉（已在 seo_router.go:73 接线）。
func (h *TrafficHandle) SetSites(sites projectcontract.SiteReader) {
	if h == nil {
		return
	}
	h.sites = sites
}

// Page 渲染流量总览页壳及本站细分维度面板；双源对比区块由局部接口加载。
func (h *TrafficHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	data, err := h.svc.TrafficPage(c.Context(), query)
	if err != nil {
		return nil, err
	}

	h.attachTrafficSiteScope(c, data, query.SiteID)

	return data, nil
}

func (h *TrafficHandle) attachTrafficSiteScope(c *web.Ctx, data *seodto.TrafficPageResp, rawSiteID string) {
	if data == nil {
		return
	}
	var sites []projectcontract.SiteResp
	if h.sites != nil && data.Selected != "" {
		if list, serr := h.sites.ListSites(c.Context(), data.Selected); serr == nil {
			sites = list
		}
	}
	data.Sites = sites
	data.SelectedSiteID = strings.TrimSpace(rawSiteID)
}

// KPIs 渲染双源对比 KPI、环比、站点健康度与同步状态区块。
func (h *TrafficHandle) KPIs(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.TrafficKPI(c.Context(), query.Project, query.Days, query.SiteID)
}

// Trend 渲染同轴每日对比趋势区块。
func (h *TrafficHandle) Trend(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.TrafficTrend(c.Context(), query.Project, query.Days, query.SiteID)
}

// PagesCompare 渲染「本站路径访问 vs GSC 页面表现 vs GA4 落地页会话」对照表区块。
func (h *TrafficHandle) PagesCompare(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.TrafficPagesCompare(c.Context(), query.Project, query.Days, 20, query.SiteID)
}

// SearchPage 渲染搜索表现页壳。
func (h *TrafficHandle) SearchPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.TrafficSearchDashboard(c.Context(), query.Project, query.Days)
}

// TopQueries 渲染查询排行区块。
func (h *TrafficHandle) TopQueries(c *web.Ctx) (any, error) {
	return h.loadTop(c, "query")
}

// TopPages 渲染页面排行区块。
func (h *TrafficHandle) TopPages(c *web.Ctx) (any, error) {
	return h.loadTop(c, "page")
}

// TopCountries 渲染国家排行区块。
func (h *TrafficHandle) TopCountries(c *web.Ctx) (any, error) {
	return h.loadTop(c, "country")
}

// TopDevices 渲染设备排行区块。
func (h *TrafficHandle) TopDevices(c *web.Ctx) (any, error) {
	return h.loadTop(c, "device")
}

// Landing 渲染 GA4 落地页排行区块。
func (h *TrafficHandle) Landing(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}

	rows, err := h.svc.TrafficLanding(c.Context(), query.Project, 10)
	if err != nil {
		return nil, err
	}

	return &seodto.TrafficLandingResp{Rows: rows}, nil
}

func (h *TrafficHandle) loadTop(c *web.Ctx, kind string) (*seodto.TrafficTopResp, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.TrafficTop(c.Context(), query.Project, kind, 10)
	if err != nil {
		return nil, err
	}
	return &seodto.TrafficTopResp{Kind: kind, Rows: rows}, nil
}

// Sync 触发一次 GSC/GA4 采集；成功交统一 Action 出口，页面由发起表单刷新。
func (h *TrafficHandle) Sync(c *web.Ctx) error {
	req, err := binding.Form[seodto.TrafficSyncReq](c)
	if err != nil {
		return err
	}

	return h.svc.SyncProject(c.Context(), req.Project, req.Days)
}
