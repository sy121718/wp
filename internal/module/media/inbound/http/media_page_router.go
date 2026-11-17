package mediahttp

import (
	"github.com/gin-gonic/gin"

	pageview "go_wp/pkg/view"

	mw "go_wp/pkg/middleware"
)

const MediaPageTemplate = "admin/media/media"

// SetupMediaPages 把媒体页挂到启动层交来的后台页面组上。
func SetupMediaPages(adminPages *gin.RouterGroup) {
	if adminPages == nil {
		return
	}
	adminPages.GET("/media",
		mw.PageAuthz("/api/media/list"),
		pageview.Slot(MediaPageTemplate, pageview.RenderPage),
		MediaPage)

}
