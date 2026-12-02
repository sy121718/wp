package mailhttp

import (
	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// DashboardAPI 返回近 N 天按日聚合的投递与互动事实（默认排除机器人）。
func (h *Handle) DashboardAPI(c *gin.Context) {
	q, err := binding.ParseQuery[maildto.DashboardQuery](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.Dashboard(c.Request.Context(), q.Days, q.IncludeBot)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}

// AccountHealthAPI 返回账号健康事实。
func (h *Handle) AccountHealthAPI(c *gin.Context) {
	res, err := h.svc.AccountHealth(c.Request.Context())
	if err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	response.Success(c, res)
}

// DomainAuthAPI 检查发信域名的 SPF/DKIM/DMARC 记录。
func (h *Handle) DomainAuthAPI(c *gin.Context) {
	req, err := binding.ParseQuery[maildto.DomainAuthQuery](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.CheckDomainAuth(c.Request.Context(), req.Domain, req.Selector)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}
