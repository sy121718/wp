package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// DashboardAPI 返回近 N 天按日聚合的投递与互动事实（默认排除机器人）。
func (h *Handle) DashboardAPI(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.DashboardQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.Dashboard(c.Context(), q.Days, q.IncludeBot)
}

// AccountHealthAPI 返回账号健康事实。
func (h *Handle) AccountHealthAPI(c *web.Ctx) (any, error) {
	return h.svc.AccountHealth(c.Context())
}

// DomainAuthAPI 检查发信域名的 SPF/DKIM/DMARC 记录。
func (h *Handle) DomainAuthAPI(c *web.Ctx) (any, error) {
	req, err := binding.Query[maildto.DomainAuthQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.CheckDomainAuth(c.Context(), req.Domain, req.Selector)
}
