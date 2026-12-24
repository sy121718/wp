package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// DashboardAPI 返回近 N 天按日聚合的投递与互动事实（默认排除机器人）。
func (h *Handle) DashboardAPI(c *web.Ctx) (any, error) {
	q, err := binding.Query[maildto.DashboardQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	res, serr := h.svc.Dashboard(ctx, q.Days, q.IncludeBot)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}

// AccountHealthAPI 返回账号健康事实。
func (h *Handle) AccountHealthAPI(c *web.Ctx) (any, error) {
	ctx := c.Request().Context()
	res, err := h.svc.AccountHealth(ctx)
	if err != nil {
		return nil, err
	}

	return res, nil
}

// DomainAuthAPI 检查发信域名的 SPF/DKIM/DMARC 记录。
func (h *Handle) DomainAuthAPI(c *web.Ctx) (any, error) {
	req, err := binding.Query[maildto.DomainAuthQuery](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	ctx := c.Request().Context()
	res, serr := h.svc.CheckDomainAuth(ctx, req.Domain, req.Selector)
	if serr != nil {
		return nil, serr
	}

	return res, nil
}
