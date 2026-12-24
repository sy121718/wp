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
func (h *TrafficHandle) Page(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TrafficPage(c.Request().Context(), query)
	if err != nil {
		return nil, err
	}
	h.attachTrafficSiteScope(c, data, query.SiteID)
	return c.View("admin/traffic/overview.html", data), nil
}

func (h *TrafficHandle) attachTrafficSiteScope(c *web.Ctx, data *seodto.TrafficPageResp, rawSiteID string) {
	if data == nil {
		return
	}
	var sites []projectcontract.SiteResp
	if h.sites != nil && data.Selected != "" {
		if list, serr := h.sites.ListSites(c.Request().Context(), data.Selected); serr == nil {
			sites = list
		}
	}
	data.Sites = sites
	data.SelectedSiteID = strings.TrimSpace(rawSiteID)
}

// KPIs 渲染双源对比 KPI、环比、站点健康度与同步状态区块。
func (h *TrafficHandle) KPIs(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TrafficKPI(c.Request().Context(), query.Project, query.Days, query.SiteID)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/kpis.html", data), nil
}

// Trend 渲染同轴每日对比趋势区块。
func (h *TrafficHandle) Trend(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TrafficTrend(c.Request().Context(), query.Project, query.Days, query.SiteID)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/trend.html", data), nil
}

// PagesCompare 渲染「本站路径访问 vs GSC 页面表现 vs GA4 落地页会话」对照表区块。
func (h *TrafficHandle) PagesCompare(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TrafficPagesCompare(c.Request().Context(), query.Project, query.Days, 20, query.SiteID)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/pages_compare.html", data), nil
}

// SearchPage 渲染搜索表现页壳。
func (h *TrafficHandle) SearchPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TrafficSearchDashboard(c.Request().Context(), query.Project, query.Days)
	if err != nil {
		return nil, err
	}
	return c.View("admin/traffic/search.html", data), nil
}

// TopQueries 渲染查询排行区块。
func (h *TrafficHandle) TopQueries(c *web.Ctx) (web.Result, error) {
	return h.renderTop(c, "query")
}

// TopPages 渲染页面排行区块。
func (h *TrafficHandle) TopPages(c *web.Ctx) (web.Result, error) {
	return h.renderTop(c, "page")
}

// TopCountries 渲染国家排行区块。
func (h *TrafficHandle) TopCountries(c *web.Ctx) (web.Result, error) {
	return h.renderTop(c, "country")
}

// TopDevices 渲染设备排行区块。
func (h *TrafficHandle) TopDevices(c *web.Ctx) (web.Result, error) {
	return h.renderTop(c, "device")
}

// Landing 渲染 GA4 落地页排行区块。
func (h *TrafficHandle) Landing(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.TrafficLanding(c.Request().Context(), query.Project, 10)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/landing.html", &seodto.TrafficLandingResp{Rows: rows}), nil
}

func (h *TrafficHandle) renderTop(c *web.Ctx, kind string) (web.Result, error) {
	query, err := binding.Query[seodto.TrafficQuery](c)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.TrafficTop(c.Request().Context(), query.Project, kind, 10)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/top.html", &seodto.TrafficTopResp{Kind: kind, Rows: rows}), nil
}

// Sync 触发一次 GSC/GA4 采集；成功交 HTML 成功片段，页面由发起表单刷新。
func (h *TrafficHandle) Sync(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.TrafficSyncReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SyncProject(c.Request().Context(), req.Project, req.Days); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
