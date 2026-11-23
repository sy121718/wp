package feature

import (
	"context"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

type i18nTestPageMarker interface {
	MarkStaleForI18n(ctx context.Context) error
}

// setupI18nTestRoutes 只装配 i18n 模块的页面入口；页面与编辑抽屉由处理器自行渲染。
func setupI18nTestRoutes(pages *gin.RouterGroup, dict sysconfigcontract.DictReader, marker i18nTestPageMarker) {
	if pages == nil {
		return
	}
	h := i18nhttp.NewHandle()
	if dict != nil {
		h.SetDictReader(dict)
	}
	if marker != nil {
		h.SetPageMarker(marker)
	}
	pages.GET("/i18n", pageview.HTMLPage, mw.PageAuthz("/api/i18n/list"), h.I18nEntriesPage)
	pages.GET("/i18n/new", pageview.HTMLPage,
		builtin.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryNewPage)
	pages.GET("/i18n/edit", pageview.HTMLPage,
		builtin.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryEditPage)
}
