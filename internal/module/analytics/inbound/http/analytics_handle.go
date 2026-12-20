package analyticshttp

import (
	"io"
	"net/http"
	"net/url"

	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const maxCollectBody = 64 << 10

const analyticsErrScene = "analytics"

// Handle 是 analytics 的访客打点与数据消费者出口。
type Handle struct {
	svc analyticscontract.AnalyticsService

	// projects 只在 SEO 控制台的工程筛选里用到；访客打点出口不用它。
	projects projectcontract.ProjectLister
}

// NewHandle 构造 analytics 数据出口。
func NewHandle(svc analyticscontract.AnalyticsService, projects projectcontract.ProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects}
}

// Collect 接收访客打点；无论成败都只回 204。
func (h *Handle) Collect(c *web.Ctx) {
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, maxCollectBody))
	if err != nil {
		c.WriteHeader(http.StatusNoContent)
		return
	}
	values, perr := url.ParseQuery(string(raw))
	if perr != nil {
		c.WriteHeader(http.StatusNoContent)
		return
	}

	projectID, siteID, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok || projectID == "" || siteID == "" {
		c.SetHeader("Cache-Control", "no-store")
		c.WriteHeader(http.StatusNoContent)
		return
	}
	_ = h.svc.Collect(c.Request().Context(), &analyticsdto.CollectReq{
		ProjectID: projectID,
		SiteID:    siteID,
		Path:      values.Get("path"),
		Lang:      values.Get("lang"),
		Referrer:  values.Get("referrer"),
		Session:   values.Get("session"),
		Visitor:   values.Get("visitor"),
		IP:        c.ClientIP(),
		UserAgent: c.Request().UserAgent(),
	})
	c.SetHeader("Cache-Control", "no-store")
	c.WriteHeader(http.StatusNoContent)
}

// Summary 输出访问汇总。
func (h *Handle) Summary(c *web.Ctx) {
	req, err := binding.ParseQuery[analyticsdto.SummaryReq](c)
	if err != nil {
		pageview.FailParam(c, analyticsErrScene)
		return
	}
	res, err := h.svc.Summary(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, analyticsErrScene, err)
		return
	}
	response.Success(c, res)
}
