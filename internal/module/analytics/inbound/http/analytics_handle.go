package analyticshttp

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// AnalyticsPageTemplate 是访问统计页的模板。
const AnalyticsPageTemplate = "admin/analytics/analytics.html"

const maxCollectBody = 64 << 10

const analyticsErrScene = "analytics"

const (
	analyticsViewDaily     = "daily"
	analyticsViewPaths     = "paths"
	analyticsViewReferrers = "referrers"
	analyticsViewUAClasses = "ua"
	analyticsViewLangs     = "langs"
)

// analyticsViewMode 把查询串里的视图名收敛成已知视图，未知值回落按天视图。
func analyticsViewMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case analyticsViewPaths:
		return analyticsViewPaths
	case analyticsViewReferrers:
		return analyticsViewReferrers
	case analyticsViewUAClasses:
		return analyticsViewUAClasses
	case analyticsViewLangs:
		return analyticsViewLangs
	default:
		return analyticsViewDaily
	}
}

// Handle 是 analytics 的数据消费者出口。
type Handle struct {
	svc analyticscontract.AnalyticsService
}

// NewHandle 构造 analytics 数据出口。
func NewHandle(svc analyticscontract.AnalyticsService) *Handle {
	return &Handle{svc: svc}
}

// Collect 接收访客打点；无论成败都只回 204。
func (h *Handle) Collect(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCollectBody))
	if err != nil {
		c.Status(http.StatusNoContent)
		return
	}
	values, perr := url.ParseQuery(string(raw))
	if perr != nil {
		c.Status(http.StatusNoContent)
		return
	}

	_ = h.svc.Collect(c.Request.Context(), &analyticsdto.CollectReq{
		ProjectID: values.Get("projectId"),
		Path:      values.Get("path"),
		Lang:      values.Get("lang"),
		Referrer:  values.Get("referrer"),
		Session:   values.Get("session"),
		Visitor:   values.Get("visitor"),
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusNoContent)
}

// Summary 输出访问汇总。
func (h *Handle) Summary(c *gin.Context) {
	req, err := binding.ParseQuery[analyticsdto.SummaryReq](c)
	if err != nil {
		pageview.FailParam(c, analyticsErrScene)
		return
	}
	res, err := h.svc.Summary(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}
	response.Success(c, res)
}

type analyticsPageHandle struct {
	analytics analyticscontract.AnalyticsService
	projects  projectcontract.ProjectService
}

// NewAnalyticsPageHandle 构造访问统计页控制器。
func NewAnalyticsPageHandle(analytics analyticscontract.AnalyticsService,
	projects projectcontract.ProjectService) *analyticsPageHandle {
	return &analyticsPageHandle{analytics: analytics, projects: projects}
}

// AnalyticsPage 渲染访问统计页。
//
// 取数失败一律走统一出口 response.ErrorStatusAuto（真实状态码 + JSON），**不渲染失败页**：装配缺失
// → 500、无权限由路由中间件给 403、service 声明的参数错误给 400。页面只在成功时
// 出现，所以模板里没有「读取失败」提示条，也没有失败态布尔字段。
func (h *analyticsPageHandle) AnalyticsPage(c *gin.Context) {
	query, err := binding.ParseQuery[analyticsdto.AnalyticsPageQuery](c)
	if err != nil {
		pageview.FailParam(c, analyticsErrScene)
		return
	}

	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}

	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	from := strings.TrimSpace(query.From)
	to := strings.TrimSpace(query.To)
	page, limit := pagination.ParsePageParams(query.Page, query.Limit)
	viewMode := analyticsViewMode(query.View)

	var (
		total, visitors int64
		pathTotal       int64
		daily           []analyticscontract.DailyCount
		paths           []analyticscontract.PathCount

		referrers, uaClasses, langs []analyticscontract.RankCount
		rankLimit                   int
		rangeFrom, rangeTo          string

		breakdownMissing bool
	)
	if selected != "" {
		res, serr := h.analytics.Summary(ctx, &analyticsdto.SummaryReq{
			ProjectID: selected, From: from, To: to, PathPage: page, PathLimit: limit,
		})
		if serr != nil {
			pageview.FailScene(c, analyticsErrScene, serr)
			return
		}
		if res != nil {
			total, visitors = res.Total, res.Visitors
			daily, paths, pathTotal = res.Daily, res.Paths, res.PathTotal
			referrers, uaClasses, langs = res.Referrers, res.UAClasses, res.Langs
			rankLimit = res.RankLimit
			rangeFrom, rangeTo = res.From, res.To
			breakdownMissing = breakdownUnavailable(res)
		}
	}

	// 分页只交三个事实：总数 / 当前页 / 每页条数。窗口、Base 与每一页的链接全部
	// 由模板算 —— 公共 partial 用 pageBase(req_path, "page", "limit") 从当前请求
	// URI 推出 Base（project/from/to/view 原样保留），再用 pager() 出窗口。
	// 控制器既不拼 URL，也不给 Base。
	view := &analyticsdto.AnalyticsPageResp{
		Menu:            "analytics",
		Projects:        projects,
		SelectedProject: selected,
		FilterFrom:      from,
		FilterTo:        to,
		RangeFrom:       rangeFrom,
		RangeTo:         rangeTo,
		Total:           total,
		Visitors:        visitors,
		Daily:           daily,
		Paths:           paths,
		PathTotal:       pathTotal,
		Referrers:       referrers,
		UAClasses:       uaClasses,
		Langs:           langs,
		RankLimit:       rankLimit,

		ViewMode: viewMode,

		BreakdownUnavailable: breakdownMissing,

		Pagination: pagination.Page{Total: pathTotal, Page: page, Limit: limit},
	}

	pageview.RenderPage(c, AnalyticsPageTemplate, view)
}

// breakdownUnavailable 判的是「明细被保留期清理」这一数据完整性事实：
// 有流量、来源是明细、三张维度榜却都空 —— 不是读取失败。
func breakdownUnavailable(res *analyticscontract.SummaryResp) bool {
	if res == nil || res.Total <= 0 {
		return false
	}
	if res.BreakdownSource != analyticsdto.SourceDetail {
		return false
	}
	return len(res.Referrers)+len(res.UAClasses)+len(res.Langs) == 0
}
