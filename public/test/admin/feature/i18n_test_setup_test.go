package feature

import (
	"context"

	"go_wp/internal/middleware/builtin"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type i18nTestPageMarker interface {
	MarkStaleForI18n(ctx context.Context) error
	MarkStaleForI18nKeys(ctx context.Context, keys []string) error
}

// setupI18nTestRoutes 只装配 i18n 模块的页面入口；页面与编辑抽屉由处理器自行渲染。
func setupI18nTestRoutes(pages *web.Router, dict sysconfigcontract.DictReader, marker i18nTestPageMarker) {
	if pages == nil {
		return
	}
	h := i18nhttp.NewHandleWithDeps(marker, dict)
	pages.Group("").Page().GET("/i18n", mw.PageAuthz("/api/i18n/list"), h.I18nEntriesPage)
	pages.Group("").Page().GET("/i18n/new", builtin.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryNewPage)
	pages.Group("").Page().GET("/i18n/edit", builtin.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryEditPage)
}
