package analyticshttp

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"go_wp/internal/middleware/builtin"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

const maxCollectBody = 64 << 10

const analyticsErrScene = "analytics"

// Handle 是 analytics 的访客打点与数据消费者出口。
type Handle struct {
	collect     func(context.Context, *analyticsdto.CollectReq) error
	LoadSummary func(context.Context, *analyticsdto.SummaryReq) (*analyticsdto.SummaryResp, error)

	// projects 只在 SEO 控制台的工程筛选里用到；访客打点出口不用它。
	projects projectcontract.ProjectLister
}

// NewHandle 构造 analytics 数据出口。
func NewHandle(svc *analyticsservice.Service, projects projectcontract.ProjectLister) *Handle {
	h := &Handle{projects: projects}
	if svc != nil {
		h.collect = svc.Collect
		h.LoadSummary = svc.Summary
	}
	return h
}

// Collect 接收访客打点；无论成败都只回 204。
func (h *Handle) Collect(c *web.Ctx) {
	defer c.WriteHeader(http.StatusNoContent)
	raw, err := io.ReadAll(io.LimitReader(c.Request().Body, maxCollectBody+1))
	if err != nil || len(raw) > maxCollectBody {
		return
	}
	values, perr := url.ParseQuery(string(raw))
	if perr != nil {
		return
	}

	// 区分未上报和显式空值，避免有歧义的表单被当作有效样本。
	for key, field := range values {
		if len(field) != 1 {
			return
		}
		switch key {
		case "kind", "viewId", "version", "seq", "lcp", "inp", "cls":
			if field[0] == "" {
				return
			}
		case "path", "projectId", "siteId", "lang", "referrer", "session", "visitor":
		default:
			return
		}
	}

	projectID, siteID, _, _, ok := builtin.SiteScopeFromCtx(c)
	if !ok || projectID == "" || siteID == "" {
		return
	}
	req := &analyticsdto.CollectReq{
		ProjectID: projectID,
		SiteID:    siteID,
		Path:      values.Get("path"),
		Kind:      values.Get("kind"),
		ViewID:    values.Get("viewId"),
		Version:   values.Get("version"),
		Seq:       values.Get("seq"),
		LCP:       values.Get("lcp"),
		INP:       values.Get("inp"),
		CLS:       values.Get("cls"),
		UserAgent: c.Request().UserAgent(),
	}
	if req.Kind == "" {
		req.Lang = values.Get("lang")
		req.Referrer = values.Get("referrer")
		req.Session = values.Get("session")
		req.Visitor = values.Get("visitor")
		req.IP = c.ClientIP()
	}
	if err := h.collect(c.Context(), req); err != nil {
		logger.Scene(analyticsErrScene).Error(err, "接收访客打点失败")
	}
}

// Summary 输出访问汇总。
func (h *Handle) Summary(c *web.Ctx) (any, error) {
	req, err := binding.Query[analyticsdto.SummaryReq](c)
	if err != nil {
		return nil, err
	}

	return h.LoadSummary(c.Context(), req)
}
