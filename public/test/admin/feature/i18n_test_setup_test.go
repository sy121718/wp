package feature

import (
	"context"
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
	pages = pages.Scene("i18n")
	pages.GET("/i18n", mw.PageAuthz("/api/i18n/list"), h.I18nEntriesPage).Page(i18nhttp.I18nPageTemplate)
	pages.GET("/i18n/new", mw.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryNewPage).Page(i18nhttp.I18nFormPageTemplate)
	pages.GET("/i18n/edit", mw.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"), h.I18nEntryEditPage).Page(i18nhttp.I18nFormPageTemplate)
	if err := pages.Group("/i18n").BindViews(); err != nil {
		panic(err)
	}
}
