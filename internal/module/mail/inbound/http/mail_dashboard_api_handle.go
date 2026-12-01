package mailhttp

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
)

// DashboardAPI 返回近 N 天按日聚合的投递与互动事实（默认排除机器人）。
func (h *Handle) DashboardAPI(c *gin.Context) {
	days := 30
	includeBot := false
	if raw := strings.TrimSpace(c.Query("days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			days = n
		}
	}
	if v := strings.TrimSpace(c.Query("includeBot")); v == "1" || strings.EqualFold(v, "true") {
		includeBot = true
	}
	res, err := h.svc.Dashboard(c.Request.Context(), days, includeBot)
	if err != nil {
		response.ErrorStatusAuto(c, "mail", err)
		return
	}
	response.Success(c, res)
}

// AccountHealthAPI 返回账号健康事实。
func (h *Handle) AccountHealthAPI(c *gin.Context) {
	res, err := h.svc.AccountHealth(c.Request.Context())
	if err != nil {
		response.ErrorStatusAuto(c, "mail", err)
		return
	}
	response.Success(c, res)
}

// DomainAuthAPI 检查发信域名的 SPF/DKIM/DMARC 记录。
func (h *Handle) DomainAuthAPI(c *gin.Context) {
	req, err := binding.ParseQuery[maildto.DomainAuthQuery](c)
	if err != nil {
		response.ErrorStatusAuto(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.CheckDomainAuth(c.Request.Context(), req.Domain, req.Selector)
	if serr != nil {
		response.ErrorStatusAuto(c, "mail", serr)
		return
	}
	response.Success(c, res)
}
