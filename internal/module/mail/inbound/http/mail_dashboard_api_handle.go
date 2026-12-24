package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// DashboardAPI 返回近 N 天按日聚合的投递与互动事实（默认排除机器人）。
func (h *Handle) DashboardAPI(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[maildto.DashboardQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, serr := h.svc.Dashboard(c.Request().Context(), q.Days, q.IncludeBot)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}

// AccountHealthAPI 返回账号健康事实。
func (h *Handle) AccountHealthAPI(c *web.Ctx) (web.Result, error) {
	res, err := h.svc.AccountHealth(c.Request().Context())
	if err != nil {
		return nil, err
	}
	return web.OK(res), nil
}

// DomainAuthAPI 检查发信域名的 SPF/DKIM/DMARC 记录。
func (h *Handle) DomainAuthAPI(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[maildto.DomainAuthQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, serr := h.svc.CheckDomainAuth(c.Request().Context(), req.Domain, req.Selector)
	if serr != nil {
		return nil, serr
	}
	return web.OK(res), nil
}
