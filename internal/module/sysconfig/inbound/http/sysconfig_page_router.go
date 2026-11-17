package sysconfighttp

import (
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"

	mw "go_wp/pkg/middleware"
)

const SystemSettingsPageTemplate = "admin/system/settings"

// SetupSysConfigPages 把系统配置页挂到启动层交来的后台页面组上。
func SetupSysConfigPages(adminPages *gin.RouterGroup, h *AdminHandle) {
	if adminPages == nil || h == nil {
		return
	}
	adminPages.GET("/system",
		mw.PageAuthz("/api/sysconfig/get"),
		pageview.Slot(SystemSettingsPageTemplate, pageview.RenderPage),
		h.SystemPage)

}
